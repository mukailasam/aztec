package tui

import (
	"fmt"
	"math/rand"
	"time"
)

// Loading phrases for different states
var (
	// Humor/engagement messages while thinking
	thinkingPhrases = []string{
		"Reading your mind... and the codebase 🧠",
		"Consulting the digital oracle 🔮",
		"Herding cats... I mean, analyzing code 🐱",
		"Brewing fresh bytes of wisdom ☕",
		"Deciphering ancient programming runes 📜",
		"Asking the rubber duck for input 🦆",
		"Convincing the bits to align properly 🔧",
		"Performing advanced keyboard percussion 🎹",
		"Channeling the spirit of Grace Hopper 💻",
		"Translating human to code and back 🔄",
		"Warming up the neural networks 🔥",
		"Making the pixels dance gracefully 💃",
		"Finding the perfect semicolon placement ;",
		"Convincing the compiler to cooperate 🤝",
		"Generating witty comments... just kidding 😄",
	}

	// Action-specific messages
	readingFilePhrases = []string{
		"Peeking into the code vault 🔍",
		"Unrolling the digital scrolls 📖",
		"Reading between the lines 📝",
		"Absorbing knowledge like a sponge 🧽",
	}

	writingFilePhrases = []string{
		"Crafting code with precision 🎨",
		"Writng the next chapter of your story 📚",
		"Planting seeds of functionality 🌱",
		"Forging new files in the code smithy ⚒️",
	}

	editingFilePhrases = []string{
		"Performing digital surgery 🔪",
		"Refactoring with surgical precision 🎯",
		"Swapping bits like a pro card dealer 🃏",
		"Editing faster than a ninja 🥷",
	}

	shellPhrases = []string{
		"Commanding the terminal spirits 👻",
		"Executing orders, captain! 🫡",
		"Running the thing, doing the stuff 🔧",
		"Making the computer do the heavy lifting 💪",
	}

	searchPhrases = []string{
		"Hunting for needles in the codebase haystack 🧵",
		"Searching every nook and cranny 🔦",
		"Playing digital hide and seek 🙈",
		"Finding what you need, stat! 🚨",
	}

	// Progress messages
	progressPhrases = []string{
		"Making progress... %d%% complete",
		"Almost there... %d%% done",
		"Getting closer... %d%%",
	}
)

// LoadingState manages the animated loading display
type LoadingState struct {
	spinnerFrames  []string
	currentFrame   int
	currentPhrase  string
	phraseIndex    int
	state          string
	startTime      time.Time
	lastPhraseTime time.Time
	phraseDuration time.Duration
}

// spinnerFrames are the animated spinner characters
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// NewLoadingState creates a new loading state manager
func NewLoadingState() *LoadingState {
	l := &LoadingState{
		spinnerFrames:  spinnerFrames,
		currentFrame:   rand.Intn(len(spinnerFrames)), // Random start frame
		phraseIndex:    0,
		state:          "thinking",
		startTime:      time.Now(),
		lastPhraseTime: time.Now(),
		phraseDuration: 15 * time.Second, // Natural thinking pace (like a person thinking)
	}
	l.updatePhrase() // Set initial random phrase
	return l
}

// Update advances the loading animation
func (l *LoadingState) Update() {
	// Advance spinner frame (10 FPS animation - smooth rotation)
	l.currentFrame = (l.currentFrame + 1) % len(l.spinnerFrames)

	// Change phrase every 15 seconds (natural thinking pace)
	// Like a person taking time to think before speaking
	if time.Since(l.lastPhraseTime) > l.phraseDuration {
		l.updatePhrase()
		l.lastPhraseTime = time.Now()
	}
}

// updatePhrase selects a new phrase based on current state
func (l *LoadingState) updatePhrase() {
	var phrases []string

	switch l.state {
	case "thinking":
		phrases = thinkingPhrases
	case "reading", "READ_FILE":
		phrases = readingFilePhrases
	case "writing", "WRITE_FILE":
		phrases = writingFilePhrases
	case "editing", "EDIT":
		phrases = editingFilePhrases
	case "shell", "TERMINAL":
		phrases = shellPhrases
	case "searching", "GLOB", "GREP":
		phrases = searchPhrases
	default:
		phrases = thinkingPhrases
	}

	// Pick a random phrase (different from current if possible)
	if len(phrases) > 0 {
		newIndex := rand.Intn(len(phrases))
		// Try to pick different phrase
		if len(phrases) > 1 && newIndex == l.phraseIndex {
			newIndex = (newIndex + 1) % len(phrases)
		}
		l.phraseIndex = newIndex
		l.currentPhrase = phrases[l.phraseIndex]
	}
}

// SetState changes the loading state and updates phrase
func (l *LoadingState) SetState(state string) {
	l.state = state
	l.updatePhrase()
}

// GetSpinner returns the current spinner frame
func (l *LoadingState) GetSpinner() string {
	return l.spinnerFrames[l.currentFrame]
}

// GetPhrase returns the current loading phrase
func (l *LoadingState) GetPhrase() string {
	return l.currentPhrase
}

// GetElapsedTime returns time since loading started
func (l *LoadingState) GetElapsedTime() time.Duration {
	return time.Since(l.startTime)
}

// Reset resets the loading state
func (l *LoadingState) Reset() {
	l.currentFrame = 0
	l.startTime = time.Now()
	l.lastPhraseTime = time.Now()
}

// RenderLoadingDisplay renders the complete loading display
func (l *LoadingState) RenderLoadingDisplay() string {
	elapsed := l.GetElapsedTime().Seconds()

	// Add some variety based on elapsed time
	if elapsed > 30 {
		// After 30 seconds, show encouraging message
		return fmt.Sprintf("  %s %s\n  (This is taking a bit longer, but I'm on it! 💪)",
			l.GetSpinner(),
			l.GetPhrase())
	} else if elapsed > 15 {
		// After 15 seconds, show progress
		return fmt.Sprintf("  %s %s\n  (Still working on it... %ds elapsed ⏱️)",
			l.GetSpinner(),
			l.GetPhrase(),
			int(elapsed))
	} else {
		// Normal display
		return fmt.Sprintf("  %s %s",
			l.GetSpinner(),
			l.GetPhrase())
	}
}

// RenderContextualLoading renders loading message with animated spinner
func RenderContextualLoading(state string, details string, elapsed int, loadingState *LoadingState) string {
	var phrases []string

	switch state {
	case "reading", "READ_FILE":
		phrases = readingFilePhrases
	case "writing", "WRITE_FILE":
		phrases = writingFilePhrases
	case "editing", "EDIT":
		phrases = editingFilePhrases
	case "shell", "TERMINAL":
		phrases = shellPhrases
	case "searching", "GLOB", "GREP":
		phrases = searchPhrases
	default:
		phrases = thinkingPhrases
	}

	// Get animated spinner frame (like qwen-code/ollama)
	spinners := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	spinner := spinners[elapsed%len(spinners)]

	// Use the phrase from loadingState (single source of truth)
	// This ensures phrases change only every 5 seconds, not faster
	phrase := loadingState.GetPhrase()
	if phrase == "" {
		// Fallback if no phrase set
		phraseIndex := (elapsed / 5) % len(phrases)
		phrase = phrases[phraseIndex]
	}

	// Format with spinner at start
	if details != "" {
		return fmt.Sprintf("  %s %s\n     Working on: %s", spinner, phrase, details)
	}

	return fmt.Sprintf("  %s %s", spinner, phrase)
}

// GetEngagingMessage returns an engaging message for the current state
func GetEngagingMessage(state string, elapsed int) string {
	messages := make(map[string][]string)

	messages["thinking"] = []string{
		"Thinking hard... 🤔",
		"Processing your genius idea... 💡",
		"Connecting the dots... 🔗",
		"Brainstorming solutions... 🌩️",
	}

	messages["working"] = []string{
		"Working my magic... ✨",
		"Crafting something beautiful... 🎨",
		"Building your vision... 🏗️",
		"Making it happen... 💪",
	}

	messages["waiting"] = []string{
		"Waiting for the model to respond... ⏳",
		"Patience is a virtue... 😌",
		"Good things come to those who wait... 🎁",
		"Almost ready... 🚀",
	}

	// Get messages for current state
	stateMessages := messages[state]
	if stateMessages == nil {
		stateMessages = messages["thinking"]
	}

	// Pick message based on elapsed time
	index := (elapsed / 3) % len(stateMessages)
	return stateMessages[index]
}

// init seeds the random number generator
func init() {
	rand.Seed(time.Now().UnixNano())
}
