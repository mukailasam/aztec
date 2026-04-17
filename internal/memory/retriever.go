package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Retriever provides context-aware memory retrieval
type Retriever struct {
	store Store
}

// NewRetriever creates a new memory retriever
func NewRetriever(store Store) *Retriever {
	return &Retriever{
		store: store,
	}
}

// SessionSuggestion represents a suggested session to reference
type SessionSuggestion struct {
	Session   *SessionSummary
	Relevance float64 // 0.0 - 1.0
	Reason    string
}

// ActionSuggestion represents a suggested action based on past patterns
type ActionSuggestion struct {
	Pattern   *LearnedPattern
	Relevance float64
	Reason    string
}

// FindRelevantSessions finds sessions relevant to the current context
func (r *Retriever) FindRelevantSessions(ctx context.Context, contextStr string, limit int) ([]*SessionSuggestion, error) {
	// Search by workspace
	sessions, err := r.store.ListSessions(ctx, SessionFilters{Limit: 100})
	if err != nil {
		return nil, err
	}

	var suggestions []*SessionSuggestion

	for _, session := range sessions {
		relevance := 0.0
		reasons := []string{}

		// Check workspace match
		if strings.Contains(contextStr, session.Workspace) {
			relevance += 0.4
			reasons = append(reasons, "same workspace")
		}

		// Check tags match
		contextLower := strings.ToLower(contextStr)
		for _, tag := range session.Tags {
			if strings.Contains(contextLower, strings.ToLower(tag)) {
				relevance += 0.2
				reasons = append(reasons, fmt.Sprintf("tag: %s", tag))
			}
		}

		// Check outcome match
		if strings.Contains(contextLower, strings.ToLower(session.Outcome)) {
			relevance += 0.3
			reasons = append(reasons, "similar task")
		}

		// Recent sessions get a boost
		daysSince := time.Since(session.StartTime).Hours() / 24
		if daysSince < 7 {
			relevance += 0.1
		}

		if relevance > 0.3 {
			suggestions = append(suggestions, &SessionSuggestion{
				Session:   &session,
				Relevance: relevance,
				Reason:    strings.Join(reasons, ", "),
			})
		}
	}

	// Sort by relevance
	sort.Slice(suggestions, func(i, j int) bool {
		return suggestions[i].Relevance > suggestions[j].Relevance
	})

	if limit > 0 && len(suggestions) > limit {
		suggestions = suggestions[:limit]
	}

	return suggestions, nil
}

// GetLearnedPatterns retrieves patterns relevant to the current context
func (r *Retriever) GetLearnedPatterns(ctx context.Context, workspace string, contextStr string) ([]*LearnedPattern, error) {
	patterns, err := r.store.GetPatterns(ctx, workspace)
	if err != nil {
		return nil, err
	}

	// Filter by context relevance
	contextLower := strings.ToLower(contextStr)
	var relevant []*LearnedPattern

	for _, pattern := range patterns {
		if strings.Contains(contextLower, strings.ToLower(pattern.Name)) ||
		   strings.Contains(contextLower, strings.ToLower(pattern.Description)) ||
		   strings.Contains(contextLower, strings.ToLower(pattern.Context)) {
			relevant = append(relevant, pattern)
		}
	}

	return relevant, nil
}

// SuggestActions suggests actions based on past successful patterns
func (r *Retriever) SuggestActions(ctx context.Context, workspace string, contextStr string) ([]*ActionSuggestion, error) {
	patterns, err := r.store.GetPatterns(ctx, workspace)
	if err != nil {
		return nil, err
	}

	var suggestions []*ActionSuggestion
	contextLower := strings.ToLower(contextStr)

	for _, pattern := range patterns {
		relevance := 0.0
		reasons := []string{}

		// Check name/description match
		if strings.Contains(contextLower, strings.ToLower(pattern.Name)) {
			relevance += 0.4
			reasons = append(reasons, "matching pattern name")
		}

		if strings.Contains(contextLower, strings.ToLower(pattern.Description)) {
			relevance += 0.3
			reasons = append(reasons, "matching description")
		}

		// High success count boost
		if pattern.SuccessCount >= 5 {
			relevance += 0.2
			reasons = append(reasons, fmt.Sprintf("used successfully %d times", pattern.SuccessCount))
		}

		// Recently used boost
		daysSince := time.Since(pattern.LastUsed).Hours() / 24
		if daysSince < 14 {
			relevance += 0.1
			reasons = append(reasons, "recently used")
		}

		if relevance > 0.3 {
			suggestions = append(suggestions, &ActionSuggestion{
				Pattern:   pattern,
				Relevance: relevance,
				Reason:    strings.Join(reasons, ", "),
			})
		}
	}

	// Sort by relevance
	sort.Slice(suggestions, func(i, j int) bool {
		return suggestions[i].Relevance > suggestions[j].Relevance
	})

	return suggestions, nil
}

// GetProjectContext builds a context string from project knowledge
func (r *Retriever) GetProjectContext(ctx context.Context, projectPath string) (string, error) {
	knowledge, err := r.store.GetKnowledge(ctx, projectPath)
	if err != nil {
		return "", err
	}

	if knowledge == nil || len(knowledge.Facts) == 0 {
		return "", nil
	}

	var sb strings.Builder
	sb.WriteString("## Project Knowledge\n\n")

	// Group facts by category
	factsByCategory := make(map[string][]Fact)
	for _, fact := range knowledge.Facts {
		factsByCategory[fact.Category] = append(factsByCategory[fact.Category], fact)
	}

	for category, facts := range factsByCategory {
		sb.WriteString(fmt.Sprintf("### %s\n", category))
		for _, fact := range facts {
			if fact.Confidence > 0.7 {
				sb.WriteString(fmt.Sprintf("- %s\n", fact.Content))
			}
		}
		sb.WriteString("\n")
	}

	return sb.String(), nil
}

// LearnPattern records a successful pattern
func (r *Retriever) LearnPattern(ctx context.Context, workspace string, name string, description string, contextStr string, steps []string, tags []string) error {
	pattern := &LearnedPattern{
		Name:         name,
		Description:  description,
		Workspace:    workspace,
		Context:      contextStr,
		Steps:        steps,
		SuccessCount: 1,
		LastUsed:     time.Now(),
		Tags:         tags,
	}

	return r.store.SavePattern(ctx, pattern)
}

// IncrementPatternUsage increments the usage count of a pattern
func (r *Retriever) IncrementPatternUsage(ctx context.Context, patternID string) error {
	patterns, err := r.store.GetPatterns(ctx, "")
	if err != nil {
		return err
	}

	for _, pattern := range patterns {
		if pattern.ID == patternID {
			pattern.SuccessCount++
			pattern.LastUsed = time.Now()
			return r.store.SavePattern(ctx, pattern)
		}
	}

	return fmt.Errorf("pattern not found: %s", patternID)
}

// AddProjectFact adds a fact about a project
func (r *Retriever) AddProjectFact(ctx context.Context, projectPath string, content string, category string, confidence float64) error {
	knowledge, err := r.store.GetKnowledge(ctx, projectPath)
	if err != nil {
		return err
	}

	if knowledge == nil {
		knowledge = &ProjectKnowledge{
			ProjectPath: projectPath,
			Facts:       []Fact{},
		}
	}

	fact := Fact{
		ID:        fmt.Sprintf("fact_%d", time.Now().UnixNano()),
		Content:   content,
		Category:  category,
		Confidence: confidence,
		CreatedAt: time.Now(),
	}

	knowledge.Facts = append(knowledge.Facts, fact)
	return r.store.SaveKnowledge(ctx, knowledge)
}
