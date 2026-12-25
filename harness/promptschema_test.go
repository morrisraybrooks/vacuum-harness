package harness

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// THE PROMPT TAUGHT THE MODEL TO WRITE INVALID JSON.
//
// Both planner prompts used to print the schema with the enum and the
// ranges sitting in the VALUE positions:
//
//	{"phase":"warmup|tease|build|edge|climax|cooldown","target_intensity":0.0-1.0,...}
//
// and the model answered in kind — "target_intensity":0.0-1.00, which is not
// a number — so the object would not parse. A JSON example has to be a valid
// JSON object, because the model copies it literally.
//
// This reads the prompts the planner actually sends.
func TestThePlannerPromptsShowValidJSONExamples(t *testing.T) {
	src, err := os.ReadFile("agents.go")
	if err != nil {
		t.Fatalf("reading agents.go: %v", err)
	}
	prompts := map[string]string{"agents.go": string(src)}

	// A value position holding a pipe-separated list or a numeric range.
	badEnum := regexp.MustCompile(`"\s*:\s*"[a-z]+\|[a-z|]+"`)
	badRange := regexp.MustCompile(`"\s*:\s*[0-9]+\.[0-9]+\s*-\s*[0-9]`)
	badIntRange := regexp.MustCompile(`"\s*:\s*[0-9]+\s*-\s*[0-9]+\s*[,}]`)

	for name, p := range prompts {
		// Only inspect the JSON example lines, not the prose that explains
		// the allowed values (which legitimately names them).
		for _, line := range strings.Split(p, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "{") {
				continue
			}
			if m := badEnum.FindString(line); m != "" {
				t.Errorf("%s: JSON example has a pipe-separated enum in a value position (%s)\n%s", name, m, line)
			}
			if m := badRange.FindString(line); m != "" {
				t.Errorf("%s: JSON example has a numeric range in a value position (%s)\n%s", name, m, line)
			}
			if m := badIntRange.FindString(line); m != "" {
				t.Errorf("%s: JSON example has an integer range in a value position (%s)\n%s", name, m, line)
			}
		}
	}
}

// And the allowed phases must still be stated somewhere, or the model has
// no way to know them.
func TestThePlannerPromptsStillNameThePhases(t *testing.T) {
	src, err := os.ReadFile("agents.go")
	if err != nil {
		t.Fatalf("reading agents.go: %v", err)
	}
	for name, p := range map[string]string{"agents.go": string(src)} {
		if !strings.Contains(p, plannerPhases) {
			t.Errorf("%s prompt no longer names the allowed phases", name)
		}
		if !strings.Contains(p, "climax") {
			t.Errorf("%s prompt does not mention climax", name)
		}
	}
}
