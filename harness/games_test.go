package harness

import "testing"

func TestGameByKey(t *testing.T) {
	g, ok := GameByKey("edge_training")
	if !ok || g.Title == "" || g.IntensityCeiling <= 0 || g.IntensityCeiling > 1 {
		t.Fatalf("edge_training lookup bad: %+v ok=%v", g, ok)
	}
	if _, ok := GameByKey("nope"); ok {
		t.Fatal("unknown key should not resolve")
	}
}

func TestCatalogSane(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range Games {
		if g.Key == "" || seen[g.Key] {
			t.Fatalf("bad or duplicate key %q", g.Key)
		}
		seen[g.Key] = true
		if g.IntensityCeiling < 0 || g.IntensityCeiling > 1 {
			t.Fatalf("%s ceiling out of range: %v", g.Key, g.IntensityCeiling)
		}
		if len(g.Rules) == 0 {
			t.Fatalf("%s has no rules", g.Key)
		}
	}
	if !seen["free"] {
		t.Fatal("catalog must include free play")
	}
}
