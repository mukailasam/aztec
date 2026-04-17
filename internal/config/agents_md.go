// Package config provides AGENTS.md support for per-directory agent instructions.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

// AgentsMD represents parsed AGENTS.md content
type AgentsMD struct {
	// Role is the agent role defined for this directory
	Role string `json:"role,omitempty"`

	// Instructions are the specific instructions for this directory
	Instructions []string `json:"instructions,omitempty"`

	// Tools are tools that should be used in this directory
	Tools []string `json:"tools,omitempty"`

	// AvoidTools are tools that should NOT be used in this directory
	AvoidTools []string `json:"avoid_tools,omitempty"`

	// FilePatterns are file patterns relevant to this directory
	FilePatterns []string `json:"file_patterns,omitempty"`

	// Notes are additional notes or context
	Notes string `json:"notes,omitempty"`

	// Path is the directory path this AGENTS.md applies to
	Path string `json:"path"`
}

// LoadAgentsMDFiles loads all AGENTS.md files from workspace
func LoadAgentsMDFiles(workspace string) ([]*AgentsMD, error) {
	var agentsFiles []*AgentsMD

	err := filepath.Walk(workspace, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors, continue walking
		}

		// Skip hidden directories and common large directories
		if info.IsDir() {
			name := info.Name()
			if strings.HasPrefix(name, ".") ||
				name == "node_modules" ||
				name == "vendor" ||
				name == "dist" ||
				name == "build" ||
				name == "target" {
				return filepath.SkipDir
			}
		}

		// Check for AGENTS.md
		if !info.IsDir() && strings.ToUpper(info.Name()) == "AGENTS.MD" {
			agents, err := parseAgentsMDFile(path)
			if err != nil {
				return nil // Skip parse errors
			}
			agentsFiles = append(agentsFiles, agents)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return agentsFiles, nil
}

// parseAgentsMDFile parses a single AGENTS.md file
func parseAgentsMDFile(path string) (*AgentsMD, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	agents := &AgentsMD{
		Path: filepath.Dir(path),
	}

	// Parse the markdown
	lines := strings.Split(string(content), "\n")
	currentSection := ""

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip empty lines and comments
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			// Check if it's a section header
			if strings.HasPrefix(trimmed, "##") {
				currentSection = strings.TrimPrefix(trimmed, "##")
				currentSection = strings.TrimSpace(currentSection)
			}
			continue
		}

		// Parse based on section
		switch currentSection {
		case "ROLE":
			agents.Role = trimmed

		case "INSTRUCTIONS":
			if strings.HasPrefix(trimmed, "-") {
				instruction := strings.TrimPrefix(trimmed, "-")
				instruction = strings.TrimSpace(instruction)
				agents.Instructions = append(agents.Instructions, instruction)
			}

		case "TOOLS":
			if strings.HasPrefix(trimmed, "-") {
				tool := strings.TrimPrefix(trimmed, "-")
				tool = strings.TrimSpace(tool)
				agents.Tools = append(agents.Tools, strings.ToUpper(tool))
			}

		case "AVOID":
			if strings.HasPrefix(trimmed, "-") {
				tool := strings.TrimPrefix(trimmed, "-")
				tool = strings.TrimSpace(tool)
				agents.AvoidTools = append(agents.AvoidTools, strings.ToUpper(tool))
			}

		case "FILE PATTERNS":
			if strings.HasPrefix(trimmed, "-") {
				pattern := strings.TrimPrefix(trimmed, "-")
				pattern = strings.TrimSpace(pattern)
				agents.FilePatterns = append(agents.FilePatterns, pattern)
			}

		case "NOTES":
			agents.Notes += trimmed + "\n"
		}
	}

	return agents, nil
}

// GetAgentsMDForPath returns the most specific AGENTS.md for a given path
func GetAgentsMDForPath(agentsFiles []*AgentsMD, path string) *AgentsMD {
	var bestMatch *AgentsMD
	bestMatchDepth := 0

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil
	}

	for _, agents := range agentsFiles {
		absAgentsPath, err := filepath.Abs(agents.Path)
		if err != nil {
			continue
		}

		// Check if path is under this AGENTS.md directory
		if strings.HasPrefix(absPath, absAgentsPath) {
			// Calculate depth
			relPath := strings.TrimPrefix(absPath, absAgentsPath)
			depth := strings.Count(relPath, string(filepath.Separator))

			// Use the deepest match
			if depth > bestMatchDepth {
				bestMatch = agents
				bestMatchDepth = depth
			}
		}
	}

	return bestMatch
}

// MergeAgentsMD merges multiple AGENTS.md files from most to least specific
func MergeAgentsMD(agentsFiles []*AgentsMD, path string) *AgentsMD {
	// Get all applicable AGENTS.md files
	var applicable []*AgentsMD

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil
	}

	for _, agents := range agentsFiles {
		absAgentsPath, err := filepath.Abs(agents.Path)
		if err != nil {
			continue
		}

		if strings.HasPrefix(absPath, absAgentsPath) {
			applicable = append(applicable, agents)
		}
	}

	if len(applicable) == 0 {
		return nil
	}

	// Sort by depth (most specific first)
	sortByDepth(applicable, absPath)

	// Merge
	merged := &AgentsMD{
		Path:         path,
		Role:         applicable[0].Role, // Use most specific role
		Instructions: []string{},
		Tools:        []string{},
		AvoidTools:   []string{},
		FilePatterns: []string{},
		Notes:        "",
	}

	// Merge instructions (most specific first)
	for _, agents := range applicable {
		merged.Instructions = append(merged.Instructions, agents.Instructions...)
	}

	// Merge tools (most specific takes precedence)
	toolSet := make(map[string]bool)
	for _, agents := range applicable {
		for _, tool := range agents.Tools {
			if !toolSet[tool] {
				toolSet[tool] = true
				merged.Tools = append(merged.Tools, tool)
			}
		}
	}

	// Merge avoid tools
	avoidSet := make(map[string]bool)
	for _, agents := range applicable {
		for _, tool := range agents.AvoidTools {
			if !avoidSet[tool] {
				avoidSet[tool] = true
				merged.AvoidTools = append(merged.AvoidTools, tool)
			}
		}
	}

	// Merge file patterns
	for _, agents := range applicable {
		merged.FilePatterns = append(merged.FilePatterns, agents.FilePatterns...)
	}

	// Concatenate notes
	for _, agents := range applicable {
		if agents.Notes != "" {
			merged.Notes += agents.Notes + "\n---\n"
		}
	}

	return merged
}

// sortByDepth sorts AGENTS.md files by their depth relative to path
func sortByDepth(agentsFiles []*AgentsMD, path string) {
	// Simple bubble sort
	n := len(agentsFiles)
	for i := 0; i < n-1; i++ {
		for j := 0; j < n-i-1; j++ {
			depthJ := getDepth(agentsFiles[j].Path, path)
			depthJ1 := getDepth(agentsFiles[j+1].Path, path)

			if depthJ < depthJ1 {
				agentsFiles[j], agentsFiles[j+1] = agentsFiles[j+1], agentsFiles[j]
			}
		}
	}
}

// getDepth calculates the depth of a path relative to another
func getDepth(basePath, fullPath string) int {
	absBase, _ := filepath.Abs(basePath)
	absFull, _ := filepath.Abs(fullPath)

	relPath := strings.TrimPrefix(absFull, absBase)
	return strings.Count(relPath, string(filepath.Separator))
}

// BuildAgentsMDContext builds a context string from AGENTS.md files
func BuildAgentsMDContext(agentsFiles []*AgentsMD, workspace string, currentPath string) string {
	merged := MergeAgentsMD(agentsFiles, currentPath)
	if merged == nil {
		return ""
	}

	var lines []string

	lines = append(lines, "## Directory Instructions (from AGENTS.md)")
	lines = append(lines, "")

	if merged.Role != "" {
		lines = append(lines, "**Role:** "+merged.Role)
	}

	if len(merged.Instructions) > 0 {
		lines = append(lines, "")
		lines = append(lines, "**Instructions:**")
		for _, inst := range merged.Instructions {
			lines = append(lines, "- "+inst)
		}
	}

	if len(merged.Tools) > 0 {
		lines = append(lines, "")
		lines = append(lines, "**Preferred Tools:** "+strings.Join(merged.Tools, ", "))
	}

	if len(merged.AvoidTools) > 0 {
		lines = append(lines, "")
		lines = append(lines, "**Avoid Tools:** "+strings.Join(merged.AvoidTools, ", "))
	}

	if len(merged.FilePatterns) > 0 {
		lines = append(lines, "")
		lines = append(lines, "**Relevant Files:** "+strings.Join(merged.FilePatterns, ", "))
	}

	if merged.Notes != "" {
		lines = append(lines, "")
		lines = append(lines, "**Notes:**")
		lines = append(lines, merged.Notes)
	}

	lines = append(lines, "")

	return strings.Join(lines, "\n")
}
