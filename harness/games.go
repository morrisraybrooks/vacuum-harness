package harness

import "strings"

// Game is a structured session the harness can run: a goal with rules, an
// intensity ceiling, and win/lose conditions. The three agents consume it as
// natural-language guidance plus a few numeric knobs — the Planner clamps to
// IntensityCeiling, the Operator enforces Rules, the Monitor judges Win/Lose.
//
// These bridge the existing game types in the game package (edge_training,
// denial, endurance, ...) into the LLM harness.
type Game struct {
	Key              string   `json:"key"`
	Title            string   `json:"title"`
	Blurb            string   `json:"blurb"`             // one line for the picker
	Objective        string   `json:"objective"`         // what the session is trying to do
	Rules            []string `json:"rules"`             // rules the operator must enforce
	IntensityCeiling float64  `json:"intensity_ceiling"` // hard 0..1 cap for this game
	Minutes          int      `json:"minutes"`           // rough length
	Win              string   `json:"win"`               // how the player wins
	Lose             string   `json:"lose"`              // how the player loses

	// Scoring knobs for the local win/lose rules (see session progress).
	TargetEdges int  `json:"target_edges"` // edges needed to win (0 = not edge-counted)
	OrgasmLoses bool `json:"orgasm_loses"` // an orgasm ends the game as a loss
	TimedWin    bool `json:"timed_win"`    // lasting Minutes wins (endurance)

	// RewardChance is the odds, from 0 to 1, that WINNING this game ends in
	// release rather than simply ending.
	//
	// Without it every withholding game paid the same prize for winning:
	// the machine switched off. Twenty minutes of held control bought a
	// vent, while the thing the player actually wanted was scored as the
	// LOSS. The good outcome was only reachable by failing.
	//
	// It is deliberately never 1.0. A certain reward is just a slower
	// orgasm, and the denial stops meaning anything; at these odds winning
	// is worth something and still not safe. Games whose point IS the
	// spoiled or commanded finish (ruination, orgasm control) stay at 0.
	RewardChance float64 `json:"reward_chance"`

	// PenaltySeconds is how long post-orgasm overstimulation runs when the
	// player LOSES this game. Zero means the loss carries no consequence.
	//
	// Losing had the same problem winning did, inverted: a loss stopped the
	// session exactly like a win, so coming early ended the game and shut
	// the machine off — the very thing the player wanted. Losing paid better
	// than winning.
	//
	// NEVER set this on a game whose lose condition can be a safeword or a
	// tap-out (endurance). A penalty attached to that punishes the safeword
	// itself, and a safeword that costs something is not a safeword.
	PenaltySeconds int `json:"penalty_seconds"`
}

// Games is the built-in catalog, in picker order. "free" is open play.
var Games = []Game{
	{
		Key:              "free",
		Title:            "Free Play",
		Blurb:            "No rules. Just set a goal and play.",
		Objective:        "Follow the user's own goal with no fixed win or lose condition.",
		Rules:            []string{"Follow the user's lead and stated goal."},
		IntensityCeiling: 1.0,
		Minutes:          0,
		Win:              "There is no win condition; the user ends when they like.",
		Lose:             "There is no lose condition.",
	},
	{
		Key:       "edge_training",
		Title:     "Edge Training",
		Blurb:     "Ride the edge again and again. Never tip over.",
		Objective: "Bring the player to the brink of orgasm repeatedly and back off, building edges without letting them finish.",
		Rules: []string{
			"Build toward the edge, then ease off before orgasm.",
			"Count each edge out loud to the player.",
			"The player must not be allowed to orgasm.",
			"Praise control; tease any begging.",
		},
		IntensityCeiling: 0.7,
		Minutes:          20,
		Win:              "The player reaches the target number of edges (aim for ~10) without orgasm.",
		Lose:             "The player orgasms — the game ends immediately.",
		TargetEdges:      10,
		OrgasmLoses:      true,
		RewardChance:     0.5,
		PenaltySeconds:   30,
	},
	{
		Key:       "denial",
		Title:     "Denial",
		Blurb:     "Kept right on the knife's edge, and denied.",
		Objective: "Keep the player highly aroused for a long stretch while firmly denying release.",
		Rules: []string{
			"Keep arousal high but never give release.",
			"Stay gentle and relentless; low ceiling, long duration.",
			"Reset the mood if the player gets too close to the edge.",
			"Make the denial the point — tease it constantly.",
		},
		IntensityCeiling: 0.5,
		Minutes:          30,
		Win:              "The player endures the full session still denied.",
		Lose:             "The player orgasms, which ends the game as a loss.",
		OrgasmLoses:      true,
		TimedWin:         true,
		RewardChance:     0.25,
		PenaltySeconds:   45,
	},
	{
		Key:       "orgasm_control",
		Title:     "Orgasm Control",
		Blurb:     "You finish only when, and exactly how, you're told.",
		Objective: "Control the player's orgasm precisely — command when they may and may not finish.",
		Rules: []string{
			"The player may only orgasm on an explicit command from you.",
			"Give clear permission or denial before any release.",
			"Build deliberately toward the permitted moment.",
			"An unpermitted orgasm is a failure.",
		},
		IntensityCeiling: 0.85,
		Minutes:          20,
		Win:              "The player orgasms only on command, exactly as instructed.",
		Lose:             "The player orgasms without permission.",
		PenaltySeconds:   30,
	},
	{
		Key:       "endurance",
		Title:     "Endurance",
		Blurb:     "How long can you take it?",
		Objective: "Sustain steady, demanding stimulation for as long as possible and see how long the player lasts.",
		Rules: []string{
			"Hold a steady, demanding intensity — no long breaks.",
			"Push the player's stamina; mark the minutes as they pass.",
			"Encourage them to hold on and keep going.",
		},
		IntensityCeiling: 0.6,
		Minutes:          30,
		Win:              "The player lasts the full duration.",
		Lose:             "The player taps out or uses a safeword.",
		TimedWin:         true,
		RewardChance:     0.6,
	},
	{
		Key:       "ruination",
		Title:     "Ruination",
		Blurb:     "Taken right to the edge — then ruined.",
		Objective: "Build the player all the way to the point of no return, then stop abruptly so the orgasm is ruined rather than satisfying.",
		Rules: []string{
			"Build fully to the edge of orgasm.",
			"At the very last instant, stop all stimulation to ruin it.",
			"Deny the satisfying finish; savor the frustration.",
		},
		IntensityCeiling: 1.0,
		Minutes:          15,
		Win:              "You successfully ruin the orgasm — built to the edge, then cut off.",
		Lose:             "The player gets a full, satisfying orgasm (you let it complete).",
		PenaltySeconds:   20,
	},
}

// GameByKey returns the game with that key, and whether it was found.
func GameByKey(key string) (Game, bool) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, g := range Games {
		if g.Key == key {
			return g, true
		}
	}
	return Game{}, false
}
