package knowledge

import "testing"

// EndSession DID NOTHING AND REPORTED SUCCESS.
//
//	func (kg *KnowledgeGraph) EndSession(sessionID string) error {
//		// Could add end timestamp or other cleanup
//		// For now, just a placeholder
//		return nil
//	}
//
// Every caller got a nil error and believed the session was closed. A graph
// of sessions that never end cannot answer how long anything took, and a
// session is the unit every other node hangs off.
func TestEndingASessionRecordsThatItEnded(t *testing.T) {
	kg := newTestGraph(t)

	if err := kg.StartSession("s-1", "u-1", nil); err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	if err := kg.EndSession("s-1"); err != nil {
		t.Fatalf("EndSession: %v", err)
	}

	n, ok := kg.GetNode("s-1")
	if !ok {
		t.Fatal("the session node is gone")
	}
	if _, ended := n.Data["endedAt"]; !ended {
		t.Errorf("the session carries no end time after EndSession: %v", n.Data)
	}
}

// AND A SESSION THAT DOES NOT EXIST IS AN ERROR, not a silent success. The
// old body returned nil for every id, including ones never started.
func TestEndingAnUnknownSessionIsAnError(t *testing.T) {
	kg := newTestGraph(t)

	if err := kg.EndSession("never-started"); err == nil {
		t.Error("ending a session that was never started reported success")
	}
}
