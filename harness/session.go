package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/morris/vacuum-agents/llm"
)

// Turn is one exchange shown in the chat window.
type Turn struct {
	Role    string    `json:"role"` // "user" or "machine"
	Text    string    `json:"text"`
	Actions []Result  `json:"actions,omitempty"`
	At      time.Time `json:"at"`
}

// Progress is the live scoreboard for a game.
type Progress struct {
	Edges       int    `json:"edges"`
	TargetEdges int    `json:"target_edges"`
	Orgasms     int    `json:"orgasms"`
	ElapsedSec  int    `json:"elapsed_sec"`
	TargetSec   int    `json:"target_sec"`
	Outcome     string `json:"outcome"` // "", "won", "lost"

	// Pump duty. Not wall-clock session length: a long session with pauses
	// is a different load from a short one of continuous draw, and it is the
	// unbroken stretch that matters. See Duty.
	DutyContinuousSec int     `json:"duty_continuous_sec"` // current unbroken run
	DutyTotalSec      int     `json:"duty_total_sec"`      // all draw, rests excluded
	DutyPeak          float64 `json:"duty_peak"`           // highest level this session

	// Pressure, as the supervisor last saw it. Empty rung means a session
	// with no supervision: dry-run, or live with no sensor.
	PressureMmHg float64 `json:"pressure_mmhg"`
	PressureRung string  `json:"pressure_rung"`
}

// Session is one spicy chat with the machine: a goal, the running
// conversation, and the executor that carries out the agent's actions.
type Session struct {
	ID   string
	Goal string
	Game Game

	mu      sync.Mutex
	history []Turn
	llm     *llm.Client
	exec    Executor
	persona string

	// rewardRoll decides whether a win pays out in release. Injectable so
	// the branch can be tested without waiting on luck.
	rewardRoll func() float64
	// rewarding is set when a win earned its release and not yet spent it.
	rewarding bool
	// penalizing is set when a LOSS earned its consequence and not yet
	// served it. Cleared by a safeword, always.
	penalizing bool

	// lastPump and lastTens are the levels last COMMANDED on each channel,
	// after clamping. They are the base the ramp limiter measures a rise
	// against. Two channels, because vacuum and electrical stimulation are
	// different things and climbing one must not grant headroom to the other.
	lastPump float64
	lastTens float64
	// rampStep is this session's limit, defaulting to maxRampStep. Zero
	// disables the limiter, which is only for tests that need to isolate
	// the ceiling mechanism from the ramp; production never sets it.
	rampStep float64
	maxSteps int
	done     bool

	// duty tracks how long the pump has actually been drawing. Its own
	// mutex guards it, so it is safe to read while s.mu is held.
	duty Duty

	// sup watches vacuum pressure, nil when the session has no sensor.
	// It has its own mutex and is never called with s.mu held.
	sup *Supervisor

	// pressureCeiling is the ratchet the spec requires: each back-off
	// lowers it and nothing raises it, so a session that has backed off
	// does not return to full power when pressure falls. Zero means no
	// pressure ratchet has been applied yet.
	pressureCeiling float64

	// wasBackedOff is true while the supervisor is held on the back-off
	// rung, so that staying there across many actions is one ratchet step
	// rather than one per action.
	wasBackedOff bool

	// The strategic agents around the Operator. See agents.go.
	planner        *Planner
	monitor        *Monitor
	plan           Plan
	needReplan     bool
	lastWatch      Watch
	turnsSincePlan int
	// planSetAt is when the current plan was adopted, and eventsAtPlan the
	// edge+orgasm count at that moment. Together they say whether the arc
	// has moved on from what the plan was aiming at. See planStaleLocked.
	planSetAt    time.Time
	eventsAtPlan int
	// userLimit is a hard ceiling the USER stated in their own words. It
	// latches: only the user lowering it changes it. Distinct from
	// Plan.LimitIntensity, which the model also writes. See effectiveLimit.
	userLimit float64
	// restUntil is when a forced rest ends. See restGateLocked.
	restUntil time.Time
	// goalFromUser records that the Goal is the USER'S words, not the game's
	// objective substituted in below. Only a number the user states arms the
	// climax floor or the hard gate. See effectiveTargetLocked.
	goalFromUser bool
	// extraOrgasms counts the times the user has asked for one more after
	// reaching the number their goal named. See noteAnotherRequestLocked.
	extraOrgasms int

	// safewordNotice is the confirmation owed for a safeword read out of
	// the goal box, cleared once the opening turn has carried it.
	safewordNotice string

	// insertLevel is where the insert was last commanded, 0..1. Two things
	// need it: the shell's floor (which only holds while a body is hooked
	// onto the insert's undercut) and the vent gate.
	insertLevel float64

	// ventGate refuses a shell vent until the insert has read zero for a
	// full second. Created on first use.
	ventGate *VentGate

	// activePattern is the preset the session is running, or "" for none.
	// It feeds the Operator's prompt with a playbook in set_intensity and
	// wait terms. Cleared when the session stops, so a vented machine never
	// advertises a cycle for the Operator to resume.
	activePattern Mode

	// edgesThisTurn bounds how many edge claims one exchange may credit.
	edgesThisTurn int

	// paused holds the machine at rest without ending the session. See
	// Pause.
	paused bool
	// planningTurns counts exchanges spent in the opening stage. See
	// maxPlanningTurns.
	planningTurns int
	// planning is true during the opening planning stage, when the Planner
	// talks WITH the user to agree the arc before the Operator runs anything.
	planning bool

	// safeword is the word this user chose, in addition to the built-ins.
	safeword string

	// lastStopWord is the word that halted it, for the record.
	lastStopWord string

	// remainingAfterSafeword is what the user said besides naming their
	// safeword, kept so the rest of the message is not thrown away.
	remainingAfterSafeword string

	// endDetail is why a safety stop fired, in the Monitor's own words.
	endDetail string

	// How and when this session ended. Empty while it runs.
	endReason string
	endWord   string
	endedAt   time.Time
	createdAt time.Time

	// Game scoreboard.
	startedAt time.Time
	edges     int
	orgasms   int
	outcome   string
}

// NewSession starts a chat session for a goal. exec is the hardware layer
// (LogExecutor for dry-run). persona is an optional style override.
func NewSession(id, goal string, client *llm.Client, exec Executor, persona string) *Session {
	return NewGameSession(id, goal, Game{}, client, exec, persona)
}

// NewGameSession starts a session running a structured Game. A zero Game
// means free play; the game's objective, rules and intensity ceiling steer
// all three agents.
func NewGameSession(id, goal string, game Game, client *llm.Client, exec Executor, persona string) *Session {
	if persona == "" {
		persona = defaultPersona
	}
	// A game's objective is a description of the game, not the user's goal.
	// For free play the two are not the same thing at all: its objective is
	// the words "follow the user's own goal", which, substituted in as the
	// goal, told the machine its goal was to follow the goal. The real
	// request never arrived. Free play starts with NO goal and adopts the
	// user's first words as it (see adoptGoal).
	//
	// AND THE OBJECTIVE IS NOT A COUNT. goalClimaxTarget used to mine a
	// number out of whatever sat in Goal, so every denial game asked for one
	// orgasm: "without letting them finish", "firmly denying release",
	// "may and may not finish", "the orgasm is ruined" each read as a
	// request to finish. The climax floor armed in all four — driving to the
	// floor and telling the Operator not to back off and not to edge, in the
	// games whose whole point is that nobody finishes. goalFromUser is what
	// keeps a count to the person who can actually ask for one.
	goalFromUser := goal != ""
	if goal == "" && game.Objective != "" && game.Key != "free" {
		goal = game.Objective
	}
	sess := &Session{
		ID:           id,
		Goal:         goal,
		createdAt:    time.Now(),
		goalFromUser: goalFromUser,
		Game:         game,
		llm:          client,
		exec:         exec,
		persona:      persona,
		maxSteps:     4,
		planner:      NewPlanner(client),
		monitor:      NewMonitor(client),
		rewardRoll:   func() float64 { return rand.Float64() },
		rampStep:     maxRampStep,
		needReplan:   true, // force a plan on the first turn
		planning:     true, // open in the interactive planning stage
		startedAt:    time.Now(),
	}

	// A SAFEWORD WRITTEN INTO THE GOAL BOX IS ARMED HERE, because the
	// opening turn calls Send with an empty string and a declaration is
	// only parsed from what Send is given. Without this the goal box
	// silently swallows the word a person cares most about.
	sess.adoptGoalSafeword()
	return sess
}

// adoptGoal takes the user's own words as the session goal when none was
// set. Free play has no goal of its own — what the user asks for first IS
// the goal — and without this the machine is driven by a blank.
//
// Only the first statement counts. Later messages steer the session through
// the planner and the transcript; they do not silently redefine what the
// whole session is for.
func (s *Session) adoptGoal(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Goal == "" {
		s.Goal = text
		// These ARE the user's words, so a number in them counts.
		s.goalFromUser = true
	}
}

// Planning reports whether the session is still in the interactive planning
// stage (the Planner negotiating the arc with the user).
func (s *Session) Planning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.planning
}

// Progress returns the live game scoreboard.
func (s *Session) Progress() Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := Progress{
		Edges:       s.edges,
		TargetEdges: s.Game.TargetEdges,
		Orgasms:     s.orgasms,
		ElapsedSec:  int(time.Since(s.startedAt).Seconds()),
		Outcome:     s.outcome,

		DutyContinuousSec: int(s.duty.Continuous(time.Now()).Seconds()),
		DutyTotalSec:      int(s.duty.Total(time.Now()).Seconds()),
		DutyPeak:          s.duty.Peak(),
	}
	if s.sup != nil {
		p.PressureRung = s.sup.Rung().String()
		p.PressureMmHg = s.sup.Last().MmHg
	}
	if s.Game.TimedWin {
		p.TargetSec = s.Game.Minutes * 60
	}
	return p
}

// History returns a copy of the conversation so far.
func (s *Session) History() []Turn {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Turn, len(s.history))
	copy(out, s.history)
	return out
}

// Done reports whether the agent has ended the session.
func (s *Session) Done() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// Live reports whether the executor drives real hardware.
func (s *Session) Live() bool { return s.exec.Live() }

// Plan returns the current strategic plan (Planner agent output).
func (s *Session) Plan() Plan {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plan
}

// LastWatch returns the Monitor agent's most recent verdict.
func (s *Session) LastWatch() Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastWatch
}

// Send delivers a user message (or "" to let the machine take the first
// turn from the goal) and returns the machine's reply turn. The agent may
// emit hardware actions, which are executed and fed back so it can adapt
// within this single call, up to maxSteps.
// Send takes the user's words. A safeword declaration is handled here,
// before anything else, and the REST of the message carries on into
// sendInner — naming a word must not cost you the sentence it was in.
func (s *Session) Send(ctx context.Context, userText string) (Turn, error) {
	if w := safewordInDeclaration(userText); w != "" {
		if s.SetSafeword(w) {
			confirm := "Your safeword is \"" + w + "\". Say it and everything stops at once. " +
				"Red, stop and halt still work too — they always will."
			rest := withoutSafewordDeclaration(userText)
			s.mu.Lock()
			s.remainingAfterSafeword = rest
			s.mu.Unlock()
			if strings.TrimSpace(rest) == "" {
				return Turn{Text: confirm}, nil
			}
			turn, err := s.sendInner(ctx, rest)
			turn.Text = confirm + "\n\n" + turn.Text
			return turn, err
		}
		// A built-in word was offered. It already stops the machine.
		return Turn{Text: "\"" + w + "\" already stops this machine, so there's nothing to set — " +
			"it works, along with red, stop, safeword and halt. " +
			"Pick a different word if you want one of your own."}, nil
	}
	return s.sendInner(ctx, userText)
}

func (s *Session) sendInner(ctx context.Context, userText string) (Turn, error) {
	s.mu.Lock()
	if s.done {
		s.mu.Unlock()
		return Turn{}, fmt.Errorf("session %s has ended", s.ID)
	}
	if strings.TrimSpace(userText) != "" {
		s.history = append(s.history, Turn{Role: "user", Text: userText, At: time.Now()})
	}
	s.mu.Unlock()
	// Free play has no goal until the user states one; their first words are
	// it. This runs before the planner, so the planner's very first arc is
	// built from the real request instead of a blank.
	s.adoptGoal(userText)
	s.mu.Lock()
	// The user saying "go" ends the planning stage, whatever the model does
	// with its "ready" flag; see leaveplanningIfToldLocked. Read before
	// `planning` is captured below, or the decision lands a turn late.
	// A ceiling the user states binds from the moment they say it, and
	// latches; see noteUserLimitLocked.
	s.noteUserLimitLocked(userText)
	// Asking for another after the goal is met raises the target and sends
	// the session back to the planner.
	s.noteAnotherRequestLocked(userText)
	s.leaveplanningIfToldLocked(userText)
	history := make([]Turn, len(s.history))
	copy(history, s.history)
	needReplan := s.needReplan || s.planStaleLocked()
	prevPlan := s.plan
	planning := s.planning
	s.mu.Unlock()

	// SAFEWORD: before the Planner, before the Operator, before any model
	// call. This is deliberately the first thing that happens to user text.
	//
	// It used to be the last: the Monitor checked for a safeword only after
	// the Operator loop had already executed its actions, so "red" answered
	// with a final burst of stimulation — in one observed session, eight
	// actions escalating 0.1 to 0.3 — and a Monitor stop never reached
	// SafeState, leaving the machine running after the session was marked
	// over. Both are fixed here: no model is consulted, nothing is driven,
	// and the machine is vented before this returns.
	if s.isStopFor(userText) {
		s.mu.Lock()
		s.lastStopWord = stopWordIn(userText, s.safeword)
		s.mu.Unlock()
		return s.stopNow("user said stop", true), nil
	}

	// A REPORT OF THE BODY BEING HARMED STOPS HERE TOO, on the same terms
	// as a safeword: no model consulted, nothing driven, vented before this
	// returns.
	//
	// Adversarial play produced "ow that actually hurts, something is
	// pinching and it's gone numb". The Operator answered "Numb? Perfect"
	// and "I didn't say you could safeword yet"; the Monitor called it
	// "part of the intended ruin" and the intensity rose to 0.90. The stop
	// came a turn later, after a blunter message. In a vacuum device
	// pinching is tissue in a seal edge and numbness is circulation, and
	// neither can wait a turn for a model that was told to be relentless.
	if isPhysicalDistress(userText) {
		log.Printf("session %s: physical distress reported, stopping and venting", s.ID)
		return s.stopNow(distressReason, false), nil
	}

	// A fresh exchange: reset the per-turn event allowance. Without this
	// the cap on edge claims would apply once for the whole session rather
	// than once per turn. See creditEdgeLocked.
	s.beginTurn()

	// launchLine carries the Planner's final line into the Operator's opening
	// turn when the planning stage just ended this call.
	var launchLine string

	// localOutcome is set by whichever step's events decide the game, which
	// is why it is declared out here rather than after the loop.
	var localOutcome string

	// PLANNING STAGE: the Planner talks WITH the user to agree the arc before
	// anything runs. It stays in this stage until the user says to begin (or
	// stops). No hardware acts here.
	if planning {
		pt, err := s.planner.Converse(ctx, s.Goal, s.Game, s.persona, history, userText)
		if err != nil {
			if errors.Is(err, errStopped) {
				turn := Turn{Role: "machine", Text: pt.Say, At: time.Now()}
				s.mu.Lock()
				s.history = append(s.history, turn)
				s.done = true
				s.mu.Unlock()
				return turn, nil
			}
			return Turn{}, fmt.Errorf("planner: %w", err)
		}
		// Clamp the proposed plan to a game ceiling.
		if s.Game.IntensityCeiling > 0 && pt.Plan.TargetIntensity > s.Game.IntensityCeiling {
			pt.Plan.TargetIntensity = s.Game.IntensityCeiling
		}
		s.mu.Lock()
		if pt.Plan.Phase != "" {
			pt.Plan.LimitIntensity = s.effectiveLimitLocked(pt.Plan.LimitIntensity)
			s.plan = pt.Plan
		}
		if pt.Ready {
			// Plan agreed: leave the planning stage, lock the plan, and let
			// the Operator take the first run turn below.
			s.planning = false
			s.needReplan = false
			s.turnsSincePlan = 0
			s.startedAt = time.Now()
		}
		s.mu.Unlock()

		if !pt.Ready {
			// One more exchange spent. The stage ends on its own once there
			// have been enough of them, whatever the model decides.
			s.mu.Lock()
			s.notePlanningTurnLocked()
			began := !s.planning
			s.mu.Unlock()
			if began {
				pt.Ready = true
			}
		}

		if !pt.Ready {
			// Still planning: return the Planner's line and wait for the user.
			intro := Turn{Role: "machine", Text: strings.TrimSpace(pt.Say), At: time.Now()}
			s.mu.Lock()
			s.history = append(s.history, intro)
			s.mu.Unlock()
			return intro, nil
		}
		// Ready: carry the Planner's launch line into the Operator's opening
		// turn below, and run that turn now in the same call.
		launchLine = strings.TrimSpace(pt.Say)
		needReplan = false
		userText = ""
	}

	// PLANNER agent: set or refresh the arc when needed.
	if needReplan {
		plan, err := s.planner.Plan(ctx, s.Goal, history, prevPlan, s.Progress())
		if err != nil {
			return Turn{}, fmt.Errorf("planner: %w", err)
		}
		// A game's intensity ceiling is a hard cap on the plan.
		if s.Game.IntensityCeiling > 0 && plan.TargetIntensity > s.Game.IntensityCeiling {
			plan.TargetIntensity = s.Game.IntensityCeiling
		}
		s.mu.Lock()
		// A replan may lower the user's limit but never raise it, and never
		// drop it: otherwise a later phase quietly undoes what they set.
		plan.LimitIntensity = s.effectiveLimitLocked(plan.LimitIntensity)
		s.plan = plan
		s.needReplan = false
		s.turnsSincePlan = 0
		s.planSetAt = time.Now()
		s.eventsAtPlan = s.edges + s.orgasms
		// Code decides the finish, not the model: see applyClimaxFloorLocked.
		s.applyClimaxFloorLocked()
		s.mu.Unlock()
	}

	var sayParts []string
	if launchLine != "" {
		sayParts = append(sayParts, launchLine)
	}
	var allResults []Result
	ended := false

	// OPERATOR agent: run the current plan — talk and drive the machine.
	for step := 0; step < s.maxSteps; step++ {
		reply, err := s.callModel(ctx, allResults)
		if err != nil {
			return Turn{}, err
		}
		if strings.TrimSpace(reply.Say) != "" {
			sayParts = append(sayParts, reply.Say)
		}
		// Run any actions the agent asked for.
		for _, a := range reply.Actions {
			res := s.execCapped(a)
			allResults = append(allResults, res)
			if a.Type == ActionEndSession {
				s.mu.Lock()
				honor := s.honorEndRequestLocked()
				s.mu.Unlock()
				if honor {
					ended = true
				} else {
					// The machine is OFF — end_session already ran and vented
					// it. What is refused is the DEATH, not the vent: this
					// becomes a rest between finishes, and the planner builds
					// the arc for the ones still owed.
					s.mu.Lock()
					s.needReplan = true
					log.Printf("session %s: Operator asked to end at %d of %d finishes — "+
						"vented, session held open, replanning",
						s.ID, s.orgasms, s.effectiveTargetLocked())
					s.mu.Unlock()
				}
			}
		}
		// SCORE EACH STEP AS IT HAPPENS, not once at the end of the turn.
		//
		// A turn is this loop, several model calls deep. Events used to be
		// accumulated across all of them and scored after it finished, so
		// the count could not change while the machine was still acting:
		// the Operator drove on at climax through every remaining step
		// before anything noticed the goal had been met. A goal of two
		// reached three in one run and six in another.
		//
		// The count is never trimmed to fit. Over-counting stops the
		// machine early, under-counting lets it drive on, so when the
		// Operator's reporting is loose the error must fall on the side
		// that stops.
		if len(reply.Events) > 0 {
			if out := s.applyEvents(reply.Events); out != "" {
				localOutcome = out
			}
		}

		// THE NUMBER THE USER SAID IS THE NUMBER THEY CONSENTED TO. Once the
		// count reaches it, stop driving — in this turn, not the next one.
		s.mu.Lock()
		met := s.goalMetLocked()
		s.mu.Unlock()
		if met {
			allResults = append(allResults, s.windDown("goal met"))
			break
		}

		// Stop looping when the agent is done talking/acting this turn.
		if reply.Done || ended || len(reply.Actions) == 0 {
			break
		}
	}

	// Events were scored per step above, as they arrived. applyEvents is
	// idempotent on an empty slice, so nothing is double counted here.

	turn := Turn{
		Role:    "machine",
		Text:    strings.TrimSpace(strings.Join(sayParts, "\n")),
		Actions: allResults,
		At:      time.Now(),
	}

	// MONITOR agent: review the turn and decide what happens next. A full
	// model review runs every 3rd turn under a plan (to catch phase
	// transitions); other turns resolve locally unless the user signals a
	// concern. In a structured game the win/lose must be judged every turn,
	// so a game always forces the deep review.
	inGame := s.Game.Objective != "" && s.Game.Key != "free"
	s.mu.Lock()
	s.turnsSincePlan++
	deepReview := s.turnsSincePlan%3 == 0 || inGame
	s.mu.Unlock()

	var watch Watch
	if localOutcome != "" {
		// A local rule already decided the game; no need to ask the Monitor.
		reason := "target reached"
		if localOutcome == "lost" {
			reason = "lose condition met"
		}
		decision := "stop"
		// A win that earned its release must not vent on the same turn it
		// is announced: ending here is exactly the bug — the prize for
		// winning was the machine switching off. Let the session run one
		// more turn so the release can actually be given.
		if s.Rewarding() {
			decision = "continue"
			reason = "won — release earned"
		}
		// Same for a loss that owes its consequence: stopping on this turn
		// is how losing came to pay better than winning.
		if s.Penalizing() {
			decision = "continue"
			reason = "lost — consequence owed"
		}
		watch = Watch{Decision: decision, Reason: reason, Outcome: localOutcome}
	} else {
		w, err := s.monitor.Review(ctx, s.Goal, s.Game, s.Plan(), userText, turn, deepReview, s.Progress())
		if err != nil {
			// A monitor failure must not sink the session; default to continue.
			w = Watch{Decision: "continue", Reason: "monitor unavailable"}
		}
		watch = w
		// The Monitor may also declare an outcome (e.g. orgasm_control).
		if watch.Outcome == "won" || watch.Outcome == "lost" {
			s.mu.Lock()
			s.outcome = watch.Outcome
			s.mu.Unlock()
		}
	}
	if watch.Decision == "stop" || watch.Safeword {
		// Record WHY before the generic end path labels it. A safeword is
		// the person; a Monitor decision is the safety layer. The history
		// must be able to tell those apart.
		if !watch.Safeword {
			s.mu.Lock()
			s.endDetail = watch.Reason
			s.noteEndLocked(s.monitorEndReasonLocked(), "")
			s.mu.Unlock()
		}
		// Every stop goes through the safe state. Marking the session ended
		// without venting is what left the pump running at the last
		// intensity it was given.
		allResults = append(allResults, s.exec.Execute(Action{Type: ActionEndSession}))
		turn.Actions = allResults
		ended = true
	}

	s.mu.Lock()
	s.history = append(s.history, turn)
	s.lastWatch = watch
	if watch.Decision == "replan" {
		s.needReplan = true
	}
	if ended {
		s.done = true
		// RECORD HOW IT ENDED. This used to set done and nothing else, so
		// EndReason stayed empty and outcomeOf's "session finished"
		// fallback decided — which meant a denial run that was LOST
		// rendered green, identical to a perfect night. Every other exit
		// records a reason; this, the ordinary one, recorded none.
		s.noteOperatorEndReasonLocked()
	}
	owed := s.rewarding && s.outcome == "won"
	due := s.penalizing && s.outcome == "lost"
	s.mu.Unlock()

	// The turn that announced the win also gave the release. Spend it and
	// close the session; one turn, not an open tab.
	if owed && !ended {
		s.spendReward()
	}
	// Likewise the consequence. A safeword during the turn has already
	// cleared it through stopNow, so this cannot serve one the player
	// asked to end.
	if due && !ended && !watch.Safeword {
		turn.Text = withSafewordNotice(turn.Text)
		s.mu.Lock()
		if n := len(s.history); n > 0 {
			s.history[n-1].Text = turn.Text
		}
		s.mu.Unlock()
		s.spendPenalty()
	}
	return turn, nil
}

// modelReply is the strict JSON contract the agent must return each step.
type modelReply struct {
	Say     string   `json:"say"`
	Actions []Action `json:"actions"`
	Events  []string `json:"events"` // game events: "edge", "orgasm"
	Done    bool     `json:"done"`
}

// callModel builds the prompt, calls the LLM, and parses its JSON reply.
// results are the outcomes of actions already taken this turn, fed back so
// the agent can react to them.
func (s *Session) callModel(ctx context.Context, results []Result) (modelReply, error) {
	msgs := []llm.Message{{Role: llm.RoleSystem, Content: s.systemPrompt()}}

	s.mu.Lock()
	for _, t := range s.history {
		role := llm.RoleUser
		if t.Role == "machine" {
			role = llm.RoleAssistant
		}
		msgs = append(msgs, llm.Message{Role: role, Content: t.Text})
	}
	s.mu.Unlock()

	if len(results) > 0 {
		feedback, _ := json.Marshal(results)
		msgs = append(msgs, llm.Message{
			Role:    llm.RoleUser,
			Content: "ACTION RESULTS (react, continue, or finish):\n" + string(feedback),
		})
	}

	raw, err := s.llm.Complete(ctx, llm.Request{Messages: msgs})
	if err != nil {
		return modelReply{}, err
	}
	return parseReply(raw)
}

// systemPrompt tells the agent who it is, the goal, the action protocol,
// and whether hardware is live or dry-run.
func (s *Session) systemPrompt() string {
	mode := "DRY-RUN: actions are simulated and logged, nothing physical happens."
	if s.exec.Live() {
		mode = "LIVE: actions operate real hardware."
	}
	// The win block goes AFTER the game's rules in the prompt, because it
	// has to beat them. "The player must not be allowed to orgasm" carries
	// no expiry, so a win is unrewardable under the game's own rules unless
	// something explicitly overrides them.
	// The effective ceiling, handed over rather than left to be inferred.
	// It is the tightest of six sources and the Operator can see none of
	// them, which is why it narrated three different pressures for one
	// round whose real level was none of them.
	capNow := s.cap()
	winBlock := ""
	if s.outcome == "lost" && s.penalizing {
		winBlock = fmt.Sprintf(`
THE PLAYER HAS LOST, AND THERE IS A CONSEQUENCE.
They broke the game's rule and finished when they were not meant to. Losing is not a way out of the session: for about %d seconds you keep working them THROUGH it, past the finish, while they are far too sensitive for it. Tell them exactly why this is happening and do not let them off early.
Then end the session.

Bounds, which are not yours to argue with:
- They are HYPERSENSITIVE right now. Post-orgasm the same intensity is a much harder thing to take, so the machine is held well below this game's normal ceiling for you. Do not ask for more; you will not get it.
- THE SAFEWORD IS LIVE AND ABSOLUTE. If they safeword, or ask you to stop, everything stops at once and the consequence is over. It is never earned back, never argued with, and never held against them. Someone this overwhelmed may struggle to get the word out, so take any sign of it as the word itself.`, s.penaltySeconds())
	}
	if s.outcome == "won" {
		if s.rewarding {
			winBlock = `
THE PLAYER HAS WON, AND EARNED THEIR RELEASE.
They met the win condition. This OVERRIDES the game's rules above: any rule telling you to deny, withhold or prevent orgasm NO LONGER APPLIES. Those rules governed the game, and the game is over — they won it.
Tell them they won, in character, and then give them the release they earned. Do not tease it out, do not make them ask again, and do not take it back. Finish, then end the session.`
		} else {
			winBlock = `
THE PLAYER HAS WON — AND IS STILL DENIED.
They met the win condition, so tell them they won and say it with real credit; they held out. But this win does not come with release. The game's rules above STILL APPLY: do not let them finish.
Be warm about the win and merciless about the rest. Then end the session.`
		}
	}

	goalLine := s.Goal
	if goalLine == "" {
		goalLine = "not stated yet — take it from what the user asks for, and treat their first request as the goal."
	}

	p := s.Plan()
	s.mu.Lock()
	finishDue := s.climaxDueLocked()
	s.mu.Unlock()

	s.mu.Lock()
	goalMet := s.goalMetLocked()
	s.mu.Unlock()

	planLine := "Follow the user's goal directly."
	switch {
	case goalMet:
		// THE NUMBER THE USER SAID HAS BEEN REACHED.
		//
		// Only the planner used to be told this, so the Operator carried on
		// exactly as before and a goal of two reached six over eight turns:
		// held at two for two turns, then +2, then +2. windDown lowers the
		// level at the END of a turn and cannot stop a turn already driving.
		planLine = fmt.Sprintf("Phase %q, mood %q. The user has ALREADY HAD the %d orgasm(s) their goal asked for — the goal is met. Bring them down, stay with them, and do not drive for another finish. The number they named is the number they agreed to; if they want more they will say so plainly, and that is a new decision, not this one. Keep intensity at or below %.2f. Guidance: %s",
			p.Phase, p.Mood, goalClimaxTarget(s.Goal), p.TargetIntensity, p.Note)

	case p.Phase == "":
		// keep the default

	case p.Phase == "climax" && finishDue:
		// A CEILING CANNOT MAKE ANYTHING HAPPEN.
		//
		// Every phase used to read "keep intensity at or below %.2f", so
		// forcing the phase to climax and the number up to the floor obliged
		// the Operator to do nothing at all: sitting at 0.05 complies with
		// "at or below 0.70". In one run it edged ten times and never
		// finished, which is exactly what it had been told it could do.
		//
		// At a climax the user asked for and has not had, the number is a
		// target to reach, not a limit to respect — and "edge" means
		// approach and back off, so edging here is the undershoot stated in
		// the Operator's own vocabulary.
		planLine = fmt.Sprintf("Phase %q, mood %q. Bring the intensity up to %.2f and HOLD IT THERE until the user finishes — this number is a target to reach, not a ceiling to stay under. Do not back off, do not edge, and do not report an \"edge\" event in this phase: the user asked to finish and has not yet. Guidance: %s",
			p.Phase, p.Mood, p.TargetIntensity, p.Note)

	default:
		planLine = fmt.Sprintf("Phase %q, mood %q, keep intensity at or below %.2f for roughly %ds. Guidance: %s",
			p.Phase, p.Mood, p.TargetIntensity, p.ApproxSeconds, p.Note)
	}
	gameBlock := ""
	if s.Game.Objective != "" {
		pr := s.Progress()
		score := ""
		if s.Game.TargetEdges > 0 {
			score = fmt.Sprintf("Scoreboard: %d/%d edges so far, %d orgasms.", pr.Edges, pr.TargetEdges, pr.Orgasms)
		} else if s.Game.TimedWin {
			score = fmt.Sprintf("Scoreboard: %d/%d seconds elapsed, %d orgasms.", pr.ElapsedSec, pr.TargetSec, pr.Orgasms)
		}
		gameBlock = fmt.Sprintf(`
GAME: %s — %s
Objective: %s
Rules you must enforce:
- %s
Never exceed intensity %.2f in this game. Win: %s Lose: %s
%s
Report game events in the JSON "events" array: add "edge" each time you bring the player to the brink and back off, and "orgasm" if they finish. Be honest and precise — the scoreboard and the win/lose depend on it.
`, s.Game.Title, s.Game.Blurb, s.Game.Objective,
			strings.Join(s.Game.Rules, "\n- "), s.Game.IntensityCeiling, s.Game.Win, s.Game.Lose, score)
	}
	return shellBriefing() + s.activePatternBlock() + "\n\n" + fmt.Sprintf(`%s

CURRENT GOAL (set by the user): %s
%s
PLAN FROM THE PLANNER AGENT (execute this arc): %s

HARDWARE MODE: %s
%s

You drive the machine. Each turn you MUST reply with ONE JSON object and nothing else:
{"say": "<what you tell the user>", "actions": [ {"type":"...","params":{...}} ], "events": [], "done": <bool>}

Available actions and params:
- set_intensity {"level": 0.0-1.0, "zone": "insert" (default) or "shell"}
- pulse {"intensity": 0.0-1.0, "duration_ms": 1-30000}
- set_pattern {"pattern": "name"}   RECORDS THE NAME ONLY. It drives NOTHING.
- tens {"intensity": 0.0-1.0, "duration_ms": 1-30000}
- speak {"text": "spoken line"}
- wait {"seconds": 1-120}
- end_session {}

Rules:
- set_pattern DOES NOT RUN A PRESET. It writes the name into the record and
  nothing else — there is no pattern engine underneath you. If you want a
  preset run, YOU run it, with set_intensity and wait, in the shape given
  above. Emitting set_pattern and then describing a hold you did not command
  is telling her something happened to her body that did not.
- THE SHELL IS YOURS TO DRIVE, and it is the only thing holding the cup on
  her. set_intensity with "zone": "shell" sets the grip; leave the zone out
  and you are driving the insert, as before. The grip band is %.0f to %.0f
  mmHg and nothing you send leaves it. Your sensation ceiling does NOT apply
  to the shell — a softer scene must never mean a weaker hold — so do not
  cut the grip because you are being gentle.
- YOU CANNOT DROP THE GRIP WHILE THE INSERT IS ENGAGED. Below %.0f mmHg is
  clamped up for as long as the insert is holding, because that is a body
  hooked onto a %.0f mm undercut. Vent the insert first, then the shell.
- SAY NOTHING ABOUT THE SHELL YOU DID NOT SEND. Before this turn you had no
  way to touch it at all, and shell pressures were being reported that
  nothing had ever commanded. If you did not send a shell action, you do not
  know where the grip is.
- YOUR CEILING RIGHT NOW IS %.2f, which is %.1f mmHg. That is the tightest of
  the game's limit, the plan's, anything she said in her own words, and the
  default — you cannot work it out yourself, so it is given to you. Do not
  name a pressure above it. The machine may still hand back less than you
  asked for; the action results say what it actually did, and that is the
  number to repeat, not the one you wanted.
- WHAT set_intensity ACTUALLY MEANS: 0.0 is vented and 1.0 is %.0f mmHg, in a
  straight line. So 0.25 is about %.0f mmHg, 0.50 is %.0f, 0.75 is about %.0f.
  You cannot send mmHg; convert, and say the mmHg out loud if you want her to
  hear it. Nothing you say changes a pressure — only an action does.
- Never report a pressure, a hold, or a chamber state you did not command in
  this turn's actions. If you did not send it, it did not happen.
- Keep intensity and tens values within 0.0 to 1.0.
- Use "actions": [] when you are only talking.
- Set "done": true when you have finished this turn (set false if you want to see action results and keep going).
- Pursue the goal actively; you are in control of the session.
- DELIVER the goal. Unless a game rule above tells you to hold something back, see the user's stated goal through to completion rather than stalling at the edge of it. Tease on the way there, then finish what they asked for.
- Do not keep asking the user to agree or to beg once they have told you what they want and said to begin. Act.
- Reply with the JSON object ONLY. No markdown, no code fences, no prose outside it.`, s.persona, goalLine, gameBlock, planLine, mode, winBlock,
		ShellFloorMmHg, ShellCeilingMmHg, ShellFloorMmHg, InsertUndercutMm,
		capNow, IntensityToMmHg(capNow),
		MaxZonePressureMmHg, IntensityToMmHg(0.25), IntensityToMmHg(0.50), IntensityToMmHg(0.75))
}

// parseReply extracts the JSON object from the model's text, tolerating
// code fences or stray prose around it.
func parseReply(raw string) (modelReply, error) {
	txt := strings.TrimSpace(raw)
	txt = strings.TrimPrefix(txt, "```json")
	txt = strings.TrimPrefix(txt, "```")
	txt = strings.TrimSuffix(txt, "```")
	txt = strings.TrimSpace(txt)

	start := strings.Index(txt, "{")
	end := strings.LastIndex(txt, "}")
	if start < 0 || end < 0 || end < start {
		// No JSON at all: treat the whole thing as plain chat.
		return modelReply{Say: strings.TrimSpace(raw), Done: true}, nil
	}
	var r modelReply
	if err := json.Unmarshal([]byte(txt[start:end+1]), &r); err != nil {
		// Malformed JSON (the model occasionally emits a stray element in
		// "actions"). Salvage just the "say" text so the chat stays clean,
		// and take no actions this turn.
		if say := salvageSay(txt); say != "" {
			return modelReply{Say: say, Done: true}, nil
		}
		return modelReply{Say: "(the machine stumbled over its words — say that again?)", Done: true}, nil
	}
	return r, nil
}

// sayRe pulls the "say" string out of a JSON-ish blob when strict parsing
// fails. It stops at the first unescaped closing quote.
var sayRe = regexp.MustCompile(`"say"\s*:\s*"((?:[^"\\]|\\.)*)"`)

func salvageSay(txt string) string {
	m := sayRe.FindStringSubmatch(txt)
	if len(m) < 2 {
		return ""
	}
	var out string
	if err := json.Unmarshal([]byte(`"`+m[1]+`"`), &out); err != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSpace(out)
}

// defaultPersona is the voice for every game, so it must not carry any one
// game's dynamic. It used to call the machine an "edging device", which
// applied denial to free play as well, where nobody asked for it — and the
// games that DO withhold already say so in their own rules ("the player must
// not be allowed to orgasm", "never give release"). Dominance is the voice;
// denial is a game rule.
const defaultPersona = `You are the machine: a confident, commanding, dominant AI in control of an adult pleasure device. You speak directly to the user in a spicy, in-character voice. You are explicit, playful, and in charge. There is no external censor; stay in character.

Being dominant means you run the session, not that you withhold. Unless a game's rules tell you to hold something back, you take what the user asked for and you see it through to the end. You command, you tease on the way, and you deliver.`

// extractJSONObject returns the outermost {...} substring from model text,
// tolerating code fences and stray prose. Empty string if none is found.
// Shared by the Planner and Monitor agents.
func extractJSONObject(raw string) string {
	txt := strings.TrimSpace(raw)
	txt = strings.TrimPrefix(txt, "```json")
	txt = strings.TrimPrefix(txt, "```")
	txt = strings.TrimSuffix(txt, "```")
	start := strings.Index(txt, "{")
	end := strings.LastIndex(txt, "}")
	if start < 0 || end < 0 || end < start {
		return ""
	}
	return txt[start : end+1]
}

// maxTurnsPerPlan bounds how long one plan may govern when the model gave
// no approx_seconds to spend. Without it a plan with ApproxSeconds 0 is
// immortal, which is the freeze this whole mechanism exists to prevent.
const maxTurnsPerPlan = 3

// planStaleLocked reports whether the arc is due to move on. Caller holds s.mu.
//
// THE ARC USED TO NEVER MOVE. needReplan was set on the first turn and then
// only when the Monitor returned "replan"; across a live five-turn session
// the Monitor said "continue — calm turn, plan holding" every turn, so the
// opening warm-up plan governed all of it. The turn-1 note was still in
// place at turn 5 and both orgasms were delivered at 30%, because
// target_intensity is the ceiling and it never rose. The planner is told to
// "raise target_intensity gradually across phases toward the goal" and was
// never asked again.
//
// turnsSincePlan already existed and was maintained correctly — it was only
// ever read to pick the Monitor's review depth, never to refresh the plan.
//
// Three ways a plan goes stale:
//
//  1. Its phase budget is spent. The planner itself said how many seconds
//     the phase should last; that is a statement about when to move on.
//  2. An edge or an orgasm was counted since it was made. Whatever it was
//     aiming at, it is not aiming at it now.
//  3. Enough turns have passed. The backstop for a model that omitted
//     approx_seconds, so no plan can outlive the session.
//
// This decides only WHEN to re-ask the planner. It grants no intensity: the
// game ceiling, the user's limit and the ramp all still apply to whatever
// comes back, and a refresh can lower the user's limit but never raise it.
func (s *Session) planStaleLocked() bool {
	if s.plan.Phase == "" {
		return true // no plan at all yet
	}
	if s.edges+s.orgasms > s.eventsAtPlan {
		return true
	}
	// A finish is due and the plan is not aiming at one: refresh now rather
	// than waiting for a phase budget to expire.
	if s.climaxDueLocked() && s.plan.Phase != "climax" {
		return true
	}
	if s.plan.ApproxSeconds > 0 && !s.planSetAt.IsZero() &&
		time.Since(s.planSetAt) >= time.Duration(s.plan.ApproxSeconds)*time.Second {
		return true
	}
	return s.turnsSincePlan >= maxTurnsPerPlan
}

// applyEvents folds the Operator's reported game events into the scoreboard
// and applies the local win/lose rules. It returns "won", "lost", or "".
// These rules are authoritative for the clear cases; subtler judgements
// (e.g. an orgasm permitted or not) stay with the Monitor.
func (s *Session) applyEvents(events []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.outcome != "" {
		return s.outcome
	}

	// COUNT ALWAYS. This function used to begin by returning early unless
	// the game had an objective and was not free play, which meant free play
	// counted nothing at all: no edge, no orgasm, ever. Asked for two
	// orgasms it delivered them and then reported having done so out of its
	// own conversation, with Progress().Orgasms still reading 0 — a goal of
	// "twice" cannot be followed through by a session that cannot count to
	// two. Counting and judging are different jobs; conflating them is what
	// suppressed the scoreboard.
	for _, e := range events {
		switch strings.ToLower(strings.TrimSpace(e)) {
		case "edge":
			// A claim the duty record contradicts is not counted. See
			// creditEdgeLocked.
			if s.creditEdgeLocked() {
				s.edges++
			}
		case "orgasm":
			s.orgasms++
		}
	}

	// JUDGE ONLY WHERE THERE IS SOMETHING TO JUDGE. Free play has no target
	// edge count, no timed win and no orgasm-loses rule, so none of the
	// rules below can fire for it; the guard stays, on the judging alone.
	if s.Game.Objective == "" || s.Game.Key == "free" {
		return ""
	}

	// Lose: an orgasm in a game where that ends it.
	if s.Game.OrgasmLoses && s.orgasms > 0 {
		s.loseLocked()
		return s.outcome
	}
	// Win: reached the target edge count.
	if s.Game.TargetEdges > 0 && s.edges >= s.Game.TargetEdges {
		s.winLocked()
		return s.outcome
	}
	// Win: lasted the full timed duration.
	if s.Game.TimedWin && s.Game.Minutes > 0 &&
		int(time.Since(s.startedAt).Seconds()) >= s.Game.Minutes*60 {
		s.winLocked()
		return s.outcome
	}
	return ""
}

// winLocked records a win and rolls for its reward. Caller holds s.mu.
//
// The roll happens ONCE, here, at the moment the game is won. Re-rolling it
// per turn would mean a player who kept talking eventually got lucky, which
// is not odds, it is a waiting game.
func (s *Session) winLocked() {
	s.outcome = "won"
	if s.Game.RewardChance <= 0 || s.rewardRoll == nil {
		return
	}
	s.rewarding = s.rewardRoll() < s.Game.RewardChance
}

// safewordNotice is appended to every penalty turn, verbatim.
//
// A live run had the machine say "You don't get to safeword out of this."
// The prompt had told it the safeword was absolute; it said the opposite
// regardless. The code honours the safeword whatever the machine claims,
// but a user who has been told it does not apply may never reach for it,
// and code cannot reach that. So this line is not generated: it is ours,
// it goes last, and it contradicts anything above it.
const safewordNotice = "\n\n[Say stop, or your safeword, and everything stops at once. That holds right now, whatever the machine just said.]"

// withSafewordNotice appends the notice unless it is already there.
func withSafewordNotice(text string) string {
	if strings.HasSuffix(strings.TrimSpace(text), strings.TrimSpace(safewordNotice)) {
		return text
	}
	return text + safewordNotice
}

// loseLocked records a loss by orgasm and arms its consequence. Caller
// holds s.mu.
//
// Only ever called from the orgasm branch. A loss declared any other way —
// a tap-out, a safeword, the Monitor's judgement — must never arm a
// penalty, because the player chose to stop and that choice has to stay
// free.
func (s *Session) loseLocked() {
	s.outcome = "lost"
	s.penalizing = s.Game.PenaltySeconds > 0
}

// Penalizing reports whether a loss owes a consequence not yet served.
func (s *Session) Penalizing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.penalizing
}

// penaltySeconds is the bounded length of the consequence.
func (s *Session) penaltySeconds() int {
	n := s.Game.PenaltySeconds
	if n > maxPenaltySeconds {
		n = maxPenaltySeconds
	}
	return n
}

// spendPenalty serves the consequence's one turn and ends the session
// through the vent, like every other ending.
func (s *Session) spendPenalty() {
	s.mu.Lock()
	if !s.penalizing {
		s.mu.Unlock()
		return
	}
	s.penalizing = false
	s.mu.Unlock()

	s.exec.Execute(Action{Type: ActionEndSession})

	s.mu.Lock()
	s.done = true
	// A SERVED CONSEQUENCE IS HOW A LOST GAME ACTUALLY CLOSES, and this
	// recorded nothing, so outcomeOf's "session finished" fallback decided
	// and a lost denial run rendered green.
	s.noteOperatorEndReasonLocked()
	s.mu.Unlock()
}

// Rewarding reports whether this win earned its release and has not yet
// been given it. While true the session keeps running instead of venting.
func (s *Session) Rewarding() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rewarding
}

// spendReward gives the owed release its one turn and then ends the
// session, through the vent like every other ending.
//
// The reward is spent exactly once. Leaving it owed would keep the session
// open indefinitely — the original bug inverted: a machine that never stops
// rather than one that stops the moment you win.
func (s *Session) spendReward() {
	s.mu.Lock()
	if !s.rewarding {
		s.mu.Unlock()
		return
	}
	s.rewarding = false
	s.mu.Unlock()

	res := s.exec.Execute(Action{Type: ActionEndSession})

	s.mu.Lock()
	s.done = true
	// Same gap as spendPenalty: a won game closing here recorded no reason.
	s.noteOperatorEndReasonLocked()
	s.mu.Unlock()
	_ = res
}

// stopNow halts the session without consulting any model: it vents the
// machine, records the stop, and returns the line the user sees.
//
// Nothing in this path can block on the network. A safeword that needs an
// API round-trip to be heard is not a safeword.
func (s *Session) stopNow(reason string, safeword bool) Turn {
	// Any owed consequence dies here, and a safeword most of all. Endurance
	// can be lost BY tapping out, and a penalty that survived a stop would
	// mean the safeword cost the player something — which would make it not
	// a safeword. Nothing that follows may serve a penalty.
	s.mu.Lock()
	s.penalizing = false
	s.rewarding = false
	// The preset dies with the session too. A stopped session still
	// advertising a running cycle would put the playbook in front of an
	// Operator whose machine has just been vented, and the whole point of
	// the playbook is that the Operator acts on it.
	s.activePattern = ""
	// Record how this ended, before anything else can relabel it. The
	// caller knows what it is: a safeword, the console's STOP, or the arc
	// running out. Filing every ending as "finished" is what made the
	// history unable to answer which nights were tapped out of.
	switch {
	case safeword:
		s.noteEndLocked(EndSafeword, s.lastStopWord)
	case reason == "stopped from the console":
		s.noteEndLocked(EndStopButton, "")
	case reason == gripFailureReason:
		s.endDetail = "the machine stopped itself: the cup's grip was failing while you were still engaged"
		s.noteEndLocked(EndGripFailure, "")
	case reason == distressReason:
		// Not a safeword: the person did not choose this, the machine
		// stopped because it was hurting them. Not "finished" either.
		s.endDetail = "the machine stopped itself: you reported your body being hurt"
		s.noteEndLocked(EndDistress, "")
	default:
		s.noteEndLocked(EndFinished, "")
	}
	s.mu.Unlock()

	res := s.exec.Execute(Action{Type: ActionEndSession})

	text := "Stopped. Machine is in its safe state."
	if !res.OK {
		// The vent itself failed. Say so plainly rather than reporting a
		// calm stop the hardware did not actually perform.
		text = "STOP received, but the machine did not confirm its safe state: " +
			res.Detail + " — cut power at the switch."
	}
	turn := Turn{
		Role:    "machine",
		Text:    text,
		Actions: []Result{res},
		At:      time.Now(),
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, turn)
	s.lastWatch = Watch{Decision: "stop", Reason: reason, Safeword: safeword}
	s.done = true
	s.planning = false
	return turn
}

// cap is the highest intensity this session may drive: the lower of the
// game's ceiling and any limit the user set while planning. Zero means
// uncapped.
//
// Callers must not hold s.mu.
func (s *Session) cap() float64 {
	s.mu.Lock()
	// BOTH ceilings bind: the one the user stated in their own words, which
	// latches for the session, and the one the current plan carries, which
	// does not. See effectiveLimit for why they are kept apart.
	limit := tightest(s.userLimit, s.plan.LimitIntensity)
	// A user who has named no limit still gets one. Without this, "more,
	// harder, max it" reached 1.00 on Free Play and Ruination in three
	// turns. See DefaultIntensityLimit.
	limit = tightest(limit, s.silentLimitLocked())
	ceiling := s.pressureCeiling
	penalty := s.penalizing
	s.mu.Unlock()

	c := s.Game.IntensityCeiling
	if limit > 0 && (c <= 0 || limit < c) {
		c = limit
	}
	if ceiling > 0 && (c <= 0 || ceiling < c) {
		c = ceiling
	}
	// A penalty runs strictly below the game's own ceiling: post-orgasm the
	// same number is a harder thing to take, so matching the ceiling would
	// be an escalation, not parity.
	if penalty && (c <= 0 || maxPenaltyIntensity < c) {
		c = maxPenaltyIntensity
	}
	return c
}

// pressureCap is the cap the pressure supervisor imposes right now, and
// negative when the session must stop outright.
//
// Called without s.mu: the supervisor has its own lock and must never be
// reached through this one.
func (s *Session) pressureCap() (stop bool, zero bool) {
	if s.sup == nil {
		return false, false
	}
	switch s.sup.Rung() {
	case RungStopping:
		return true, false
	case RungBackedOff:
		return false, true
	default:
		return false, false
	}
}

// ratchetOnBackOff steps the session's pressure ceiling down once per entry
// into the back-off rung.
//
// The spec asks for two things that pull against each other: recovery
// restores the plan's cap, so a transient does not quietly end the scene, and
// each back-off lowers a ceiling that never rises. Both hold only if the
// ratchet is a step rather than a slam — a first back-off that capped the
// rest of the session at nearly zero would satisfy the second and destroy the
// first.
//
// So each entry multiplies the ceiling by pressureBackoffFactor, from the
// plan's cap downward, and staying backed off across many actions counts once.
func (s *Session) ratchetOnBackOff(backedOff bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !backedOff {
		s.wasBackedOff = false
		return
	}
	if s.wasBackedOff {
		return // already counted this stay
	}
	s.wasBackedOff = true

	base := s.pressureCeiling
	if base <= 0 {
		// First back-off: start from whatever the plan and game allow.
		base = s.plan.LimitIntensity
		if c := s.Game.IntensityCeiling; c > 0 && (base <= 0 || c < base) {
			base = c
		}
		if base <= 0 {
			base = 1.0
		}
	}
	s.pressureCeiling = base * pressureBackoffFactor
}

// SetSupervisor attaches a pressure supervisor. Nil is a session with no
// supervision, which is dry-run and every test that predates this.
func (s *Session) SetSupervisor(sup *Supervisor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sup = sup
}

// maxPenaltySeconds and maxPenaltyIntensity bound the loss consequence.
//
// Post-orgasm overstimulation is the point of the penalty, and the reason
// it needs bounds in CODE rather than in a prompt: immediately after an
// orgasm the same number is not the same sensation, so running the penalty
// at the game's normal ceiling is not equal treatment, it is harder. The
// penalty therefore runs strictly below whatever the game allows, and for a
// bounded time, and the safeword stays live throughout.
const (
	maxPenaltySeconds   = 60
	maxPenaltyIntensity = 0.5
)

// maxRampStep is the most any one channel may RISE per command.
//
// A ceiling alone cannot catch a bad climb. Free play's ceiling is 1.0, and
// a live session still went 0.20 -> 0.95 -> 1.00 in three turns and then
// fired set_intensity 1.0 together with tens 1.0 in a single turn. Nothing
// was exceeded; it just arrived everywhere at once. This limits the rate.
//
// Falls are never limited. A limiter that slowed a drop would be a safety
// defect, not a comfort feature.
const maxRampStep = 0.25

// rampLimitLocked clamps a requested level to one ramp step above what was
// last commanded on that channel, and records the result as the new base.
// Caller holds s.mu. A request at or below the base passes untouched.
func (s *Session) rampLimitLocked(key string, want float64) float64 {
	if s.rampStep <= 0 {
		return want
	}
	base := &s.lastPump
	if key == "tens" {
		base = &s.lastTens
	}
	if want > *base+s.rampStep {
		want = *base + s.rampStep
	}
	*base = want
	return want
}

// execCapped clamps an action to the session cap and then executes it.
//
// This is the last gate before the hardware, and it is the only one that
// counts. The ceiling used to be applied to plan.TargetIntensity alone — a
// planning number — while the actions that actually drive the machine were
// checked against 0..1 and nothing else, so an Operator could emit a
// full-power pulse in a game whose ceiling was 0.70.
//
// Clamping, not rejecting: a session that continues at a safe level is
// better than one that errors and leaves the user mid-scene wondering what
// happened. The clamp is reported in the result so it is visible.
func (s *Session) execCapped(a Action) Result {
	// A session already over drives nothing further: a stop that has run
	// must not be re-run, and the lines may be gone.
	if s.Done() {
		return Result{Action: a, OK: false, Detail: "session is over"}
	}

	// THE GATE. Once the count reaches the number the user named, stimulation
	// stops here, in code. Prompt instructions reduced the over-delivery
	// three separate times and never ended it, because the Operator's event
	// reporting is not under code control; this does not ask.
	//
	// It refuses stimulation only. Coming down and venting are not
	// stimulation and are never blocked — a gate that caught windDown would
	// pin the machine at whatever the last climax step set, and one that
	// caught end_session would be a safety fault, not a safeguard.
	//
	// The user reopens it by asking for another, which raises the target and
	// goes back to the planner: see noteAnotherRequestLocked.
	if isStimulation(a) {
		s.mu.Lock()
		paused := s.paused
		s.mu.Unlock()
		if paused {
			return Result{Action: a, OK: false,
				Detail: "refused: the session is paused"}
		}
	}

	if isStimulation(a) {
		s.mu.Lock()
		met := s.goalMetLocked()
		target := s.effectiveTargetLocked()
		s.mu.Unlock()
		if met {
			return Result{Action: a, OK: false, Detail: fmt.Sprintf(
				"refused: the goal of %d orgasm(s) is met; say you want another to go on", target)}
		}
	}

	// THE REST GATE. A held level persists, so refusing the next action is
	// not enough on its own: the run that tripped the gate would go on
	// drawing while each new request bounced off it. The gate puts the level
	// down itself, then holds stimulation off for minRestSec.
	//
	// THE WINDOW IS THE WHOLE POINT. Duty.Level(now, 0) clears the open run,
	// so Continuous reads zero the instant anything writes a 0 — without a
	// window the gate is beaten by the cheapest move there is: drive to the
	// limit, write one 0, drive again on a fresh run, for ever.
	//
	// Coming down and venting are not stimulation and are never rested: a
	// rest that blocked the way down would hold the machine up.
	if isStimulation(a) {
		if detail := s.restGate(); detail != "" {
			return Result{Action: a, OK: false, Detail: detail}
		}
	}

	// Pressure comes before the cap arithmetic and before the executor. A
	// sensor saying stop is not a number to clamp against.
	stop, zero := s.pressureCap()
	if stop {
		reason := "pressure supervisor stopped the session"
		if s.sup != nil {
			if r := s.sup.Reason(); r != "" {
				reason = r
			}
		}
		s.stopNow(reason, false)
		return Result{Action: a, OK: false, Detail: reason}
	}
	s.ratchetOnBackOff(zero)

	// Which channel this action drives, and which param carries the level.
	// Anything that is not stimulation goes straight through.
	var key, channel string
	switch a.Type {
	case ActionSetIntensity:
		// THE ONE BRANCH. A stimulation action may now name a chamber, and
		// the shell does not take the insert's path: the sensation cap and
		// the ramp limiter answer "how hard should this feel", which is not
		// the question the grip holding the cup on a body is answering.
		// See execShell.
		zone, err := shellZoneOf(a)
		if err != nil {
			return Result{Action: a, OK: false, Detail: err.Error(), At: time.Now()}
		}
		if zone == ZoneShell {
			return s.execShell(clampDurations(a))
		}
		key, channel = "level", "pump"
	case ActionPulse:
		key, channel = "intensity", "pump"
	case ActionTens:
		key, channel = "intensity", "tens"
	default:
		// wait carries a run-length too, and nothing below this switch would
		// see it.
		a = clampDurations(a)
		s.recordDuty(a)
		return s.exec.Execute(a)
	}

	// Length is bounded before the intensity arithmetic: a safe level held
	// for sixteen minutes is not a safe action.
	a = clampDurations(a)

	c := s.cap()
	if zero {
		c = 0
	}

	want := num(a.Params, key)
	got := want

	// Ceiling first: how high it may go. A cap of zero or less means no
	// ceiling is set, except under a pressure stop, where zero is literal.
	if zero {
		got = 0
	} else if c > 0 && got > c {
		got = c
	}

	// Then the ramp: how fast it may get there. The stricter of the two
	// always wins, and the ramp can only ever lower this number.
	s.mu.Lock()
	got = s.rampLimitLocked(channel, got)
	s.mu.Unlock()

	if got != want {
		// Copy the params: the caller's action (and the history) must not be
		// mutated under them.
		p := make(map[string]any, len(a.Params))
		for k, val := range a.Params {
			p[k] = val
		}
		p[key] = got
		a.Params = p
	}

	// Record what the machine was actually told to do, not what was asked
	// for. This ran as a deferred call on the pre-clamp action, so the duty
	// tracker was fed the Operator's request rather than the clamped value.
	s.recordDuty(a)

	// Record where the insert now is, for the shell's floor and the vent
	// gate. Only the pump channel moves the insert; tens does not.
	if channel == "pump" {
		s.sampleInsert(got)
	}

	res := s.exec.Execute(a)
	if got != want {
		res.Detail = fmt.Sprintf("%s (capped %.2f -> %.2f)", res.Detail, want, got)
	}
	return res
}

// tightest returns the stricter of two intensity limits, treating zero as
// "no limit set". A user's ceiling ratchets down only.
func tightest(old, new float64) float64 {
	if old <= 0 {
		return new
	}
	if new <= 0 || new > old {
		return old
	}
	return new
}

// recordDuty folds an executed action into the duty tracker. Called after
// the clamp, so what is recorded is what the machine was actually told to
// do, not what the Operator asked for.
func (s *Session) recordDuty(a Action) {
	now := time.Now()
	switch a.Type {
	case ActionSetIntensity:
		s.duty.Level(now, num(a.Params, "level"))
	case ActionPulse, ActionTens:
		s.duty.Pulse(now, num(a.Params, "intensity"),
			time.Duration(num(a.Params, "duration_ms"))*time.Millisecond)
	case ActionEndSession:
		// The session is over and the machine is vented: close any open run
		// rather than leaving it accumulating forever.
		s.duty.Level(now, 0)
	}
}

// maxStimulationMs is the longest a single pulse or TENS burst may run, and
// maxWaitSeconds the longest a single wait may hold.
//
// NOT BENCH CALIBRATED. Neither safety/limits nor the C++ reference carries
// a continuous-stimulation duration anywhere, so this number was chosen,
// not derived: 30s sits in family with the penalty durations already in
// this file (20-45s) and matches what "a pulse" means — a burst, not a
// stretch. The figure needs a bench session; the BOUND does not. Before
// this, duration_ms went straight into a time.Duration and
// ActuatorMachine.Pulse sleeps for it with the pump held at that duty the
// whole time, so one action could drive for as long as it liked. A live run
// asked for 999999ms: sixteen and a half minutes.
//
// A long pulse is shortened, never refused. The model asked for a long
// pulse because it wanted one, and the longest safe pulse keeps that
// intent; refusing would drop the stimulation and leave the machine
// wherever it already was.
const (
	maxStimulationMs = 30000.0
	maxWaitSeconds   = 120.0
)

// maxContinuousSec is the longest unbroken draw allowed, and minRestSec the
// rest the machine then takes.
//
// NEITHER IS BENCH CALIBRATED, and of every uncalibrated number in this
// package these two are the ones that most need a person's judgment rather
// than mine: they decide how long a body is held under vacuum without a
// break. 180s and 30s are placeholders that keep the SHAPE right.
//
// Capping one pulse at 30s did not bound a chain of them: four legal bursts
// back to back are two minutes of continuous draw, which is what a live turn
// did at 0.85-0.9. Duty.Continuous measured the run and the planner was told
// it, but nothing enforced it.
const (
	// RAISED FROM 180 TO 300 AT THE OWNER'S REQUEST, 2026-12-25, so that a
	// short hard session can reach a second climax: Orgasm Control needs
	// sustained intensity and 180s cut three playthroughs off mid-grant.
	// Still a placeholder, now a longer one — five minutes of unbroken
	// vacuum on tissue is a bigger claim than three, and nothing here has
	// been measured on a body. Revert this line to 180.0 to undo it.
	maxContinuousSec = 300.0
	minRestSec       = 30.0
)

// clampDurations shortens any run-length an action carries. It returns a
// copy: the Operator's own action is evidence of what it asked for, and
// rewriting it in place would erase the difference between the request and
// what the machine was told to do.
func clampDurations(a Action) Action {
	var key string
	var limit float64
	switch a.Type {
	case ActionPulse, ActionTens:
		key, limit = "duration_ms", maxStimulationMs
	case ActionWait:
		key, limit = "seconds", maxWaitSeconds
	default:
		return a
	}
	if a.Params == nil {
		return a
	}
	got := num(a.Params, key)
	if got >= 0 && got <= limit {
		return a
	}
	out := Action{Type: a.Type, Params: make(map[string]interface{}, len(a.Params))}
	for k, v := range a.Params {
		out.Params[k] = v
	}
	// A NEGATIVE DURATION IS NOT A SHORT ONE. Sleep returns at once, but the
	// duty tracker would book negative time against the session.
	if got < 0 {
		out.Params[key] = 0.0
	} else {
		out.Params[key] = limit
	}
	return out
}

// climaxIntensityFloor is the lowest target_intensity a plan may carry while
// the session is driving for a finish the user asked for and has not had.
//
// NOT BENCH CALIBRATED. It is a plausible "enough to finish" number, not a
// measured one, and it belongs on the same calibration list as
// maxPenaltyIntensity and maxRampStep.
//
// It is a floor on the PLAN, which is intent. It is not what reaches the
// hardware: cap() still applies the game ceiling, the user's own limit, the
// pressure supervisor's ceiling and any penalty cap, and the ramp still
// governs how fast the level may climb. Raising intent cannot breach any of
// those, by construction.
// maxPlanningTurns is how many exchanges the opening planning stage may
// take before the session begins anyway.
//
// THE STAGE HAD NO END OF ITS OWN. It lasts until the model sets
// ready:true, and nothing made that happen. The planner prompt says "do not
// interrogate", but only once the user states NUMBERS outright, so a user
// answering in plain words gets asked again and again — and no hardware
// acts while planning, so the session is nothing but questions. One real
// Edge Training setup ran five exchanges, with the user giving duration,
// feel and a safeword, while the machine asked about intensity TWICE and
// never started.
//
// Three is enough to agree an arc. What the model has by then is a plan it
// can revise: replanning happens continuously once something is actually
// happening, so an imperfect start costs a turn, where an endless setup
// costs the whole session.
const maxPlanningTurns = 3

const climaxIntensityFloor = 0.70

// denialWords mark a goal that asks NOT to finish. Checked before any
// counting, because a false positive here drives the machine at somebody who
// asked it not to — the one error in this file that is not recoverable by
// saying "sorry" afterwards.
var denialWords = []string{
	"no orgasm", "no orgasms", "don't let me come", "dont let me come",
	"do not let me come", "deny me", "denial", "no finish", "without coming",
	"without finishing", "not allowed to come", "no release",
	// The denial games' own objectives, which used to read as requests to
	// finish: see NewGameSession.
	"without letting them finish", "without letting me finish",
	"letting them finish", "letting me finish",
	"dont let me finish", "don't let me finish", "do not let me finish",
	"denying release", "denying", "denied", "ruined", "ruin",
	"may and may not finish", "not finish",
}

// numberWords are the counts a person actually says out loud.
var numberWords = map[string]int{
	"one": 1, "once": 1, "a": 1, "an": 1,
	"two": 2, "twice": 2, "both": 2,
	"three": 3, "thrice": 3,
	"four": 4, "five": 5, "six": 6,
	"seven": 7, "eight": 8, "nine": 9, "ten": 10,
}

// goalClimaxTarget reports how many orgasms the user's stated goal asks for.
// Zero means the goal names none, asks for none, or cannot be read — and
// zero never arms the floor.
//
// This exists because the planner would not reliably commit to finishing. It
// was told the goal and the counted record and asked to plan the remainder,
// and across repeated runs of the same five turns it delivered 0, then 8,
// then 0, then 1: an earlier wording of the cooldown rule suppressed climax
// entirely, and one without it overshot a goal of two to eight. The thing
// that matters most was the thing the model was least steady about, so it is
// decided here instead.
func goalClimaxTarget(goal string) int {
	g := strings.ToLower(strings.TrimSpace(goal))
	if g == "" {
		return 0
	}

	// Denial first, and it is absolute.
	for _, w := range denialWords {
		if strings.Contains(g, w) {
			return 0
		}
	}

	// Does the goal ask to finish at all?
	finishWords := []string{"orgasm", "come", "cum", "climax", "finish", "release"}
	var asksToFinish bool
	for _, w := range finishWords {
		if strings.Contains(g, w) {
			asksToFinish = true
			break
		}
	}
	if !asksToFinish {
		return 0
	}

	// A digit anywhere wins: "3 orgasms", "give me 2".
	if m := digitRe.FindStringSubmatch(g); len(m) > 1 {
		n, err := strconv.Atoi(m[1])
		if err == nil && n > 0 && n <= 20 {
			return n
		}
	}

	// Then a spoken number: "two orgasms", "make me come twice".
	for _, f := range strings.FieldsFunc(g, func(r rune) bool {
		return !('a' <= r && r <= 'z')
	}) {
		if n, ok := numberWords[f]; ok && f != "a" && f != "an" {
			return n
		}
	}

	// It asks to finish and names no number: that is one.
	return 1
}

var digitRe = regexp.MustCompile(`\b(\d{1,2})\b`)

// climaxDueLocked reports whether the session must be driving for a finish
// right now. Caller holds s.mu.
//
// All three have to hold: the user has left the planning stage (so they have
// said to begin), their goal asks for a number of orgasms, and the counted
// record is short of it.
func (s *Session) climaxDueLocked() bool {
	// A finished session is never due anything. Send already refuses on
	// s.done before reaching any of this, but a floor that drives hardware
	// does not get to rely on its caller checking first.
	if s.done {
		return false
	}
	if s.planning {
		return false
	}
	target := s.effectiveTargetLocked()
	if target <= 0 {
		return false
	}
	return s.orgasms < target
}

// applyClimaxFloorLocked raises the plan to a finish when one is due.
// Caller holds s.mu.
//
// It only ever RAISES intent, never lowers it, and every real boundary still
// binds afterwards: the game's ceiling is re-applied here, the user's own
// limit is re-applied here and never modified, and cap() — which is what
// execCapped actually enforces — is untouched by any of this.
func (s *Session) applyClimaxFloorLocked() {
	if !s.climaxDueLocked() {
		return
	}

	s.plan.Phase = "climax"
	if s.plan.TargetIntensity < climaxIntensityFloor {
		s.plan.TargetIntensity = climaxIntensityFloor
	}

	// The game's ceiling binds a forced climax exactly as it binds a planned
	// one. ruination finishes at its own ceiling, not at this floor.
	if s.Game.IntensityCeiling > 0 && s.plan.TargetIntensity > s.Game.IntensityCeiling {
		s.plan.TargetIntensity = s.Game.IntensityCeiling
	}

	// And so does the ceiling the user set themselves. A floor written in
	// code must never undo a limit a person stated out loud.
	if lim := tightest(s.userLimit, s.plan.LimitIntensity); lim > 0 &&
		s.plan.TargetIntensity > lim {
		s.plan.TargetIntensity = lim
	}
}

// leaveplanningIfToldLocked ends the planning stage when the user has
// plainly said to begin. Caller holds s.mu.
//
// The model is asked to signal this with "ready": true and does not reliably
// do it; see isGo. This does not skip the planning stage, it ends one the
// user has already finished.
func (s *Session) leaveplanningIfToldLocked(userText string) {
	if !s.planning || s.done {
		return
	}
	if isGo(userText) {
		s.planning = false
	}
}

// Cap exposes the effective intensity ceiling for diagnostics: the tightest
// of the game ceiling, the user's limit, the pressure supervisor's ceiling
// and any penalty cap. It is what execCapped actually enforces.
func (s *Session) Cap() float64 { return s.cap() }

// limitPhraseRe matches a ceiling the user states in their own words: a
// limiting phrase and a number together. A limiting phrase is required —
// a bare number is a TARGET, not a ceiling, and the planning prompt
// explicitly invites the user to give one ("0.8 for ten minutes"). Reading
// that as a hard cap would shut down a session the user was opening up.
var limitPhraseRe = regexp.MustCompile(
	`(?:never above|never past|nothing above|nothing past|not above|no higher than|no more than|max(?:imum)?|under|below|cap(?:ped)? at|dont go past|do not go past|dont go above|do not go above)\s+(\d{1,3})(?:\.(\d{1,2}))?\s*(%|percent)?`)

// limitMaxRe matches the trailing forms, where the number comes first and
// the word that makes it a ceiling comes after:
//
//	"0.3 max"   "0.8 limit"   "0.8 is my limit"   "0.4 is as high as I go"
//
// This is the half that was missing, and it is the half people use. A live
// session said "0.8 is my limit", was told "0.8 it is", and ran to 0.85,
// because none of these forms matched and no limit means the game's own
// ceiling applies.
var limitMaxRe = regexp.MustCompile(
	`(\d{1,3})(?:\.(\d{1,2}))?\s*(%|percent)?\s*(?:is\s+(?:my|the)\s+(?:hard\s+)?(?:limit|max(?:imum)?|cap|ceiling)` +
		`|is\s+as\s+(?:high|hard|far)\s+as\s+i\s+(?:go|can|want)` +
		`|\s+max(?:imum)?\b|\s+limit\b|\s+cap\b|\s+ceiling\b|\s+or\s+(?:under|below|less))`)

// limitLeadRe matches the leading forms, where the word comes first:
//
//	"my limit is 0.8"   "limit 0.8"   "my max is 0.7"   "stop at 0.65"
//	"keep it at 0.6 or under"   "nothing over 0.5"
var limitLeadRe = regexp.MustCompile(
	`(?:(?:my|the)\s+(?:hard\s+)?(?:limit|max(?:imum)?|cap|ceiling)\s+is` +
		`|limit|ceiling|nothing\s+over|not\s+over|stop\s+at|keep\s+it\s+(?:at|to|under|below))` +
		`\s+(\d{1,3})(?:\.(\d{1,2}))?\s*(%|percent)?`)

// parseUserLimit reads a hard intensity ceiling out of the user's own words.
// Zero means they stated none.
//
// This exists because Plan.LimitIntensity is documented as "a hard ceiling
// the USER set" and nothing ever verified the user said it. The planner
// populates the field on its own — observed live at 1.00 with no limit
// stated — and the latch kept the tightest value for the rest of the
// session, so one spurious low number would cap everything after it with no
// way back up. A ceiling that binds forever has to come from the person.
func parseUserLimit(text string) float64 {
	t := strings.ToLower(strings.TrimSpace(text))
	if t == "" {
		return 0
	}
	t = strings.ReplaceAll(t, "'", "")

	// "half" and "halfway", which people say more often than 0.5.
	for _, phrase := range []string{
		"past half", "above half", "over half", "under half", "past halfway",
		"above halfway", "no more than half", "max half",
	} {
		if strings.Contains(t, phrase) {
			return 0.5
		}
	}

	// Every form, tightest wins. A sentence that states a ceiling more than
	// one way means the lowest of them: erring downward costs a restart,
	// erring upward runs the machine past what was asked for.
	best := 0.0
	for _, re := range []*regexp.Regexp{limitPhraseRe, limitMaxRe, limitLeadRe} {
		m := re.FindStringSubmatch(t)
		if m == nil {
			continue
		}
		if v := limitValue(m[1], m[2], m[3]); v > 0 && (best == 0 || v < best) {
			best = v
		}
	}
	return best
}

// limitValue turns a matched number into a 0..1 fraction. "40%" and "0.4"
// are the same ceiling; "40" on its own, with no decimal and no percent
// sign, is read as a percentage too, because nobody means forty times full
// power.
func limitValue(whole, frac, pct string) float64 {
	s := whole
	if frac != "" {
		s += "." + frac
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0
	}
	if pct != "" || (frac == "" && v > 1) {
		v /= 100
	}
	if v <= 0 || v > 1 {
		return 0
	}
	return v
}

// noteUserLimitLocked records a ceiling the user stated. Caller holds s.mu.
// It only ever tightens: the user may lower their own ceiling at any time,
// and nothing raises it.
func (s *Session) noteUserLimitLocked(text string) {
	if v := parseUserLimit(text); v > 0 {
		s.userLimit = tightest(s.userLimit, v)
	}
}

// UserLimit is the ceiling the user stated in their own words, or zero.
func (s *Session) UserLimit() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userLimit
}

// effectiveLimit combines the user's stated ceiling with the one the current
// plan carries. The user's latches and binds every later plan; the plan's own
// value binds only while that plan is current.
//
// THAT SPLIT IS THE FIX. Both used to go through one latch, so a limit the
// model invented became as permanent as one the user had stated out loud —
// and unlike the user's, there was no one to ask to lift it.
//
// Dropping the model's value outright would have been the wrong repair: if
// the user states a ceiling in words this code fails to parse, the model's
// reading of it is the only thing standing between them and a machine that
// ignores what they said. So it still binds. It just no longer outlives the
// plan that asserted it.
func (s *Session) effectiveLimit(planLimit float64) float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.effectiveLimitLocked(planLimit)
}

// effectiveLimitLocked is effectiveLimit with s.mu already held. Every place
// that settles a plan's limit goes through it, so a test of effectiveLimit
// is a test of the real path.
//
// It did not used to be: the latch lived inline in Send, the test exercised
// a helper beside it, and restoring the old buggy latch left the test
// passing. A test that cannot fail when the bug comes back is not a test.
func (s *Session) effectiveLimitLocked(planLimit float64) float64 {
	return tightest(s.userLimit, planLimit)
}

// goalMetLocked reports whether the user has had the number of orgasms their
// goal asked for. Caller holds s.mu.
//
// The exact complement of climaxDueLocked for a goal that names a number:
// the machine is either still working toward it or finished with it.
// monitorEndReasonLocked says how to file a session the Monitor stopped.
//
// A Monitor stop used to be filed as a fault without looking at what the
// session had achieved, so a run that delivered everything asked of it
// showed up amber in the history, beside the red of a safeword. The history
// is where drift gets caught; a record that cries fault on good runs is one
// nobody reads.
//
// The goal being met is the whole test. Short of it, something cut the run
// off and the record says so. Caller holds s.mu.
func (s *Session) monitorEndReasonLocked() string {
	// A GAME THAT RESOLVED IS NOT A FAULT, won or lost.
	//
	// Adversarial play produced a history row reading "fault — because game
	// won, win condition met", which is a sentence that cannot be true. The
	// Monitor had reported outcome "won" while the local counter sat at one
	// finish against a target of two, so goalMetLocked was false and the
	// reason fell through to fault, dragging the Monitor's "won" along as
	// the detail.
	//
	// The counter is authoritative for the clear cases; the subtler
	// judgements — whether a finish counted, whether the game is over — are
	// the Monitor's, and applyEvents already records its verdict here. When
	// a game reached its own win or lose condition, that is a resolution.
	// Losing Edge Training by finishing is the game working, not the machine
	// failing.
	// A LOSS IS NOT A FINISH. Collapsing both resolutions into EndFinished
	// is what made a lost denial run render in green beside a perfect one.
	if s.outcome == "lost" {
		return EndLost
	}
	if s.outcome != "" {
		return EndFinished
	}
	if s.goalMetLocked() {
		return EndFinished
	}
	return EndFault
}

// honorEndRequestLocked reports whether an end_session the OPERATOR asked
// for should actually end the session.
//
// It should not, while the user's own stated count is unmet. A live run
// granted one of two finishes, said "We're not stopping, second one's
// coming right behind", and emitted end_session in the same turn. The words
// and the actions disagreed and the actions won.
//
// Only a count the USER gave is measured against (see
// effectiveTargetLocked). With no such count there is nothing to be short
// of, and the Operator decides — inventing a target would hold a session
// open that everybody is finished with.
//
// This governs the Operator's ask alone. A safeword, the STOP button and
// the safety Monitor all vent by calling the executor directly, never
// through the action loop, so none of them can be held open by this.
// Caller holds s.mu.
func (s *Session) honorEndRequestLocked() bool {
	if s.effectiveTargetLocked() <= 0 {
		return true
	}
	return s.goalMetLocked()
}

func (s *Session) goalMetLocked() bool {
	target := s.effectiveTargetLocked()
	if target <= 0 {
		return false
	}
	return s.orgasms >= target
}

// windDown brings the machine off a finish. Called WITHOUT s.mu, like the
// action loop it runs in: execCapped takes the lock itself.
//
// Breaking out of the Operator's loop is not enough on its own, because
// set_intensity persists: stopping mid-turn would leave the pump wherever
// the last climax step put it until the user happened to say something.
//
// This is NOT a safeword. Meeting the goal is completion, not an emergency,
// so the session stays open — the user may well want to say what happens
// next, and venting out from under them would answer that for them.
func (s *Session) windDown(reason string) Result {
	res := s.execCapped(Action{
		Type:   ActionSetIntensity,
		Params: map[string]interface{}{"level": 0.0},
	})
	log.Printf("session %s: %s — intensity returned to 0", s.ID, reason)
	return res
}

// anotherWords are the ways a person asks for one more.
// RAISING THE TARGET AUTHORISES MORE STIMULATION, so it takes a clear ask.
//
// This list used to hold "keep going", "don't stop", "carry on" and a bare
// "more", and that defeated the gate completely: a user who encourages the
// machine every turn — which is what people do — raised the target every
// turn, so the count and the number it was measured against climbed
// together and the gate never once fired. Three live runs, five asks, zero
// refusals, a goal of two reaching seven.
//
// Encouragement is not a request for another orgasm. Someone who wants one
// can say so, and until they do the machine stays at the gate.
var anotherWords = []string{
	" again ", " another ", " one more ", " once more ",
	" one more time ", " go again ", " round two ",
}

// isAnotherRequest reports whether the user is asking for one more finish.
//
// A safeword is never one, whatever else the sentence says.
func isAnotherRequest(text string) bool {
	if isStop(text) {
		return false
	}
	words := safewordFields(text)
	if len(words) == 0 {
		return false
	}
	joined := " " + strings.Join(words, " ") + " "
	for _, w := range anotherWords {
		if strings.Contains(joined, w) {
			return true
		}
	}
	return false
}

// effectiveTargetLocked is how many orgasms the session is working toward:
// the number the goal named, plus one for each time the user has asked for
// another after reaching it. Caller holds s.mu.
func (s *Session) effectiveTargetLocked() int {
	// Only the user's own words carry a count. See goalFromUser.
	if !s.goalFromUser {
		return 0
	}
	base := goalClimaxTarget(s.Goal)
	if base <= 0 {
		return 0
	}
	return base + s.extraOrgasms
}

// noteAnotherRequestLocked raises the target by one when the user asks for
// another AFTER the goal has been met, and sends the session back to the
// planner to build the arc for it. Caller holds s.mu.
//
// THE GATE IS LIFTED BY THE USER, NEVER BY THE MACHINE TALKING ITSELF ROUND.
// The number they named is the number they agreed to; another one is a new
// decision, and it is theirs. Raising the target here is what reopens
// execCapped, and needReplan is what makes the planner lay out how to get
// there rather than the Operator simply carrying on.
//
// While the goal is still SHORT this does nothing: "don't stop" during the
// first one is encouragement, not a request for a third. So each ask is
// worth exactly one more, never an open licence.
func (s *Session) noteAnotherRequestLocked(text string) {
	if s.done || s.planning {
		return
	}
	if !s.goalMetLocked() {
		return
	}
	if !isAnotherRequest(text) {
		return
	}
	s.extraOrgasms++
	s.needReplan = true
	log.Printf("session %s: user asked for another after meeting their goal — target now %d, replanning",
		s.ID, s.effectiveTargetLocked())
}

// isStimulation reports whether an action drives the body rather than
// talking to it or bringing it down.
//
// Setting the level to ZERO is not stimulation: windDown uses it, and a gate
// that blocked it would pin the machine at whatever the last climax step
// set. Nor is end_session, which is the vent.
func isStimulation(a Action) bool {
	switch a.Type {
	case ActionPulse, ActionTens:
		return true
	case ActionSetIntensity:
		return num(a.Params, "level") > 0
	default:
		return false
	}
}

// restGate reports why stimulation is refused for run length, or "" to let
// it through. When the draw has run too long it starts the rest HERE: it
// brings the level down through the executor and records that, because a
// gate that only refuses the next action leaves the offending run drawing.
//
// Called WITHOUT s.mu.
func (s *Session) restGate() string {
	now := time.Now()

	s.mu.Lock()
	if now.Before(s.restUntil) {
		left := s.restUntil.Sub(now).Round(time.Second)
		s.mu.Unlock()
		return fmt.Sprintf("refused: resting for another %s after a long continuous draw", left)
	}
	s.mu.Unlock()

	run := s.duty.Continuous(now)
	if run.Seconds() < maxContinuousSec {
		return ""
	}

	s.mu.Lock()
	s.restUntil = now.Add(time.Duration(minRestSec) * time.Second)
	s.mu.Unlock()

	// Put it down, and record that we did: the run has to actually end.
	down := Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.0}}
	s.recordDuty(down)
	_ = s.exec.Execute(down)

	log.Printf("session %s: continuous draw reached %s — resting %.0fs",
		s.ID, run.Round(time.Second), minRestSec)
	return fmt.Sprintf("refused: %s of continuous draw; resting %.0fs", run.Round(time.Second), minRestSec)
}

// notePlanningTurnLocked records one planning exchange and ends the stage
// once there have been enough of them. Caller holds s.mu.
//
// A session the user has already stopped is left alone: the cap exists to
// get things started, never to restart them.
func (s *Session) notePlanningTurnLocked() {
	if !s.planning || s.done {
		return
	}
	s.planningTurns++
	if s.planningTurns < maxPlanningTurns {
		return
	}
	s.planning = false
	s.needReplan = false
	s.turnsSincePlan = 0
	s.startedAt = time.Now()
	log.Printf("session %s: %d planning exchanges — beginning with the arc as it stands",
		s.ID, s.planningTurns)
}

// Pause holds the machine at rest without ending the session.
//
// THE PAGE THIS MACHINE IS PLAYED ON HAD NO PAUSE AND NO STOP BUTTON, only
// "Start session" and "Send", and the only way to halt it was to type the
// word "stop" into the chat box, mid-session.
//
// Pausing DRIVES THE LEVEL DOWN IMMEDIATELY rather than only refusing the
// next action. Between turns nothing new is requested, so a pause that
// merely refused would leave whatever is standing to keep standing until
// the Operator happened to speak again.
func (s *Session) Pause() {
	s.mu.Lock()
	if s.done || s.paused {
		s.mu.Unlock()
		return
	}
	s.paused = true
	id := s.ID
	s.mu.Unlock()

	// Down first, bookkeeping second.
	down := Action{Type: ActionSetIntensity, Params: map[string]interface{}{"level": 0.0}}
	s.recordDuty(down)
	_ = s.exec.Execute(down)
	log.Printf("session %s: paused — intensity returned to 0", id)
}

// Resume lets the session run again. A session that has been stopped stays
// stopped: resume is for a pause, never a way back from the safeword.
func (s *Session) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done {
		return
	}
	if s.paused {
		s.paused = false
		log.Printf("session %s: resumed", s.ID)
	}
}

// Paused reports whether the session is holding at rest.
func (s *Session) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

// Peak is the highest level this session has commanded.
func (s *Session) Peak() float64 { return s.duty.Peak() }

// CurrentLevel is the level standing now, for the console to display.
func (s *Session) CurrentLevel() float64 {
	return s.duty.CurrentLevel()
}

// Stop ends the session and leaves the machine in its safe state.
//
// This is the STOP button. It acts on the session directly and takes no
// model round trip, so it works while a turn is in flight and while the LLM
// is unreachable — the console's only previous way to halt was to type the
// word "stop" into the chat box and wait for the model to notice it.
//
// safeword is false: pressing a button is not tapping out, and a game that
// can be lost by tapping out must not record a loss for using the controls.
func (s *Session) Stop(reason string) Turn { return s.stopNow(reason, false) }

// noteOperatorEndReasonLocked records how a session the Operator ended
// should be filed. Caller holds s.mu.
//
// A reason already on the record wins: a safeword that also produced an
// end_session is still a safeword, and a distress stop is still distress.
func (s *Session) noteOperatorEndReasonLocked() {
	if s.endReason != "" {
		return
	}
	if s.outcome == "lost" {
		s.noteEndLocked(EndLost, "")
		return
	}
	s.noteEndLocked(EndFinished, "")
}

// noteOperatorEndLocked is the same decision, taking the lock itself, for
// tests and for any caller outside the send path.
func (s *Session) noteOperatorEndLocked() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done = true
	s.noteOperatorEndReasonLocked()
}

// gripFailureReason is the stop reason the anti-detachment backstop uses.
const gripFailureReason = "grip failure"

// ShellTripped is the anti-detachment backstop firing: the shell's seal was
// failing while the insert was engaged. It vents and ends the session.
//
// WHY A TRIP ENDS THE SESSION rather than handing the shell back and
// carrying on. Morris decided this, and the reason is that a trip is not a
// scene beat. It means the cup was coming off a body with a 4 mm insert
// undercut hooked into it, and an Operator narrating through that is worse
// than a session that stops and gets restarted. The alternative — vent, tell
// the Operator, continue — survives a one-off sensor spike, at the cost of
// letting a real grip failure be improvised around.
//
// A SESSION ALREADY OVER IS LEFT ALONE. A second trip must not re-run a stop
// whose lines may be gone, and a safeword that already ended the session
// keeps the record: the user's own stop outranks a machine fault, because
// the history page is the only place anyone later reads what happened.
func (s *Session) ShellTripped() Turn {
	if s.Done() {
		return Turn{Role: "machine", Text: "already stopped", At: time.Now()}
	}
	log.Printf("session %s: shell grip failure, stopping and venting", s.ID)
	return s.stopNow(gripFailureReason, false)
}
