// Package system provides shell command analysis and safety checking.
package system

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// RiskLevel represents the risk level of a command
type RiskLevel string

const (
	RiskLow      RiskLevel = "low"       // Safe read-only operations
	RiskMedium   RiskLevel = "medium"    // Write operations in workspace
	RiskHigh     RiskLevel = "high"      // Potentially destructive
	RiskCritical RiskLevel = "critical"  // Never auto-approve
)

// CommandAnalysis represents the result of analyzing a shell command
type CommandAnalysis struct {
	Command       string            `json:"command"`
	IsReadOnly    bool              `json:"is_read_only"`
	RiskLevel     RiskLevel         `json:"risk_level"`
	AffectedPaths []string          `json:"affected_paths"`
	ModifiesSystem bool             `json:"modifies_system"`
	RequiresNetwork bool             `json:"requires_network"`
	OutsideWorkspace bool           `json:"outside_workspace"`
	Explanation   string            `json:"explanation"`
	AutoApprove   bool              `json:"auto_approve"`
	ParsedCommands []ParsedCommand  `json:"parsed_commands"`
}

// ParsedCommand represents a single parsed command
type ParsedCommand struct {
	Cmd      string   `json:"cmd"`
	Args     []string `json:"args"`
	IsSafe   bool     `json:"is_safe"`
	Reason   string   `json:"reason"`
}

// AnalyzeShellCommand analyzes a shell command for safety
func AnalyzeShellCommand(cmd string, workspace string) (*CommandAnalysis, error) {
	analysis := &CommandAnalysis{
		Command:       cmd,
		IsReadOnly:    true,
		RiskLevel:     RiskLow,
		AffectedPaths: []string{},
		AutoApprove:   false,
	}

	// Parse the command
	file, err := syntax.NewParser().Parse(strings.NewReader(cmd), "")
	if err != nil {
		// If parsing fails, fall back to regex-based analysis
		return analyzeWithRegex(cmd, workspace)
	}

	// Walk the AST and analyze each statement
	walker := &commandWalker{
		analysis:  analysis,
		workspace: workspace,
	}

	syntax.Walk(file, walker.visit)

	// Determine final risk level and auto-approve status
	analysis.determineRiskLevel(workspace)

	return analysis, nil
}

// commandWalker walks the shell AST
type commandWalker struct {
	analysis  *CommandAnalysis
	workspace string
}

// visit is called for each node in the AST
func (w *commandWalker) visit(node syntax.Node) bool {
	switch n := node.(type) {
	case *syntax.CallExpr:
		w.analyzeCallExpr(n)
	case *syntax.BinaryCmd:
		// Handle pipes, &&, ||, etc.
		return true
	case *syntax.IfClause:
		return true
	case *syntax.WhileClause:
		return true
	case *syntax.ForClause:
		return true
	case *syntax.FuncDecl:
		return true
	}
	return true
}

// analyzeCallExpr analyzes a command call expression
func (w *commandWalker) analyzeCallExpr(n *syntax.CallExpr) {
	if len(n.Args) == 0 {
		return
	}

	// Get the command name
	cmdName := w.literalToString(n.Args[0])

	// Get arguments
	args := make([]string, 0, len(n.Args)-1)
	for _, arg := range n.Args[1:] {
		args = append(args, w.literalToString(arg))
	}

	parsed := ParsedCommand{
		Cmd:  cmdName,
		Args: args,
	}

	// Analyze the command
	isSafe, reason := w.analyzeCommand(cmdName, args)
	parsed.IsSafe = isSafe
	parsed.Reason = reason

	w.analysis.ParsedCommands = append(w.analysis.ParsedCommands, parsed)

	// Update analysis based on command
	if !isSafe {
		w.analysis.IsReadOnly = false
	}

	// Check for network operations
	if w.requiresNetwork(cmdName) {
		w.analysis.RequiresNetwork = true
	}

	// Check for system modifications
	if w.modifiesSystem(cmdName) {
		w.analysis.ModifiesSystem = true
	}

	// Collect affected paths
	paths := w.extractPaths(cmdName, args)
	w.analysis.AffectedPaths = append(w.analysis.AffectedPaths, paths...)
}

// analyzeCommand analyzes a specific command
func (w *commandWalker) analyzeCommand(cmdName string, args []string) (bool, string) {
	// Safe read-only commands
	safeCommands := []string{
		"ls", "dir", "cat", "head", "tail", "less", "more",
		"grep", "egrep", "fgrep", "zgrep",
		"find", "locate", "which", "whereis", "type",
		"pwd", "cd", "dirs", "popd", "pushd",
		"echo", "printf", "true", "false",
		"wc", "sort", "uniq", "cut", "tr",
		"awk", "sed", "jq", "yq",
		"git status", "git diff", "git log", "git branch", "git remote",
		"go version", "go env", "go list", "go doc",
		"node --version", "npm --version", "python --version",
		"docker ps", "docker images", "docker version",
	}

	for _, safe := range safeCommands {
		if cmdName == safe || strings.HasPrefix(cmdName, safe+" ") {
			return true, "Read-only command"
		}
	}

	// Check for dangerous patterns
	dangerousPatterns := map[string]string{
		`rm\s+-[rf]`:         "Recursive or force delete",
		`rmdir\s+/s`:         "Windows recursive delete",
		`del\s+/[fqs]`:       "Windows force delete",
		`format`:             "Disk format command",
		`mkfs`:               "Filesystem creation",
		`dd\s+`:              "Low-level disk operation",
		`chmod\s+[0-7]*[67]`: "Setting dangerous permissions",
		`chown\s+root`:       "Changing ownership to root",
		`sudo\s+`:            "Elevated privileges",
		`doas\s+`:            "Elevated privileges",
		`pkexec\s+`:          "Polkit execution",
		`curl.*\|\s*(ba)?sh`: "Curl pipe to shell",
		`wget.*\|\s*(ba)?sh`: "Wget pipe to shell",
		`nc\s+.*-e`:          "Netcat with execute",
		`bash\s+-c\s+.*eval`: "Bash eval",
	}

	cmdStr := cmdName + " " + strings.Join(args, " ")
	for pat, reason := range dangerousPatterns {
		if matched, _ := regexp.MatchString(pat, cmdStr); matched {
			return false, reason
		}
	}

	// Write operations (medium risk)
	writeCommands := []string{
		"touch", "mkdir", "cp", "mv", "rsync",
		"npm install", "npm update", "npm ci",
		"go get", "go mod", "go build", "go test",
		"pip install", "pip uninstall",
		"cargo build", "cargo test",
		"make", "cmake", "ninja",
		"git add", "git commit", "git checkout", "git merge", "git rebase",
		"docker build", "docker run", "docker-compose",
	}

	for _, write := range writeCommands {
		if cmdName == write || strings.HasPrefix(cmdName, write+" ") {
			return false, "Write or build operation"
		}
	}

	return false, "Unknown command - requires review"
}

// requiresNetwork checks if command requires network access
func (w *commandWalker) requiresNetwork(cmdName string) bool {
	networkCommands := []string{
		"curl", "wget", "fetch", "httpie",
		"git clone", "git pull", "git push", "git fetch",
		"npm install", "npm publish", "yarn", "pnpm",
		"pip install", "pip download",
		"go get", "go mod download", "go mod tidy",
		"cargo fetch", "cargo publish",
		"docker pull", "docker push",
		"ssh", "scp", "sftp", "rsync",
		"nc", "netcat", "telnet",
	}

	for _, net := range networkCommands {
		if cmdName == net || strings.HasPrefix(cmdName, net+" ") {
			return true
		}
	}
	return false
}

// modifiesSystem checks if command modifies system state
func (w *commandWalker) modifiesSystem(cmdName string) bool {
	systemCommands := []string{
		"sudo", "doas", "pkexec", "su",
		"systemctl", "service", "initctl",
		"apt", "apt-get", "yum", "dnf", "pacman", "brew",
		"msiexec", "choco", "winget",
		"shutdown", "reboot", "poweroff", "halt",
		"useradd", "userdel", "usermod",
		"groupadd", "groupdel",
		"mount", "umount",
		"iptables", "firewall-cmd", "ufw",
	}

	for _, sys := range systemCommands {
		if cmdName == sys || strings.HasPrefix(cmdName, sys+" ") {
			return true
		}
	}
	return false
}

// extractPaths extracts file paths from command arguments
func (w *commandWalker) extractPaths(cmdName string, args []string) []string {
	var paths []string

	// Commands that take file paths
	pathCommands := map[string]int{
		"cat":   0,
		"rm":    0,
		"cp":    1,
		"mv":    1,
		"chmod": 1,
		"chown": 1,
		"touch": 0,
		"mkdir": 0,
		"ls":    0,
		"head":  0,
		"tail":  0,
		"grep":  1,
	}

	if idx, ok := pathCommands[cmdName]; ok {
		for i := idx; i < len(args); i++ {
			arg := args[i]
			// Skip flags
			if strings.HasPrefix(arg, "-") {
				// Skip flag value if present
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
					// Check if flag takes argument
					if !strings.Contains(arg, "=") {
						i++
					}
				}
				continue
			}
			paths = append(paths, arg)
		}
	}

	return paths
}

// literalToString converts a syntax.Word to string
func (w *commandWalker) literalToString(node *syntax.Word) string {
	if node == nil {
		return ""
	}
	
	// Simple case: just return the literal value
	// For complex cases with variables, we'd need more sophisticated handling
	var sb strings.Builder
	for _, part := range node.Parts {
		if lit, ok := part.(*syntax.Lit); ok {
			sb.WriteString(lit.Value)
		}
	}
	return sb.String()
}

// determineRiskLevel determines the overall risk level
func (a *CommandAnalysis) determineRiskLevel(workspace string) {
	// Check if any paths are outside workspace
	for _, path := range a.AffectedPaths {
		if !isPathInWorkspace(path, workspace) {
			a.OutsideWorkspace = true
			break
		}
	}

	// Determine risk level
	if a.ModifiesSystem {
		a.RiskLevel = RiskCritical
		a.Explanation = "Command modifies system state"
		return
	}

	if a.OutsideWorkspace {
		a.RiskLevel = RiskHigh
		a.Explanation = "Command affects paths outside workspace"
		return
	}

	// Check for dangerous patterns in parsed commands
	for _, parsed := range a.ParsedCommands {
		if strings.Contains(parsed.Reason, "delete") ||
		   strings.Contains(parsed.Reason, "format") ||
		   strings.Contains(parsed.Reason, "privilege") ||
		   strings.Contains(parsed.Reason, "eval") {
			a.RiskLevel = RiskCritical
			a.Explanation = parsed.Reason
			return
		}
	}

	if !a.IsReadOnly {
		a.RiskLevel = RiskMedium
		a.Explanation = "Write or build operation in workspace"
		return
	}

	a.RiskLevel = RiskLow
	a.Explanation = "Safe read-only operation"
	a.AutoApprove = true
}

// analyzeWithRegex falls back to regex-based analysis when parsing fails
func analyzeWithRegex(cmd string, workspace string) (*CommandAnalysis, error) {
	analysis := &CommandAnalysis{
		Command: cmd,
	}

	cmdLower := strings.ToLower(cmd)

	// Check for dangerous patterns
	dangerousPatterns := []struct {
		pattern string
		reason  string
		level   RiskLevel
	}{
		{`rm\s+-[rf]`, "Recursive or force delete", RiskCritical},
		{`rmdir\s+/s`, "Windows recursive delete", RiskCritical},
		{`del\s+/[fqs]`, "Windows force delete", RiskCritical},
		{`format`, "Disk format command", RiskCritical},
		{`mkfs`, "Filesystem creation", RiskCritical},
		{`sudo\s+`, "Elevated privileges", RiskCritical},
		{`curl.*\|\s*(ba)?sh`, "Curl pipe to shell", RiskCritical},
		{`wget.*\|\s*(ba)?sh`, "Wget pipe to shell", RiskCritical},
		{`chmod\s+[0-7]*[67]`, "Setting dangerous permissions", RiskHigh},
		{`chown\s+root`, "Changing ownership to root", RiskHigh},
		{`touch`, "File creation", RiskMedium},
		{`mkdir`, "Directory creation", RiskMedium},
		{`cp\s+`, "Copy operation", RiskMedium},
		{`mv\s+`, "Move operation", RiskMedium},
		{`npm\s+install`, "Package installation", RiskMedium},
		{`go\s+get`, "Go module download", RiskMedium},
	}

	for _, dp := range dangerousPatterns {
		if matched, _ := regexp.MatchString(dp.pattern, cmdLower); matched {
			analysis.RiskLevel = dp.level
			analysis.Explanation = dp.reason
			analysis.IsReadOnly = false
			break
		}
	}

	if analysis.RiskLevel == "" {
		analysis.RiskLevel = RiskLow
		analysis.IsReadOnly = true
		analysis.AutoApprove = true
		analysis.Explanation = "Appears to be a safe command"
	}

	analysis.determineRiskLevel(workspace)
	return analysis, nil
}

// isPathInWorkspace checks if a path is within the workspace
func isPathInWorkspace(path string, workspace string) bool {
	if path == "" {
		return true
	}

	// Clean and resolve paths
	cleanPath := filepath.Clean(path)
	cleanWorkspace := filepath.Clean(workspace)

	// Handle relative paths
	if !filepath.IsAbs(cleanPath) {
		cleanPath = filepath.Join(workspace, cleanPath)
	}

	// Check if path is within workspace
	rel, err := filepath.Rel(cleanWorkspace, cleanPath)
	if err != nil {
		return false
	}

	// If relative path starts with "..", it's outside workspace
	return !strings.HasPrefix(rel, "..")
}

// ShouldAutoApprove determines if a command should be auto-approved
func ShouldAutoApprove(cmd string, workspace string, trustedDirs []string) bool {
	analysis, err := AnalyzeShellCommand(cmd, workspace)
	if err != nil {
		return false
	}

	// Never auto-approve critical risk
	if analysis.RiskLevel == RiskCritical {
		return false
	}

	// Auto-approve low risk in workspace
	if analysis.RiskLevel == RiskLow && !analysis.OutsideWorkspace {
		return true
	}

	// Check trusted directories
	for _, dir := range trustedDirs {
		for _, path := range analysis.AffectedPaths {
			if isPathInWorkspace(path, filepath.Join(workspace, dir)) {
				return analysis.RiskLevel == RiskMedium
			}
		}
	}

	return false
}

// GetRiskEmoji returns an emoji for the risk level
func GetRiskEmoji(level RiskLevel) string {
	switch level {
	case RiskLow:
		return "✅"
	case RiskMedium:
		return "⚠️"
	case RiskHigh:
		return "🚫"
	case RiskCritical:
		return "⛔"
	default:
		return "❓"
	}
}

// FormatAnalysis returns a human-readable analysis summary
func FormatAnalysis(analysis *CommandAnalysis) string {
	var sb strings.Builder
	
	sb.WriteString(fmt.Sprintf("%s Risk Level: %s\n", GetRiskEmoji(analysis.RiskLevel), analysis.RiskLevel))
	sb.WriteString(fmt.Sprintf("Read-Only: %v\n", analysis.IsReadOnly))
	sb.WriteString(fmt.Sprintf("Explanation: %s\n", analysis.Explanation))
	
	if analysis.RequiresNetwork {
		sb.WriteString("⚡ Requires network access\n")
	}
	
	if analysis.ModifiesSystem {
		sb.WriteString("🔧 Modifies system state\n")
	}
	
	if analysis.OutsideWorkspace {
		sb.WriteString("📁 Affects paths outside workspace\n")
	}
	
	if len(analysis.AffectedPaths) > 0 {
		sb.WriteString(fmt.Sprintf("Affected paths: %v\n", analysis.AffectedPaths))
	}
	
	return sb.String()
}
