// Package dialogue provides voice interaction and dialogue management
package dialogue

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/core"
)

// =============================================================================
// Types
// =============================================================================

// Speaker represents a dialogue speaker
type Speaker struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Role      string  `json:"role"`
	Gender    string  `json:"gender"`
	VoiceType string  `json:"voiceType"`
	Pitch     float64 `json:"pitch"`
	Rate      float64 `json:"rate"`
	Volume    float64 `json:"volume"`
	Language  string  `json:"language"`
	Enabled   bool    `json:"enabled"`
}

// Emotion represents the emotional tone of speech
type Emotion string

const (
	EmotionNeutral      Emotion = "neutral"
	EmotionHappy        Emotion = "happy"
	EmotionAngry        Emotion = "angry"
	EmotionSad          Emotion = "sad"
	EmotionTeasing      Emotion = "teasing"
	EmotionSensual      Emotion = "sensual"
	EmotionCommanding   Emotion = "commanding"
	EmotionNurturing    Emotion = "nurturing"
	EmotionWhisper      Emotion = "whisper"
	EmotionExcited      Emotion = "excited"
	EmotionDisappointed Emotion = "disappointed"
	EmotionProud        Emotion = "proud"
	EmotionAnnoyed      Emotion = "annoyed"
	EmotionPlayful      Emotion = "playful"
	EmotionStern        Emotion = "stern"
)

// Intent represents the purpose of an utterance
type Intent string

const (
	IntentInformation   Intent = "information"
	IntentCommand       Intent = "command"
	IntentFeedback      Intent = "feedback"
	IntentQuestion      Intent = "question"
	IntentTease         Intent = "tease"
	IntentReward        Intent = "reward"
	IntentPunishment    Intent = "punishment"
	IntentWarning       Intent = "warning"
	IntentEncouragement Intent = "encouragement"
	IntentInstruction   Intent = "instruction"
	IntentNarration     Intent = "narration"
	IntentAmbience      Intent = "ambience"
)

// SeverityLevel represents the severity of a motion violation
type SeverityLevel string

const (
	SeverityLow      SeverityLevel = "low"
	SeverityMedium   SeverityLevel = "medium"
	SeverityHigh     SeverityLevel = "high"
	SeverityCritical SeverityLevel = "critical"
)

// Utterance represents a single speech utterance
type Utterance struct {
	ID          string   `json:"id"`
	Text        string   `json:"text"`
	SpeakerID   string   `json:"speakerId"`
	Listeners   []string `json:"listeners,omitempty"`
	Pitch       float64  `json:"pitch"`
	Rate        float64  `json:"rate"`
	Volume      float64  `json:"volume"`
	Emotion     Emotion  `json:"emotion"`
	Intent      Intent   `json:"intent"`
	TimestampMs int64    `json:"timestampMs"`
	IsQueued    bool     `json:"isQueued"`
	IsSpeaking  bool     `json:"isSpeaking"`
	IsCompleted bool     `json:"isCompleted"`
	IsCancelled bool     `json:"isCancelled"`
}

// DialogueContext represents the current dialogue context
type DialogueContext struct {
	SessionID           string                 `json:"sessionId"`
	GameID              string                 `json:"gameId"`
	UserID              string                 `json:"userId"`
	ActiveSpeakers      []string               `json:"activeSpeakers"`
	CurrentSpeaker      string                 `json:"currentSpeaker"`
	LastSpeaker         string                 `json:"lastSpeaker"`
	ConversationHistory []string               `json:"conversationHistory"`
	Metadata            map[string]interface{} `json:"metadata,omitempty"`
}

// DialogueTemplate represents a reusable dialogue template
type DialogueTemplate struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Category    string   `json:"category"`
	Variants    []string `json:"variants"`
	Triggers    []string `json:"triggers"`
	SpeakerID   string   `json:"speakerId"`
	Emotion     Emotion  `json:"emotion"`
	Intent      Intent   `json:"intent"`
	Probability float64  `json:"probability"`
	Enabled     bool     `json:"enabled"`
}

// SpeakingState represents the current speaking state
type SpeakingState string

const (
	SpeakingStateIdle     SpeakingState = "idle"
	SpeakingStateQueued   SpeakingState = "queued"
	SpeakingStateSpeaking SpeakingState = "speaking"
	SpeakingStatePaused   SpeakingState = "paused"
	SpeakingStateError    SpeakingState = "error"
)

// DialogueStats represents dialogue statistics
type DialogueStats struct {
	TotalUtterances      int            `json:"totalUtterances"`
	TotalCharacters      int            `json:"totalCharacters"`
	UtterancesCompleted  int            `json:"utterancesCompleted"`
	UtterancesCancelled  int            `json:"utterancesCancelled"`
	UtterancesDropped    int            `json:"utterancesDropped"`
	SpeechErrors         int            `json:"speechErrors"`
	SpeakerCounts        map[string]int `json:"speakerCounts"`
	EmotionCounts        map[string]int `json:"emotionCounts"`
	IntentCounts         map[string]int `json:"intentCounts"`
	FirstUtteranceTimeMs int64          `json:"firstUtteranceTimeMs"`
	LastUtteranceTimeMs  int64          `json:"lastUtteranceTimeMs"`
	AverageDurationMs    float64        `json:"averageDurationMs"`
}

// =============================================================================
// Configuration
// =============================================================================

// DialogueConfig holds configuration for the DialogueAgent
type DialogueConfig struct {
	// TTS settings
	EnableTTS     bool    `json:"enableTTS"`
	DefaultVoice  string  `json:"defaultVoice"`
	DefaultPitch  float64 `json:"defaultPitch"`
	DefaultRate   float64 `json:"defaultRate"`
	DefaultVolume float64 `json:"defaultVolume"`

	// STT settings
	EnableSTT           bool   `json:"enableSTT"`
	STTLanguage         string `json:"sttLanguage"`
	ContinuousListening bool   `json:"continuousListening"`
	AutoPunctuation     bool   `json:"autoPunctuation"`

	// Dialogue settings
	QueueUtterances  bool `json:"queueUtterances"`
	MaxQueueSize     int  `json:"maxQueueSize"`
	InterruptCurrent bool `json:"interruptCurrent"`
	HistorySize      int  `json:"historySize"`

	// Behavior settings
	RespondToUser       bool    `json:"respondToUser"`
	UseTemplates        bool    `json:"useTemplates"`
	TemplateProbability float64 `json:"templateProbability"`

	// Defaults
	DefaultSpeaker string `json:"defaultSpeaker"`
}

// DefaultDialogueConfig returns a default configuration
func DefaultDialogueConfig() DialogueConfig {
	return DialogueConfig{
		EnableTTS:           true,
		DefaultVoice:        "en_female_sensual_01",
		DefaultPitch:        1.0,
		DefaultRate:         1.0,
		DefaultVolume:       0.8,
		EnableSTT:           true,
		STTLanguage:         "en-US",
		ContinuousListening: false,
		AutoPunctuation:     true,
		QueueUtterances:     true,
		MaxQueueSize:        10,
		InterruptCurrent:    false,
		HistorySize:         50,
		RespondToUser:       true,
		UseTemplates:        true,
		TemplateProbability: 0.7,
		DefaultSpeaker:      "mistress",
	}
}

// =============================================================================
// Dialogue Agent
// =============================================================================

// DialogueAgent manages dialogue and voice interaction
type DialogueAgent struct {
	*core.BaseAgent

	mu sync.RWMutex

	// Configuration
	config DialogueConfig

	// State
	state          SpeakingState
	dialogueActive bool

	// Speakers
	speakers       map[string]Speaker
	defaultSpeaker string
	currentSpeaker string

	// Context
	context DialogueContext

	// Templates
	templates map[string]DialogueTemplate

	// Queue
	utteranceQueue   []Utterance
	currentUtterance *Utterance

	// Statistics
	stats DialogueStats

	// TTS/STT callbacks (to be set by integration)
	speakFunc          func(text, voice string, pitch, rate, volume float64) bool
	stopSpeakFunc      func() bool
	pauseSpeakFunc     func() bool
	resumeSpeakFunc    func() bool
	isSpeakingFunc     func() bool
	userSpeechFunc     func() (string, float64, error)
	startListeningFunc func() error
	stopListeningFunc  func() error

	// Counters
	utteranceCounter int
}

// NewDialogueAgent creates a new DialogueAgent
func NewDialogueAgent() *DialogueAgent {
	agent := &DialogueAgent{
		BaseAgent: core.NewBaseAgent(
			"dialogue",
			"Dialogue Agent",
			"Manages dialogue and voice interaction",
		),
		config:         DefaultDialogueConfig(),
		state:          SpeakingStateIdle,
		dialogueActive: false,
		speakers:       make(map[string]Speaker),
		templates:      make(map[string]DialogueTemplate),
		utteranceQueue: make([]Utterance, 0),
		stats: DialogueStats{
			SpeakerCounts: make(map[string]int),
			EmotionCounts: make(map[string]int),
			IntentCounts:  make(map[string]int),
		},
		utteranceCounter: 0,
	}

	// Set agent properties
	config := agent.GetConfig()
	config.Priority = core.AgentPriorityHigh
	config.Enabled = true
	config.AutoStart = true
	agent.SetConfig(config)

	// Initialize speakers and templates
	agent.initializeSpeakers()
	agent.initializeTemplates()

	return agent
}

// =============================================================================
// Agent Lifecycle
// =============================================================================

// Initialize initializes the agent
func (a *DialogueAgent) Initialize(config core.AgentConfig) error {
	if err := a.BaseAgent.Initialize(config); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.state = SpeakingStateIdle
	a.dialogueActive = false
	a.utteranceQueue = make([]Utterance, 0)
	a.currentUtterance = nil

	// Set up message handlers
	a.setupMessageHandlers()

	a.LogInfo("DialogueAgent initialized")
	return nil
}

// Start starts the agent
func (a *DialogueAgent) Start() error {
	if err := a.BaseAgent.Start(); err != nil {
		return err
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.dialogueActive = true
	a.state = SpeakingStateIdle

	// Start STT if enabled
	if a.config.EnableSTT && a.startListeningFunc != nil {
		if err := a.startListeningFunc(); err != nil {
			a.LogWarning(fmt.Sprintf("Failed to start listening: %v", err))
		}
	}

	// Start processing queue
	go a.processQueue()

	a.LogInfo("DialogueAgent started - voice feedback active")
	return nil
}

// Stop stops the agent
func (a *DialogueAgent) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Stop STT if listening
	if a.stopListeningFunc != nil {
		a.stopListeningFunc()
	}

	// Stop current utterance
	if a.stopSpeakFunc != nil {
		a.stopSpeakFunc()
	}

	// Clear queue
	a.utteranceQueue = make([]Utterance, 0)
	a.currentUtterance = nil
	a.state = SpeakingStateIdle
	a.dialogueActive = false

	return a.BaseAgent.Stop()
}

// =============================================================================
// Configuration
// =============================================================================

// SetConfig sets the agent configuration
func (a *DialogueAgent) SetConfig(config core.AgentConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.BaseAgent.SetConfig(config)
}

// SetDialogueConfig sets the dialogue-specific configuration
func (a *DialogueAgent) SetDialogueConfig(config DialogueConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.config = config

	// Update default speaker if set
	if config.DefaultSpeaker != "" && a.speakers[config.DefaultSpeaker] != (Speaker{}) {
		a.defaultSpeaker = config.DefaultSpeaker
	}

	a.LogInfo("Dialogue configuration updated")
}

// =============================================================================
// Hardware Integration (TTS/STT)
// =============================================================================

// SetTTSCallbacks sets the TTS callback functions
func (a *DialogueAgent) SetTTSCallbacks(
	speak func(text, voice string, pitch, rate, volume float64) bool,
	stop func() bool,
	pause func() bool,
	resume func() bool,
	isSpeaking func() bool,
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.speakFunc = speak
	a.stopSpeakFunc = stop
	a.pauseSpeakFunc = pause
	a.resumeSpeakFunc = resume
	a.isSpeakingFunc = isSpeaking

	a.LogInfo("TTS callbacks set")
}

// SetSTTCallbacks sets the STT callback functions
func (a *DialogueAgent) SetSTTCallbacks(
	userSpeech func() (string, float64, error),
	startListening func() error,
	stopListening func() error,
) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.userSpeechFunc = userSpeech
	a.startListeningFunc = startListening
	a.stopListeningFunc = stopListening

	a.LogInfo("STT callbacks set")
}

// =============================================================================
// Speaker Management
// =============================================================================

func (a *DialogueAgent) initializeSpeakers() {
	// Mistress speaker
	a.speakers["mistress"] = Speaker{
		ID:        "mistress",
		Name:      "Mistress",
		Role:      "dominant",
		Gender:    "female",
		VoiceType: "sensual_strict",
		Pitch:     0.9,
		Rate:      0.95,
		Volume:    1.0,
		Language:  "en",
		Enabled:   true,
	}

	// Slave speaker
	a.speakers["slave"] = Speaker{
		ID:        "slave",
		Name:      "Slave",
		Role:      "submissive",
		Gender:    "male",
		VoiceType: "submissive",
		Pitch:     1.0,
		Rate:      1.0,
		Volume:    0.9,
		Language:  "en",
		Enabled:   true,
	}

	// System speaker
	a.speakers["system"] = Speaker{
		ID:        "system",
		Name:      "System",
		Role:      "system",
		Gender:    "neutral",
		VoiceType: "neutral",
		Pitch:     1.0,
		Rate:      1.0,
		Volume:    0.8,
		Language:  "en",
		Enabled:   true,
	}

	a.defaultSpeaker = "mistress"
	a.currentSpeaker = a.defaultSpeaker

	a.LogInfo(fmt.Sprintf("Initialized %d speakers", len(a.speakers)))
}

// AddSpeaker adds a speaker
func (a *DialogueAgent) AddSpeaker(speaker Speaker) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.speakers[speaker.ID] = speaker
	a.LogInfo(fmt.Sprintf("Speaker added: %s", speaker.ID))
}

// RemoveSpeaker removes a speaker
func (a *DialogueAgent) RemoveSpeaker(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.speakers, id)
	a.LogInfo(fmt.Sprintf("Speaker removed: %s", id))
}

// GetSpeaker returns a speaker by ID
func (a *DialogueAgent) GetSpeaker(id string) (Speaker, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	speaker, ok := a.speakers[id]
	return speaker, ok
}

// GetAllSpeakers returns all speakers
func (a *DialogueAgent) GetAllSpeakers() map[string]Speaker {
	a.mu.RLock()
	defer a.mu.RUnlock()

	speakers := make(map[string]Speaker)
	for id, speaker := range a.speakers {
		speakers[id] = speaker
	}
	return speakers
}

// SetDefaultSpeaker sets the default speaker
func (a *DialogueAgent) SetDefaultSpeaker(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, ok := a.speakers[id]; ok {
		a.defaultSpeaker = id
		a.LogInfo(fmt.Sprintf("Default speaker set to: %s", id))
	}
}

// =============================================================================
// Template Management
// =============================================================================

func (a *DialogueAgent) initializeTemplates() {
	// Greetings
	a.templates["greeting_welcome"] = DialogueTemplate{
		ID:       "greeting_welcome",
		Name:     "Welcome",
		Category: "greeting",
		Variants: []string{
			"Welcome back. Ready to play?",
			"Ah, there you are. Let's begin.",
			"I've been waiting for you. Shall we start?",
			"Good to see you again. Are you prepared?",
		},
		Triggers:    []string{"start", "begin", "hello", "hi"},
		SpeakerID:   "mistress",
		Emotion:     EmotionSensual,
		Intent:      IntentInformation,
		Probability: 1.0,
		Enabled:     true,
	}

	// Teases
	a.templates["tease_naughty"] = DialogueTemplate{
		ID:       "tease_naughty",
		Name:     "Naughty",
		Category: "tease",
		Variants: []string{
			"You've been very naughty. You know what that means.",
			"I see what you're doing. That won't get you anywhere.",
			"Trying to cheat? I don't think so.",
			"You think you can get away with that? Think again.",
		},
		Triggers:    []string{"cheat", "violation", "naughty"},
		SpeakerID:   "mistress",
		Emotion:     EmotionTeasing,
		Intent:      IntentTease,
		Probability: 1.0,
		Enabled:     true,
	}

	// Rewards
	a.templates["reward_good_job"] = DialogueTemplate{
		ID:       "reward_good_job",
		Name:     "Good Job",
		Category: "reward",
		Variants: []string{
			"Good job! You're learning.",
			"Excellent! That's the way to behave.",
			"Well done! I'm proud of you.",
			"Perfect! You're a quick learner.",
		},
		Triggers:    []string{"reward", "good", "success", "complete"},
		SpeakerID:   "mistress",
		Emotion:     EmotionProud,
		Intent:      IntentReward,
		Probability: 1.0,
		Enabled:     true,
	}

	// Punishments
	a.templates["punishment_bad_behavior"] = DialogueTemplate{
		ID:       "punishment_bad_behavior",
		Name:     "Bad Behavior",
		Category: "punishment",
		Variants: []string{
			"That was unacceptable. You'll pay for that.",
			"I warned you. Now you'll feel the consequences.",
			"You've disappointed me. There will be consequences.",
			"You knew better. This is what you get.",
		},
		Triggers:    []string{"punish", "violation", "bad", "fail"},
		SpeakerID:   "mistress",
		Emotion:     EmotionAngry,
		Intent:      IntentPunishment,
		Probability: 1.0,
		Enabled:     true,
	}

	a.LogInfo(fmt.Sprintf("Initialized %d templates", len(a.templates)))
}

// AddTemplate adds a dialogue template
func (a *DialogueAgent) AddTemplate(template DialogueTemplate) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.templates[template.ID] = template
	a.LogInfo(fmt.Sprintf("Template added: %s", template.ID))
}

// RemoveTemplate removes a dialogue template
func (a *DialogueAgent) RemoveTemplate(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.templates, id)
	a.LogInfo(fmt.Sprintf("Template removed: %s", id))
}

// GetTemplate returns a template by ID
func (a *DialogueAgent) GetTemplate(id string) (DialogueTemplate, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	template, ok := a.templates[id]
	return template, ok
}

// =============================================================================
// Dialogue
// =============================================================================

// Speak speaks text with optional parameters
func (a *DialogueAgent) Speak(text string, speakerID string, emotion Emotion, intent Intent) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.speakTextLocked(text, speakerID, emotion, intent)
}

// speakTextLocked is Speak with the lock already held, so that callers which
// have taken a.mu for their own work - SpeakTemplate reads a.templates under
// it - can reach the same path. sync.RWMutex is not reentrant, and
// SpeakTemplate calling the public Speak deadlocked every templated line.
func (a *DialogueAgent) speakTextLocked(text string, speakerID string, emotion Emotion, intent Intent) string {
	if !a.dialogueActive {
		a.LogWarning("Dialogue not active")
		return ""
	}

	// Select speaker
	actualSpeaker := a.selectSpeaker(speakerID)

	// Create utterance
	utterance := Utterance{
		ID:          a.generateUtteranceID(),
		Text:        text,
		SpeakerID:   actualSpeaker,
		Pitch:       a.config.DefaultPitch,
		Rate:        a.config.DefaultRate,
		Volume:      a.config.DefaultVolume,
		Emotion:     emotion,
		Intent:      intent,
		TimestampMs: time.Now().UnixMilli(),
	}

	// Apply emotion effects
	a.applyEmotion(&utterance, emotion)

	// Apply intent effects
	a.applyIntent(&utterance, intent)

	// Speak the utterance
	return a.speak(utterance)
}

// speak processes an utterance
func (a *DialogueAgent) speak(utterance Utterance) string {
	// Update statistics
	a.stats.TotalUtterances++
	a.stats.TotalCharacters += len(utterance.Text)
	a.stats.SpeakerCounts[utterance.SpeakerID]++
	a.stats.EmotionCounts[string(utterance.Emotion)]++
	a.stats.IntentCounts[string(utterance.Intent)]++

	if a.stats.FirstUtteranceTimeMs == 0 {
		a.stats.FirstUtteranceTimeMs = utterance.TimestampMs
	}
	a.stats.LastUtteranceTimeMs = utterance.TimestampMs

	// Add to queue or speak immediately.
	if a.config.QueueUtterances {
		if len(a.utteranceQueue) >= a.config.MaxQueueSize {
			// A full queue used to fall through to speakNow, which spoke the
			// NEWEST utterance ahead of every one already waiting - the
			// opposite of what a queue is for, and it happened exactly when
			// the agent was busiest. Drop it instead, count it, and return
			// no id so the caller knows it was not spoken.
			a.stats.UtterancesDropped++
			a.LogWarning(fmt.Sprintf("Utterance dropped, queue full at %d: %s",
				a.config.MaxQueueSize, utterance.ID))
			return ""
		}
		utterance.IsQueued = true
		a.utteranceQueue = append(a.utteranceQueue, utterance)
		a.LogInfo(fmt.Sprintf("Utterance queued: %s", utterance.ID))
		a.emitUtteranceQueued(utterance)
		return utterance.ID
	}

	// Queueing off: speak immediately.
	return a.speakNow(utterance)
}

// speakNow speaks an utterance immediately
func (a *DialogueAgent) speakNow(utterance Utterance) string {
	// Get speaker info
	speaker, ok := a.speakers[utterance.SpeakerID]
	if !ok {
		a.LogWarning(fmt.Sprintf("Speaker not found: %s", utterance.SpeakerID))
		return ""
	}

	// Apply speaker settings
	utterance.Pitch *= speaker.Pitch
	utterance.Rate *= speaker.Rate
	utterance.Volume *= speaker.Volume

	// Clamp values
	utterance.Pitch = clamp(utterance.Pitch, 0.5, 2.0)
	utterance.Rate = clamp(utterance.Rate, 0.5, 2.0)
	utterance.Volume = clamp(utterance.Volume, 0.1, 1.5)

	// Update state
	a.state = SpeakingStateSpeaking
	a.currentUtterance = &utterance

	// Emit started event
	a.emitUtteranceStarted(utterance)

	// Send to TTS if available
	if a.speakFunc != nil && a.config.EnableTTS {
		go func() {
			startTime := time.Now()
			success := a.speakFunc(
				utterance.Text,
				speaker.VoiceType,
				utterance.Pitch,
				utterance.Rate,
				utterance.Volume,
			)

			// Calculate duration
			duration := time.Since(startTime).Milliseconds()

			if success {
				a.onUtteranceCompleted(utterance, duration)
			} else {
				a.onSpeechError(utterance, "TTS failed")
			}
		}()
	} else {
		// Simulate completion
		go func() {
			time.Sleep(time.Duration(len(utterance.Text)*100) * time.Millisecond)
			a.onUtteranceCompleted(utterance, int64(len(utterance.Text))*100)
		}()
	}

	return utterance.ID
}

// SpeakTemplate speaks using a template
func (a *DialogueAgent) SpeakTemplate(templateID string, speakerID string) string {
	a.mu.Lock()
	defer a.mu.Unlock()

	template, ok := a.templates[templateID]
	if !ok || len(template.Variants) == 0 {
		a.LogWarning(fmt.Sprintf("Template not found: %s", templateID))
		return ""
	}

	// Select speaker
	actualSpeaker := a.selectSpeaker(speakerID)
	if template.SpeakerID != "" {
		actualSpeaker = template.SpeakerID
	}

	// Get random variant
	text := template.Variants[rand.Intn(len(template.Variants))]

	// Speak with template's emotion and intent. Locked variant: a.mu is
	// already held here.
	return a.speakTextLocked(text, actualSpeaker, template.Emotion, template.Intent)
}

// Respond responds to user input
func (a *DialogueAgent) Respond(userInput string) string {
	// Generate response
	response := a.generateResponse(userInput)

	// Speak response
	a.Speak(response, a.defaultSpeaker, EmotionNeutral, IntentFeedback)

	a.emitResponseGenerated(response)

	return response
}

// generateResponse generates a response to user input
func (a *DialogueAgent) generateResponse(userInput string) string {
	input := toLowerTrim(userInput)

	// Check for templates first
	for _, template := range a.templates {
		if template.Enabled && a.config.UseTemplates {
			for _, trigger := range template.Triggers {
				if contains(input, trigger) {
					// Use template with probability
					if rand.Float64() <= template.Probability {
						return template.Variants[rand.Intn(len(template.Variants))]
					}
				}
			}
		}
	}

	// Fallback to rule-based responses
	if contains(input, "hello") || contains(input, "hi") || contains(input, "hey") {
		return a.SpeakTemplate("greeting_welcome", "")
	}

	if contains(input, "thank") || contains(input, "thanks") {
		return "You're welcome. Good behavior is its own reward."
	}

	if contains(input, "how") || contains(input, "what") || contains(input, "why") || endsWithQuestion(input) {
		return "Focus on your training, not questions."
	}

	if contains(input, "sorry") || contains(input, "apolog") {
		return "Sorry doesn't change anything. You'll still face consequences."
	}

	if contains(input, "good") || contains(input, "great") || contains(input, "feel") || contains(input, "love") {
		return "Good. But don't get too excited. Stay in control."
	}

	if contains(input, "hurt") || contains(input, "pain") || contains(input, "stop") {
		return "Pain is part of the process. You can handle it."
	}

	return fmt.Sprintf("I see you said: '%s'. Remember, your only purpose is to please.", userInput)
}

// CancelCurrent cancels the current utterance
func (a *DialogueAgent) CancelCurrent() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cancelCurrentLocked()
}

// cancelCurrentLocked is CancelCurrent with the lock already held. CancelAll
// holds a.mu while it empties the queue and called the public method, which
// deadlocked every attempt to cancel everything - including the one a user
// makes when they want the machine to stop talking.
func (a *DialogueAgent) cancelCurrentLocked() {
	if a.state == SpeakingStateSpeaking || a.state == SpeakingStatePaused {
		if a.stopSpeakFunc != nil {
			a.stopSpeakFunc()
		}

		if a.currentUtterance != nil {
			a.currentUtterance.IsCancelled = true
			a.currentUtterance.IsSpeaking = false
			a.state = SpeakingStateIdle
			a.stats.UtterancesCancelled++

			a.emitUtteranceCancelled(*a.currentUtterance)
		}
	}
}

// CancelAll cancels all queued and current utterances
func (a *DialogueAgent) CancelAll() {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Cancel current. Locked variant: a.mu is already held here.
	a.cancelCurrentLocked()

	// Cancel queued
	for i := range a.utteranceQueue {
		a.utteranceQueue[i].IsCancelled = true
		a.utteranceQueue[i].IsQueued = false
		a.stats.UtterancesCancelled++
		a.emitUtteranceCancelled(a.utteranceQueue[i])
	}

	a.utteranceQueue = make([]Utterance, 0)

	a.LogInfo("All utterances cancelled")
}

// PauseCurrent pauses the current utterance
func (a *DialogueAgent) PauseCurrent() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state == SpeakingStateSpeaking && a.pauseSpeakFunc != nil {
		a.pauseSpeakFunc()
		a.state = SpeakingStatePaused
		a.LogInfo("Utterance paused")
	}
}

// ResumeCurrent resumes the paused utterance
func (a *DialogueAgent) ResumeCurrent() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.state == SpeakingStatePaused && a.resumeSpeakFunc != nil {
		a.resumeSpeakFunc()
		a.state = SpeakingStateSpeaking
		a.LogInfo("Utterance resumed")
	}
}

// =============================================================================
// Context Management
// =============================================================================

// SetContext sets the dialogue context
func (a *DialogueAgent) SetContext(context DialogueContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.context = context

	// Add active speakers
	for _, speakerID := range context.ActiveSpeakers {
		if _, ok := a.speakers[speakerID]; !ok {
			// Create speaker if doesn't exist
			a.speakers[speakerID] = Speaker{
				ID:       speakerID,
				Name:     speakerID,
				Role:     "participant",
				Enabled:  true,
				Pitch:    1.0,
				Rate:     1.0,
				Volume:   1.0,
				Language: "en",
			}
		}
	}

	a.LogInfo("Dialogue context updated")
}

// GetContext returns the current context
func (a *DialogueAgent) GetContext() DialogueContext {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.context
}

// =============================================================================
// Queue Processing
// =============================================================================

func (a *DialogueAgent) processQueue() {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			a.checkQueue()
		}
	}
}

func (a *DialogueAgent) checkQueue() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checkQueueLocked()
}

// checkQueueLocked is checkQueue with the lock already held.
//
// It exists because onUtteranceCompleted and onSpeechError hold a.mu and then
// called checkQueue, which locked a.mu again. sync.RWMutex is not reentrant,
// so the first utterance that finished speaking deadlocked the goroutine
// reporting it — while that goroutine held the write lock, which froze the
// whole agent. Every later Speak, GetStats, Cancel or Stop blocked forever
// and the machine went quiet for good.
func (a *DialogueAgent) checkQueueLocked() {
	// Check if we're already speaking
	if a.state == SpeakingStateSpeaking || a.state == SpeakingStatePaused {
		return
	}

	// Check if queue is empty
	if len(a.utteranceQueue) == 0 {
		if a.state != SpeakingStateIdle {
			a.state = SpeakingStateIdle
		}
		return
	}

	// Get next utterance
	utterance := a.utteranceQueue[0]
	a.utteranceQueue = a.utteranceQueue[1:]

	// Speak it
	a.speakNow(utterance)
}

func (a *DialogueAgent) onUtteranceCompleted(utterance Utterance, durationMs int64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// WORK QUEUED BEFORE STOP MUST NOT LAND AFTER IT. Two callers reach
	// here from a goroutine that sleeps for the utterance's duration first,
	// and Stop cancels neither. Without this guard, Stop cleared the queue
	// and then those timers fired, counting completions, appending to the
	// history and emitting "completed" events for speech that was cancelled.
	if !a.dialogueActive {
		return
	}

	a.stats.UtterancesCompleted++
	a.stats.AverageDurationMs = (a.stats.AverageDurationMs*float64(a.stats.UtterancesCompleted-1) + float64(durationMs)) / float64(a.stats.UtterancesCompleted)

	if a.currentUtterance != nil && a.currentUtterance.ID == utterance.ID {
		a.currentUtterance.IsCompleted = true
		a.currentUtterance.IsSpeaking = false
		a.state = SpeakingStateIdle
	}

	// Update context
	a.updateHistory(utterance.Text, utterance.SpeakerID)

	// Emit completed event
	a.emitUtteranceCompleted(utterance)

	// Process next in queue. Locked variant: a.mu is already held here.
	a.checkQueueLocked()
}

func (a *DialogueAgent) onSpeechError(utterance Utterance, errorMsg string) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.stats.SpeechErrors++
	a.state = SpeakingStateError

	// Mark as completed with error
	if a.currentUtterance != nil && a.currentUtterance.ID == utterance.ID {
		a.currentUtterance.IsCompleted = true
		a.currentUtterance.IsSpeaking = false
		a.currentUtterance.IsCancelled = true
	}

	// Emit error event
	a.emitSpeechError(utterance, errorMsg)

	// Process next in queue. Locked variant: a.mu is already held here.
	a.checkQueueLocked()
}

// =============================================================================
// State Accessors
// =============================================================================

// GetSpeakingState returns the current speaking state
func (a *DialogueAgent) GetSpeakingState() SpeakingState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.state
}

// IsSpeaking returns true if currently speaking
func (a *DialogueAgent) IsSpeaking() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.state == SpeakingStateSpeaking || a.state == SpeakingStatePaused
}

// IsQueueEmpty returns true if queue is empty
func (a *DialogueAgent) IsQueueEmpty() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return len(a.utteranceQueue) == 0
}

// GetCurrentUtterance returns the current utterance
func (a *DialogueAgent) GetCurrentUtterance() *Utterance {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.currentUtterance
}

// GetQueuedUtterances returns the queued utterances
func (a *DialogueAgent) GetQueuedUtterances() []Utterance {
	a.mu.RLock()
	defer a.mu.RUnlock()

	utterances := make([]Utterance, len(a.utteranceQueue))
	copy(utterances, a.utteranceQueue)
	return utterances
}

// =============================================================================
// Statistics
// =============================================================================

// GetStats returns dialogue statistics
func (a *DialogueAgent) GetStats() DialogueStats {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.stats
}

// ResetStats resets the statistics
func (a *DialogueAgent) ResetStats() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.stats = DialogueStats{
		SpeakerCounts: make(map[string]int),
		EmotionCounts: make(map[string]int),
		IntentCounts:  make(map[string]int),
	}

	a.LogInfo("Dialogue statistics reset")
}

// =============================================================================
// Internal Methods
// =============================================================================

func (a *DialogueAgent) selectSpeaker(speakerID string) string {
	if speakerID != "" {
		if _, ok := a.speakers[speakerID]; ok {
			return speakerID
		}
	}

	if _, ok := a.speakers[a.defaultSpeaker]; ok {
		return a.defaultSpeaker
	}

	// Return first available speaker
	for id := range a.speakers {
		return id
	}

	return "system"
}

func (a *DialogueAgent) applyEmotion(utterance *Utterance, emotion Emotion) {
	switch emotion {
	case EmotionHappy:
		utterance.Pitch *= 1.1
		utterance.Rate *= 1.05
	case EmotionAngry:
		utterance.Pitch *= 0.8
		utterance.Rate *= 1.2
		utterance.Volume *= 1.1
	case EmotionSad:
		utterance.Pitch *= 0.9
		utterance.Rate *= 0.85
		utterance.Volume *= 0.9
	case EmotionTeasing:
		utterance.Pitch *= 1.05
		utterance.Rate *= 0.95
	case EmotionSensual:
		utterance.Pitch *= 0.85
		utterance.Rate *= 0.8
		utterance.Volume *= 0.95
	case EmotionCommanding:
		utterance.Pitch *= 0.9
		utterance.Rate *= 0.95
		utterance.Volume *= 1.1
	case EmotionNurturing:
		utterance.Pitch *= 1.05
		utterance.Rate *= 0.9
	case EmotionWhisper:
		utterance.Pitch *= 0.9
		utterance.Rate *= 0.7
		utterance.Volume *= 0.5
	case EmotionExcited:
		utterance.Pitch *= 1.2
		utterance.Rate *= 1.1
		utterance.Volume *= 1.1
	case EmotionDisappointed:
		utterance.Pitch *= 0.8
		utterance.Rate *= 0.85
		utterance.Volume *= 0.8
	case EmotionProud:
		utterance.Pitch *= 1.05
		utterance.Rate *= 1.0
		utterance.Volume *= 1.1
	case EmotionAnnoyed:
		utterance.Pitch *= 0.95
		utterance.Rate *= 1.05
	case EmotionPlayful:
		utterance.Pitch *= 1.1
		utterance.Rate *= 1.05
	case EmotionStern:
		utterance.Pitch *= 0.85
		utterance.Rate *= 0.95
		utterance.Volume *= 1.1
	}
}

func (a *DialogueAgent) applyIntent(utterance *Utterance, intent Intent) {
	// Intent-specific adjustments
	switch intent {
	case IntentCommand:
		utterance.Volume *= 1.1
		utterance.Rate *= 0.95
	case IntentReward:
		utterance.Pitch *= 1.05
		utterance.Rate *= 1.0
	case IntentPunishment:
		utterance.Pitch *= 0.85
		utterance.Rate *= 1.05
		utterance.Volume *= 1.1
	case IntentWarning:
		utterance.Volume *= 1.1
		utterance.Rate *= 0.9
	case IntentEncouragement:
		utterance.Pitch *= 1.05
		utterance.Rate *= 0.95
	case IntentTease:
		utterance.Pitch *= 1.05
		utterance.Rate *= 0.95
	case IntentQuestion:
		utterance.Pitch *= 1.1
	}
}

func (a *DialogueAgent) generateUtteranceID() string {
	a.utteranceCounter++
	return fmt.Sprintf("utterance_%s_%d", a.GetID(), a.utteranceCounter)
}

func (a *DialogueAgent) updateHistory(text, speakerID string) {
	entry := fmt.Sprintf("[%s] %s: %s", time.Now().Format("15:04:05"), speakerID, text)
	a.context.ConversationHistory = append(a.context.ConversationHistory, entry)

	if len(a.context.ConversationHistory) > a.config.HistorySize {
		a.context.ConversationHistory = a.context.ConversationHistory[1:]
	}

	a.context.LastSpeaker = speakerID
}

// =============================================================================
// Event Emission
// =============================================================================

func (a *DialogueAgent) emitUtteranceQueued(utterance Utterance) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("utterance_queued", a.GetID()).
		WithPayload(utterance)

	a.GetMessageBus().Broadcast(msg)
}

func (a *DialogueAgent) emitUtteranceStarted(utterance Utterance) {
	if a.GetMessageBus() == nil {
		return
	}

	a.state = SpeakingStateSpeaking

	msg := core.NewAgentMessage("utterance_started", a.GetID()).
		WithPayload(utterance)

	a.GetMessageBus().Broadcast(msg)
}

func (a *DialogueAgent) emitUtteranceCompleted(utterance Utterance) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("utterance_completed", a.GetID()).
		WithPayload(utterance)

	a.GetMessageBus().Broadcast(msg)
}

func (a *DialogueAgent) emitUtteranceCancelled(utterance Utterance) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("utterance_cancelled", a.GetID()).
		WithPayload(utterance)

	a.GetMessageBus().Broadcast(msg)
}

func (a *DialogueAgent) emitSpeechError(utterance Utterance, errorMsg string) {
	if a.GetMessageBus() == nil {
		return
	}

	payload := map[string]interface{}{
		"utterance": utterance,
		"error":     errorMsg,
	}

	msg := core.NewAgentMessage("speech_error", a.GetID()).
		WithPayload(payload)

	a.GetMessageBus().Broadcast(msg)
}

func (a *DialogueAgent) emitResponseGenerated(response string) {
	if a.GetMessageBus() == nil {
		return
	}

	msg := core.NewAgentMessage("response_generated", a.GetID()).
		WithPayload(map[string]interface{}{"response": response})

	a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Message Handlers
// =============================================================================

func (a *DialogueAgent) setupMessageHandlers() {
	// Handle dialogue speak requests
	a.OnMessage(core.MessageDialogueSpeak, func(msg *core.AgentMessage) {
		var data struct {
			Text    string `json:"text"`
			Speaker string `json:"speakerId"`
			Emotion string `json:"emotion"`
			Intent  string `json:"intent"`
		}

		if err := msg.GetPayload(&data); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse dialogue speak: %v", err))
			return
		}

		emotion := EmotionNeutral
		intent := IntentInformation

		if e, ok := emotionFromString(data.Emotion); ok {
			emotion = e
		}
		if i, ok := intentFromString(data.Intent); ok {
			intent = i
		}

		a.Speak(data.Text, data.Speaker, emotion, intent)
	})

	// Handle user speech (from STT)
	a.OnMessage("user_speech", func(msg *core.AgentMessage) {
		var data struct {
			Text       string  `json:"text"`
			Confidence float64 `json:"confidence"`
		}

		if err := msg.GetPayload(&data); err != nil {
			a.LogError(fmt.Sprintf("Failed to parse user speech: %v", err))
			return
		}

		a.onUserSpeech(data.Text, data.Confidence)
	})

	// Handle game events
	a.OnMessage(core.MessageGameStarted, func(msg *core.AgentMessage) {
		var data struct {
			GameID    string `json:"gameId"`
			SessionID string `json:"sessionId"`
		}

		if err := msg.GetPayload(&data); err == nil {
			a.context.GameID = data.GameID
			a.context.SessionID = data.SessionID
			a.Speak("Let the games begin...", a.defaultSpeaker, EmotionSensual, IntentCommand)
		}
	})

	a.OnMessage(core.MessageGameEnded, func(msg *core.AgentMessage) {
		var data struct {
			Result string `json:"result"`
		}

		if err := msg.GetPayload(&data); err == nil {
			if data.Result == "victory" {
				a.Speak("Congratulations! You have succeeded.", a.defaultSpeaker, EmotionProud, IntentReward)
			} else {
				a.Speak("Game over. You have failed.", a.defaultSpeaker, EmotionDisappointed, IntentPunishment)
			}
		}
	})

	a.OnMessage(core.MessageGamePaused, func(msg *core.AgentMessage) {
		a.Speak("Game paused.", a.defaultSpeaker, EmotionNeutral, IntentInformation)
	})

	a.OnMessage(core.MessageGameResumed, func(msg *core.AgentMessage) {
		a.Speak("Game resumed. Continue your efforts.", a.defaultSpeaker, EmotionCommanding, IntentCommand)
	})

	// Handle motion violations
	a.OnMessage(core.MessageMotionViolation, func(msg *core.AgentMessage) {
		var data struct {
			Severity       string `json:"severity"`
			ViolationCount int    `json:"violationCount"`
		}

		if err := msg.GetPayload(&data); err == nil {
			severity := a.severityFromString(data.Severity)
			var message string
			var emotion Emotion
			var intent Intent

			switch severity {
			case SeverityLow:
				message = "I noticed that. Try to stay still."
				emotion = EmotionStern
				intent = IntentWarning
			case SeverityMedium:
				message = "You're moving too much. Control yourself."
				emotion = EmotionAngry
				intent = IntentPunishment
			case SeverityHigh:
				message = "That's unacceptable! Stay perfectly still."
				emotion = EmotionAngry
				intent = IntentPunishment
			case SeverityCritical:
				message = "You've ruined it! Start over."
				emotion = EmotionAngry
				intent = IntentPunishment
			default:
				message = "Motion violation detected."
				emotion = EmotionStern
				intent = IntentWarning
			}

			a.Speak(message, a.defaultSpeaker, emotion, intent)
		}
	})

	// Handle edge detections
	a.OnMessage(core.MessageEdgeDetected, func(msg *core.AgentMessage) {
		var data struct {
			EdgeNumber int     `json:"edgeNumber"`
			Intensity  float64 `json:"intensity"`
		}

		if err := msg.GetPayload(&data); err == nil {
			var message string
			var emotion Emotion
			var intent Intent

			if data.EdgeNumber <= 3 {
				message = fmt.Sprintf("Edge %d detected. You're doing well.", data.EdgeNumber)
				emotion = EmotionProud
				intent = IntentEncouragement
			} else if data.EdgeNumber <= 6 {
				message = fmt.Sprintf("Another edge! That's %d. Keep going.", data.EdgeNumber)
				emotion = EmotionExcited
				intent = IntentEncouragement
			} else if data.EdgeNumber <= 10 {
				message = fmt.Sprintf("Impressive! Edge number %d.", data.EdgeNumber)
				emotion = EmotionProud
				intent = IntentFeedback
			} else {
				message = fmt.Sprintf("Unbelievable! %d edges and counting.", data.EdgeNumber)
				emotion = EmotionExcited
				intent = IntentFeedback
			}

			a.Speak(message, a.defaultSpeaker, emotion, intent)
		}
	})

	// Handle orgasms
	a.OnMessage(core.MessageOrgasmDetected, func(msg *core.AgentMessage) {
		var data struct {
			VolumeMl   float64 `json:"volumeMl"`
			Confidence float64 `json:"confidence"`
		}

		if err := msg.GetPayload(&data); err == nil {
			message := "I detected that. You know the rules - no orgasms allowed."
			emotion := EmotionAngry
			intent := IntentPunishment

			if data.VolumeMl > 5.0 {
				message = "That was a big one. You'll pay for that."
			}

			a.Speak(message, a.defaultSpeaker, emotion, intent)
		}
	})

	// Handle consequences
	a.OnMessage("consequence_executed", func(msg *core.AgentMessage) {
		var data struct {
			Action    string  `json:"action"`
			Intensity float64 `json:"intensity"`
			IsReward  bool    `json:"isReward"`
			Reason    string  `json:"reason"`
		}

		if err := msg.GetPayload(&data); err == nil {
			var message string
			var emotion Emotion

			if data.IsReward {
				message = a.getRewardMessage(data.Action)
				emotion = EmotionHappy
			} else {
				message = a.getPunishmentMessage(data.Action)
				emotion = EmotionStern
			}

			a.Speak(message, a.defaultSpeaker, emotion, IntentFeedback)
		}
	})

	// Handle ping
	a.OnMessage(core.MessagePing, func(msg *core.AgentMessage) {
		pong := core.NewAgentMessage(core.MessagePong, a.GetID())
		a.SendMessage(pong)
	})
}

func (a *DialogueAgent) onUserSpeech(text string, confidence float64) {
	a.LogInfo(fmt.Sprintf("User speech: '%s' (confidence: %.2f)", text, confidence))

	// Respond to user
	if a.config.RespondToUser {
		go func() {
			time.Sleep(100 * time.Millisecond) // Small delay
			a.Respond(text)
		}()
	}

	// Emit user speech event
	payload := map[string]interface{}{
		"text":       text,
		"confidence": confidence,
		"speaker":    "user",
	}

	msg := core.NewAgentMessage(core.MessageUserSpeech, a.GetID()).
		WithPayload(payload)

	a.GetMessageBus().Broadcast(msg)
}

// =============================================================================
// Helper Functions
// =============================================================================

func (a *DialogueAgent) getRewardMessage(action string) string {
	switch action {
	case "bonus_xp":
		return "Good behavior is rewarded."
	case "intensity_decrease":
		return "Relax a bit. You've earned it."
	case "pleasure_burst":
		return "Here's a little reward for you."
	case "unlock_pattern", "unlock_game":
		return "You've earned a new reward."
	default:
		return "Good job."
	}
}

func (a *DialogueAgent) getPunishmentMessage(action string) string {
	switch action {
	case "tens_shock":
		return "That was naughty. You'll feel that."
	case "intensity_increase":
		return "I'm increasing the intensity. Try to control yourself."
	case "denial_extension":
		return "You've earned more time in denial."
	case "pattern_switch":
		return "Let's try something different."
	case "audio_warning":
		return "Warning! Be more careful."
	case "haptic_pulse":
		return "Feel that? That's a reminder."
	default:
		return "That was not acceptable."
	}
}

func (a *DialogueAgent) severityFromString(severity string) SeverityLevel {
	switch toLowerTrim(severity) {
	case "critical":
		return SeverityCritical
	case "high":
		return SeverityHigh
	case "medium":
		return SeverityMedium
	default:
		return SeverityLow
	}
}

// =============================================================================
// Agent Interface Implementation
// =============================================================================

// GetCapabilities returns the agent capabilities
func (a *DialogueAgent) GetCapabilities() core.AgentCapabilities {
	return core.AgentCapabilities{
		SupportedMessageTypes: []core.MessageType{
			core.MessageDialogueSpeak,
			core.MessageUserSpeech,
			core.MessageGameStarted,
			core.MessageGameEnded,
			core.MessageGamePaused,
			core.MessageGameResumed,
			core.MessageMotionViolation,
			core.MessageEdgeDetected,
			core.MessageOrgasmDetected,
			core.MessagePing,
			"utterance_queued",
			"utterance_started",
			"utterance_completed",
			"utterance_cancelled",
			"speech_error",
			"response_generated",
			"consequence_executed",
		},
		ProvidedServices: []string{
			"text_to_speech",
			"speech_to_text",
			"dialogue_management",
			"voice_feedback",
			"conversation_history",
		},
		RequiredServices: []string{},
		Dependencies:     []string{},
		IsSingleton:      true,
	}
}

// =============================================================================
// Utility Functions
// =============================================================================

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func toLowerTrim(s string) string {
	return toLower(trim(s))
}

// These four were stubs - trim and toLower returned the empty string,
// contains and endsWithQuestion returned true unconditionally, each marked
// "Simplified for example". The effects were not cosmetic:
//
//   - toLowerTrim fed emotionFromString, intentFromString and
//     severityFromString, so every string-driven lookup in this package fell
//     through to its default and no emotion, intent or severity could ever be
//     parsed from a message.
//   - contains always saying yes meant generateResponse matched its FIRST
//     branch for every input, making every later branch unreachable -
//     including the last one, which answers "hurt", "pain" and "stop".
//     Someone typing any of those got the greeting line.

func trim(s string) string {
	return strings.TrimSpace(s)
}

func toLower(s string) string {
	return strings.ToLower(s)
}

func contains(s, substr string) bool {
	return strings.Contains(s, substr)
}

func endsWithQuestion(s string) bool {
	return strings.HasSuffix(strings.TrimSpace(s), "?")
}

func emotionFromString(s string) (Emotion, bool) {
	switch toLowerTrim(s) {
	case "neutral":
		return EmotionNeutral, true
	case "happy":
		return EmotionHappy, true
	case "angry":
		return EmotionAngry, true
	case "sad":
		return EmotionSad, true
	case "teasing":
		return EmotionTeasing, true
	case "sensual":
		return EmotionSensual, true
	case "commanding":
		return EmotionCommanding, true
	case "nurturing":
		return EmotionNurturing, true
	case "whisper":
		return EmotionWhisper, true
	case "excited":
		return EmotionExcited, true
	case "disappointed":
		return EmotionDisappointed, true
	case "proud":
		return EmotionProud, true
	case "annoyed":
		return EmotionAnnoyed, true
	case "playful":
		return EmotionPlayful, true
	case "stern":
		return EmotionStern, true
	}
	return EmotionNeutral, false
}

func intentFromString(s string) (Intent, bool) {
	switch toLowerTrim(s) {
	case "information":
		return IntentInformation, true
	case "command":
		return IntentCommand, true
	case "feedback":
		return IntentFeedback, true
	case "question":
		return IntentQuestion, true
	case "tease":
		return IntentTease, true
	case "reward":
		return IntentReward, true
	case "punishment":
		return IntentPunishment, true
	case "warning":
		return IntentWarning, true
	case "encouragement":
		return IntentEncouragement, true
	case "instruction":
		return IntentInstruction, true
	case "narration":
		return IntentNarration, true
	case "ambience":
		return IntentAmbience, true
	}
	return IntentInformation, false
}

func init() {
	rand.Seed(time.Now().UnixNano())
}

// Prevent unused import warnings
var _ = log.Println
var _ = json.Marshal
