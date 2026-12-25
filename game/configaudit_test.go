package game

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// deadConfigFields are the GameConfig fields that nothing in production
// code reads, as audited on 2026-12-24.
//
// The audit happened because toLower was found returning "" — silently
// disabling every preset — and EnableRules was found declared, set by all
// seven presets, and read by nothing. These are the rest of the same class.
//
// This list is a ratchet. Wire a field up and you must delete its entry
// here; the test below fails either way round, so the inventory cannot
// quietly drift back out of date.
//
// OrgasmPenalty came off it on 2026-12-24: the ratchet caught the three new
// reads and failed until the entry went, which is the whole point of it.
var deadConfigFields = map[string]string{
	// Emptied on 2026-12-25. Nine fields went rather than being marked:
	// CountdownFrom, TargetTimeMs, StrictMode, PermissiveMode, PatternSet,
	// PatternDifficulty, CustomSettings, SensitivityMultiplier and
	// ConsequenceStyle. None had a consumer that could exist without
	// inventing the feature behind it, no client sent any of them, and a
	// field that looks configurable and is not had already cost two bugs.
	//
	// The ratchet stays: add a GameConfig field nothing reads and it belongs
	// here, marked where it is declared, until something reads it.
}

// writeOnlyConfigFields accumulate but are never applied: the only code
// touching them multiplies them, and nothing reads the product.
var writeOnlyConfigFields = map[string]string{
	// Emptied on 2026-12-25. IntensityMultiplier is read now: the
	// consequence path in cmd/server softens by it, which is the one place a
	// game's config reaches the pump. SensitivityMultiplier was deleted —
	// there is no arousal input wired for it to scale.
}

// EVERY DEAD FIELD MUST SAY SO WHERE SOMEONE SETTING IT WILL LOOK.
//
// A field that looks configurable and is not cost two bugs today. The fix
// that scales is for the declaration itself to admit it.
func TestEveryDeadConfigFieldIsMarkedInTheStruct(t *testing.T) {
	block := gameConfigBlock(t, readGameDirectorSource(t))

	check := func(field, why, marker string) {
		t.Helper()
		note, ok := commentAbove(block, field)
		if !ok {
			t.Errorf("%s is listed (%s) but is not a GameConfig field any more — delete its entry", field, why)
			return
		}
		if !strings.Contains(note, marker) {
			t.Errorf("%s (%s) is not marked %s where it is declared", field, why, marker)
		}
	}
	for field, why := range deadConfigFields {
		check(field, why, "NOT READ")
	}
	for field, why := range writeOnlyConfigFields {
		check(field, why, "WRITE-ONLY")
	}
}

// commentAbove returns the comment lines immediately preceding a field's
// DECLARATION — not the first time its name appears, which may be inside
// that very comment.
func commentAbove(block, field string) (string, bool) {
	lines := strings.Split(block, "\n")
	decl := regexp.MustCompile(`^\t` + field + `\s`)

	for i, line := range lines {
		if !decl.MatchString(line) {
			continue
		}
		var note []string
		for j := i - 1; j >= 0; j-- {
			trimmed := strings.TrimSpace(lines[j])
			if !strings.HasPrefix(trimmed, "//") {
				break
			}
			note = append([]string{trimmed}, note...)
		}
		return strings.Join(note, "\n"), true
	}
	return "", false
}

// THE RATCHET. A field in the dead list that something now reads must be
// taken off the list — otherwise the list stops meaning anything and the
// next EnableRules hides inside it.
func TestTheDeadConfigInventoryIsCurrent(t *testing.T) {
	for field := range deadConfigFields {
		if n := productionReads(t, field); n > 0 {
			t.Errorf("%s is listed dead but has %d production read(s) now — wire it off the list",
				field, n)
		}
	}
}

// And no GameConfig field may be left unclassified: either something reads
// it, or it is on one of the two lists. This is what catches a NEW field
// added and never wired.
func TestEveryGameConfigFieldIsAccountedFor(t *testing.T) {
	typ := reflect.TypeOf(GameConfig{})
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		if deadConfigFields[name] != "" || writeOnlyConfigFields[name] != "" {
			continue
		}
		if productionReads(t, name) == 0 {
			t.Errorf("GameConfig.%s is read by nothing and is on neither list: wire it or list it",
				name)
		}
	}
}

// productionReads counts non-assignment, non-test references to .Field
// across the repository.
func productionReads(t *testing.T, field string) int {
	t.Helper()
	ref := regexp.MustCompile(`\.` + field + `([^A-Za-z0-9_=]|$)`)
	assign := regexp.MustCompile(`\.` + field + `\s*=[^=]`)
	decl := regexp.MustCompile(`^\s*` + field + `\s`)

	var n int
	root := repoRoot(t)
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, line := range strings.Split(string(b), "\n") {
			if decl.MatchString(line) || assign.MatchString(line) {
				continue
			}
			if ref.MatchString(line) {
				n++
			}
		}
		return nil
	})
	return n
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd) // game/ -> repo root
}

func readGameDirectorSource(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("gamedirector.go")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func gameConfigBlock(t *testing.T, src string) string {
	t.Helper()
	start := strings.Index(src, "type GameConfig struct {")
	if start < 0 {
		t.Fatal("GameConfig struct not found")
	}
	end := strings.Index(src[start:], "\n}")
	if end < 0 {
		t.Fatal("GameConfig struct has no end")
	}
	return src[start : start+end]
}
