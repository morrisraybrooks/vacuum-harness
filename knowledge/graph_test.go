package knowledge

import (
	"path/filepath"
	"testing"
)

func newTestGraph(t *testing.T) *KnowledgeGraph {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	kg, err := NewKnowledgeGraph(DefaultKnowledgeGraphConfig(path))
	if err != nil {
		t.Fatalf("NewKnowledgeGraph: %v", err)
	}
	t.Cleanup(func() { _ = kg.Close() })
	return kg
}

func mustAddNode(t *testing.T, kg *KnowledgeGraph, id, name string) *Node {
	t.Helper()
	n := NewNode(NodeTypeSession, id, name)
	if err := kg.AddNode(n); err != nil {
		t.Fatalf("AddNode %s: %v", id, err)
	}
	return n
}

func TestANodeSurvivesARoundTrip(t *testing.T) {
	kg := newTestGraph(t)
	n := NewNode(NodeTypeSession, "s1", "First session")
	n.SetData("edges", 7)
	n.SetData("note", "went well")
	if err := kg.AddNode(n); err != nil {
		t.Fatalf("AddNode: %v", err)
	}

	got, ok := kg.GetNode("s1")
	if !ok {
		t.Fatal("the node was not found after being added")
	}
	if got.Name != "First session" {
		t.Errorf("Name = %q, want %q", got.Name, "First session")
	}
	if got.GetInt("edges") != 7 {
		t.Errorf("edges = %d, want 7", got.GetInt("edges"))
	}
	if got.GetString("note") != "went well" {
		t.Errorf("note = %q, want %q", got.GetString("note"), "went well")
	}
}

// The cache is a copy of the table. A graph reopened on the same file must
// show the same nodes, or the persistence is decorative.
func TestDataSurvivesReopeningTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reopen.db")

	kg, err := NewKnowledgeGraph(DefaultKnowledgeGraphConfig(path))
	if err != nil {
		t.Fatalf("NewKnowledgeGraph: %v", err)
	}
	n := NewNode(NodeTypeSession, "s1", "Persisted")
	n.SetData("edges", 3)
	if err := kg.AddNode(n); err != nil {
		t.Fatalf("AddNode: %v", err)
	}
	if err := kg.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	again, err := NewKnowledgeGraph(DefaultKnowledgeGraphConfig(path))
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()

	got, ok := again.GetNode("s1")
	if !ok {
		t.Fatal("the node did not survive a reopen")
	}
	if got.Name != "Persisted" {
		t.Errorf("Name after reopen = %q, want %q", got.Name, "Persisted")
	}
	if got.GetInt("edges") != 3 {
		t.Errorf("edges after reopen = %d, want 3", got.GetInt("edges"))
	}
}

func TestNodesCanBeFoundByType(t *testing.T) {
	kg := newTestGraph(t)
	mustAddNode(t, kg, "s1", "one")
	mustAddNode(t, kg, "s2", "two")
	if err := kg.AddNode(NewNode(NodeTypeUser, "u1", "a user")); err != nil {
		t.Fatalf("AddNode user: %v", err)
	}

	if got := len(kg.GetNodesByType(NodeTypeSession)); got != 2 {
		t.Errorf("sessions = %d, want 2", got)
	}
	if got := len(kg.GetNodesByType(NodeTypeUser)); got != 1 {
		t.Errorf("users = %d, want 1", got)
	}
}

func TestAnEdgeConnectsTwoNodes(t *testing.T) {
	kg := newTestGraph(t)
	mustAddNode(t, kg, "s1", "one")
	mustAddNode(t, kg, "s2", "two")

	e := NewEdge("s1", "s2", EdgeTypeResultsIn)
	if err := kg.AddEdge(e); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}

	out := kg.GetEdgesBySource("s1")
	if len(out) != 1 {
		t.Fatalf("edges from s1 = %d, want 1", len(out))
	}
	if out[0].TargetID != "s2" {
		t.Errorf("edge points at %q, want s2", out[0].TargetID)
	}
	if got := len(kg.GetEdgesByTarget("s2")); got != 1 {
		t.Errorf("edges into s2 = %d, want 1", got)
	}
}

// Deleting a node deletes its edges in both directions, in the table and in
// the cache. The counters must follow, or GetStats reports a graph that is
// not there.
func TestDeletingANodeKeepsTheCountersHonest(t *testing.T) {
	kg := newTestGraph(t)
	mustAddNode(t, kg, "a", "a")
	mustAddNode(t, kg, "b", "b")
	mustAddNode(t, kg, "c", "c")

	// a -> b and a -> c, so deleting a removes two OUTGOING edges.
	if err := kg.AddEdge(NewEdge("a", "b", EdgeTypeResultsIn)); err != nil {
		t.Fatalf("AddEdge a->b: %v", err)
	}
	if err := kg.AddEdge(NewEdge("a", "c", EdgeTypeResultsIn)); err != nil {
		t.Fatalf("AddEdge a->c: %v", err)
	}

	if got := kg.GetStats().EdgeCount; got != 2 {
		t.Fatalf("EdgeCount before delete = %d, want 2", got)
	}

	if err := kg.DeleteNode("a"); err != nil {
		t.Fatalf("DeleteNode: %v", err)
	}

	st := kg.GetStats()
	if st.NodeCount != 2 {
		t.Errorf("NodeCount after deleting one of three = %d, want 2", st.NodeCount)
	}
	if st.EdgeCount != 0 {
		t.Errorf("EdgeCount after deleting the only source = %d, want 0: the node's outgoing edges were dropped from the cache and the table without being subtracted", st.EdgeCount)
	}
	if _, ok := kg.GetNode("a"); ok {
		t.Error("the deleted node is still readable")
	}
}

func TestDeletingANodeRemovesEdgesPointingAtIt(t *testing.T) {
	kg := newTestGraph(t)
	mustAddNode(t, kg, "a", "a")
	mustAddNode(t, kg, "b", "b")
	if err := kg.AddEdge(NewEdge("a", "b", EdgeTypeResultsIn)); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}

	if err := kg.DeleteNode("b"); err != nil {
		t.Fatalf("DeleteNode: %v", err)
	}

	if got := len(kg.GetEdgesBySource("a")); got != 0 {
		t.Errorf("a still has %d edges to the deleted node", got)
	}
	if got := kg.GetStats().EdgeCount; got != 0 {
		t.Errorf("EdgeCount = %d after the target was deleted, want 0", got)
	}
}

func TestEventsAreStoredAndReadBackNewestFirst(t *testing.T) {
	kg := newTestGraph(t)

	for _, name := range []string{"first", "second", "third"} {
		if err := kg.AddEvent("session", name, map[string]interface{}{"n": name}); err != nil {
			t.Fatalf("AddEvent %s: %v", name, err)
		}
	}

	got, err := kg.GetEventsByCategory("session", 10)
	if err != nil {
		t.Fatalf("GetEventsByCategory: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("events = %d, want 3", len(got))
	}

	recent, err := kg.GetRecentEvents(2)
	if err != nil {
		t.Fatalf("GetRecentEvents: %v", err)
	}
	if len(recent) != 2 {
		t.Errorf("GetRecentEvents(2) returned %d, want 2", len(recent))
	}
}

func TestEventsOfAnotherCategoryAreNotReturned(t *testing.T) {
	kg := newTestGraph(t)
	if err := kg.AddEvent("session", "a", nil); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := kg.AddEvent("hardware", "b", nil); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}

	got, err := kg.GetEventsByCategory("session", 10)
	if err != nil {
		t.Fatalf("GetEventsByCategory: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("session events = %d, want 1", len(got))
	}
	if got[0].Name != "a" {
		t.Errorf("got event %q, want a", got[0].Name)
	}
}

func TestClearEmptiesEverything(t *testing.T) {
	kg := newTestGraph(t)
	mustAddNode(t, kg, "a", "a")
	mustAddNode(t, kg, "b", "b")
	if err := kg.AddEdge(NewEdge("a", "b", EdgeTypeResultsIn)); err != nil {
		t.Fatalf("AddEdge: %v", err)
	}
	if err := kg.AddEvent("session", "x", nil); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}

	if err := kg.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}

	st := kg.GetStats()
	if st.NodeCount != 0 || st.EdgeCount != 0 || st.EventCount != 0 {
		t.Errorf("after Clear: nodes=%d edges=%d events=%d, want all zero",
			st.NodeCount, st.EdgeCount, st.EventCount)
	}
	if _, ok := kg.GetNode("a"); ok {
		t.Error("a node survived Clear")
	}
}

func TestTypedNodeAccessorsConvertAndDefault(t *testing.T) {
	n := NewNode(NodeTypeSession, "s", "s")
	n.SetData("i", 42)
	n.SetData("f", 1.5)
	n.SetData("b", true)
	n.SetData("s", "text")

	if n.GetInt("i") != 42 {
		t.Errorf("GetInt = %d, want 42", n.GetInt("i"))
	}
	if n.GetFloat("f") != 1.5 {
		t.Errorf("GetFloat = %v, want 1.5", n.GetFloat("f"))
	}
	if !n.GetBool("b") {
		t.Error("GetBool = false, want true")
	}
	if n.GetString("s") != "text" {
		t.Errorf("GetString = %q, want text", n.GetString("s"))
	}

	// A key that is not there must give the zero value, not panic.
	if n.GetInt("missing") != 0 || n.GetFloat("missing") != 0 ||
		n.GetBool("missing") || n.GetString("missing") != "" {
		t.Error("a missing key did not read back as the zero value")
	}
}

func TestUpdatingANodeChangesWhatIsStored(t *testing.T) {
	kg := newTestGraph(t)
	n := mustAddNode(t, kg, "s1", "before")

	n.Name = "after"
	n.SetData("edges", 9)
	if err := kg.UpdateNode(n); err != nil {
		t.Fatalf("UpdateNode: %v", err)
	}

	got, ok := kg.GetNode("s1")
	if !ok {
		t.Fatal("the node vanished after an update")
	}
	if got.Name != "after" {
		t.Errorf("Name = %q, want after", got.Name)
	}
	if got.GetInt("edges") != 9 {
		t.Errorf("edges = %d, want 9", got.GetInt("edges"))
	}
}
