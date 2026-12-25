// Package knowledge provides the knowledge graph for persistent storage
package knowledge

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	// PURE GO, DELIBERATELY. github.com/mattn/go-sqlite3 requires cgo, and a
	// binary cross-compiled for the Pi defaults to CGO_ENABLED=0 — the
	// Makefile's arm64 target does not set it — so it linked clean and then
	// failed at runtime with "requires cgo to work. This is a stub",
	// remembering nothing while looking perfect. modernc.org/sqlite needs no
	// cgo and no cross toolchain, so the same source builds a working store
	// for any target. See TestTheStoreWorksWithoutCgo.
	_ "modernc.org/sqlite"
)

// =============================================================================
// Node and Edge Types
// =============================================================================

// NodeType represents the type of a node in the graph
type NodeType string

const (
	NodeTypeUser        NodeType = "user"
	NodeTypeSession     NodeType = "session"
	NodeTypeGame        NodeType = "game"
	NodeTypeAgent       NodeType = "agent"
	NodeTypeEvent       NodeType = "event"
	NodeTypeAchievement NodeType = "achievement"
	NodeTypePattern     NodeType = "pattern"
	NodeTypeContent     NodeType = "content"
	NodeTypeSensor      NodeType = "sensor"
	NodeTypeMotion      NodeType = "motion"
	NodeTypeFluid       NodeType = "fluid"
	NodeTypeDialogue    NodeType = "dialogue"
	NodeTypeUnknown     NodeType = "unknown"
)

// EdgeType represents the type of an edge in the graph
type EdgeType string

const (
	EdgeTypeHas       EdgeType = "has"
	EdgeTypePlays     EdgeType = "plays"
	EdgeTypeTriggers  EdgeType = "triggers"
	EdgeTypeCauses    EdgeType = "causes"
	EdgeTypeUnlocks   EdgeType = "unlocks"
	EdgeTypeDetects   EdgeType = "detects"
	EdgeTypeResultsIn EdgeType = "results_in"
	EdgeTypePartOf    EdgeType = "part_of"
	EdgeTypeFollows   EdgeType = "follows"
	EdgeTypeRelatedTo EdgeType = "related_to"
	EdgeTypeUnknown   EdgeType = "unknown"
)

// =============================================================================
// Node Structure
// =============================================================================

// Node represents an entity in the knowledge graph
type Node struct {
	ID        string                 `json:"id"`
	Type      NodeType               `json:"type"`
	Name      string                 `json:"name,omitempty"`
	Data      map[string]interface{} `json:"data,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
	UpdatedAt time.Time              `json:"updatedAt"`
	SessionID string                 `json:"sessionId,omitempty"`
	GameID    string                 `json:"gameId,omitempty"`
	UserID    string                 `json:"userId,omitempty"`
}

// NewNode creates a new node
func NewNode(nodeType NodeType, id, name string) *Node {
	return &Node{
		ID:        id,
		Type:      nodeType,
		Name:      name,
		Data:      make(map[string]interface{}),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// SetData sets a data value
func (n *Node) SetData(key string, value interface{}) {
	if n.Data == nil {
		n.Data = make(map[string]interface{})
	}
	n.Data[key] = value
	n.UpdatedAt = time.Now()
}

// GetData gets a data value
func (n *Node) GetData(key string) (interface{}, bool) {
	val, ok := n.Data[key]
	return val, ok
}

// GetString gets a string data value
func (n *Node) GetString(key string) string {
	if val, ok := n.GetData(key); ok {
		if s, ok := val.(string); ok {
			return s
		}
	}
	return ""
}

// GetInt gets an int data value
func (n *Node) GetInt(key string) int {
	if val, ok := n.GetData(key); ok {
		switch v := val.(type) {
		case int:
			return v
		case int64:
			return int(v)
		case float64:
			return int(v)
		case json.Number:
			i, _ := v.Int64()
			return int(i)
		}
	}
	return 0
}

// GetFloat gets a float data value
func (n *Node) GetFloat(key string) float64 {
	if val, ok := n.GetData(key); ok {
		switch v := val.(type) {
		case float64:
			return v
		case float32:
			return float64(v)
		case int:
			return float64(v)
		case int64:
			return float64(v)
		case json.Number:
			f, _ := v.Float64()
			return f
		}
	}
	return 0.0
}

// GetBool gets a bool data value
func (n *Node) GetBool(key string) bool {
	if val, ok := n.GetData(key); ok {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return false
}

// =============================================================================
// Edge Structure
// =============================================================================

// Edge represents a relationship between two nodes
type Edge struct {
	ID        string                 `json:"id"`
	SourceID  string                 `json:"sourceId"`
	TargetID  string                 `json:"targetId"`
	Type      EdgeType               `json:"type"`
	Data      map[string]interface{} `json:"data,omitempty"`
	Weight    float64                `json:"weight"`
	CreatedAt time.Time              `json:"createdAt"`
}

// NewEdge creates a new edge
func NewEdge(sourceID, targetID string, edgeType EdgeType) *Edge {
	return &Edge{
		ID:        fmt.Sprintf("%s-%s-%s", sourceID, edgeType, targetID),
		SourceID:  sourceID,
		TargetID:  targetID,
		Type:      edgeType,
		Data:      make(map[string]interface{}),
		Weight:    1.0,
		CreatedAt: time.Now(),
	}
}

// SetData sets a data value
func (e *Edge) SetData(key string, value interface{}) {
	if e.Data == nil {
		e.Data = make(map[string]interface{})
	}
	e.Data[key] = value
}

// =============================================================================
// Knowledge Graph
// =============================================================================

// KnowledgeGraph provides persistent graph-based storage
type KnowledgeGraph struct {
	mu sync.RWMutex

	// Database
	db *sql.DB

	// In-memory cache
	nodes map[string]*Node
	edges map[string][]*Edge // sourceID -> edges

	// Configuration
	config KnowledgeGraphConfig

	// Statistics
	nodeCount int
	edgeCount int
}

// KnowledgeGraphConfig holds configuration for the knowledge graph
type KnowledgeGraphConfig struct {
	DatabasePath string // Path to SQLite database
	CacheSize    int    // Maximum cache size
	CacheEnabled bool   // Enable caching
}

// DefaultKnowledgeGraphConfig returns a default configuration
func DefaultKnowledgeGraphConfig(dbPath string) KnowledgeGraphConfig {
	return KnowledgeGraphConfig{
		DatabasePath: dbPath,
		CacheSize:    1000,
		CacheEnabled: true,
	}
}

// NewKnowledgeGraph creates a new knowledge graph
func NewKnowledgeGraph(config KnowledgeGraphConfig) (*KnowledgeGraph, error) {
	// Ensure directory exists
	dir := filepath.Dir(config.DatabasePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	// Open database
	db, err := sql.Open("sqlite", config.DatabasePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable WAL mode for better performance
	_, err = db.Exec("PRAGMA journal_mode=WAL; PRAGMA synchronous=NORMAL;")
	if err != nil {
		log.Printf("Warning: could not enable WAL mode: %v", err)
	}

	// Create tables
	if err := createTables(db); err != nil {
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	kg := &KnowledgeGraph{
		db:     db,
		config: config,
		nodes:  make(map[string]*Node),
		edges:  make(map[string][]*Edge),
	}

	// Load existing data into cache
	if config.CacheEnabled {
		if err := kg.loadCache(); err != nil {
			log.Printf("Warning: could not load cache: %v", err)
		}
	}

	return kg, nil
}

// createTables creates the database tables
func createTables(db *sql.DB) error {
	// Create nodes table
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS nodes (
			id TEXT PRIMARY KEY,
			type TEXT NOT NULL,
			name TEXT,
			data TEXT,
			created_at DATETIME NOT NULL,
			updated_at DATETIME NOT NULL,
			session_id TEXT,
			game_id TEXT,
			user_id TEXT
		)
	`)
	if err != nil {
		return err
	}

	// Create edges table
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS edges (
			id TEXT PRIMARY KEY,
			source_id TEXT NOT NULL,
			target_id TEXT NOT NULL,
			type TEXT NOT NULL,
			data TEXT,
			weight REAL DEFAULT 1.0,
			created_at DATETIME NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create events table
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS events (
			id TEXT PRIMARY KEY,
			category TEXT NOT NULL,
			name TEXT NOT NULL,
			data TEXT,
			created_at DATETIME NOT NULL
		)
	`)
	if err != nil {
		return err
	}

	// Create indexes
	_, err = db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_nodes_type ON nodes(type);
		CREATE INDEX IF NOT EXISTS idx_nodes_session ON nodes(session_id);
		CREATE INDEX IF NOT EXISTS idx_edges_source ON edges(source_id);
		CREATE INDEX IF NOT EXISTS idx_edges_target ON edges(target_id);
		CREATE INDEX IF NOT EXISTS idx_edges_type ON edges(type);
		CREATE INDEX IF NOT EXISTS idx_events_category ON events(category);
		CREATE INDEX IF NOT EXISTS idx_events_created ON events(created_at);
	`)
	return err
}

// loadCache loads data from database into cache
func (kg *KnowledgeGraph) loadCache() error {
	// Load nodes
	rows, err := kg.db.Query("SELECT id, type, name, data, created_at, updated_at, session_id, game_id, user_id FROM nodes")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id, nodeType, name, dataStr, createdAtStr, updatedAtStr, sessionID, gameID, userID string
		if err := rows.Scan(&id, &nodeType, &name, &dataStr, &createdAtStr, &updatedAtStr, &sessionID, &gameID, &userID); err != nil {
			continue
		}

		node := &Node{
			ID:        id,
			Type:      NodeType(nodeType),
			Name:      name,
			SessionID: sessionID,
			GameID:    gameID,
			UserID:    userID,
		}

		// Parse data
		if dataStr != "" {
			if err := json.Unmarshal([]byte(dataStr), &node.Data); err != nil {
				log.Printf("Warning: could not parse node data: %v", err)
			}
		} else {
			node.Data = make(map[string]interface{})
		}

		// Parse timestamps
		if t, err := time.Parse(time.RFC3339, createdAtStr); err == nil {
			node.CreatedAt = t
		}
		if t, err := time.Parse(time.RFC3339, updatedAtStr); err == nil {
			node.UpdatedAt = t
		}

		kg.nodes[id] = node
		kg.nodeCount++
	}

	// Load edges
	rows, err = kg.db.Query("SELECT id, source_id, target_id, type, data, weight, created_at FROM edges")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var id, sourceID, targetID, edgeType, dataStr string
		var weight float64
		var createdAtStr string
		if err := rows.Scan(&id, &sourceID, &targetID, &edgeType, &dataStr, &weight, &createdAtStr); err != nil {
			continue
		}

		edge := &Edge{
			ID:       id,
			SourceID: sourceID,
			TargetID: targetID,
			Type:     EdgeType(edgeType),
			Weight:   weight,
		}

		// Parse data
		if dataStr != "" {
			if err := json.Unmarshal([]byte(dataStr), &edge.Data); err != nil {
				log.Printf("Warning: could not parse edge data: %v", err)
			}
		} else {
			edge.Data = make(map[string]interface{})
		}

		// Parse timestamp
		if t, err := time.Parse(time.RFC3339, createdAtStr); err == nil {
			edge.CreatedAt = t
		}

		kg.edges[sourceID] = append(kg.edges[sourceID], edge)
		kg.edgeCount++
	}

	return nil
}

// Close closes the knowledge graph
func (kg *KnowledgeGraph) Close() error {
	return kg.db.Close()
}

// =============================================================================
// Node Operations
// =============================================================================

// AddNode adds a node to the graph
func (kg *KnowledgeGraph) AddNode(node *Node) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	// Check if node exists
	if _, exists := kg.nodes[node.ID]; exists {
		// Update existing node
		return kg.updateNode(node)
	}

	// Insert into database
	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	dataJSON, _ := json.Marshal(node.Data)

	_, err = tx.Exec(`
		INSERT INTO nodes (id, type, name, data, created_at, updated_at, session_id, game_id, user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, node.ID, node.Type, node.Name, string(dataJSON), node.CreatedAt, node.UpdatedAt, node.SessionID, node.GameID, node.UserID)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Add to cache
	kg.nodes[node.ID] = node
	kg.nodeCount++

	return nil
}

// GetNode gets a node by ID
func (kg *KnowledgeGraph) GetNode(id string) (*Node, bool) {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	node, exists := kg.nodes[id]
	return node, exists
}

// GetNodesByType gets all nodes of a specific type
func (kg *KnowledgeGraph) GetNodesByType(nodeType NodeType) []*Node {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	var result []*Node
	for _, node := range kg.nodes {
		if node.Type == nodeType {
			result = append(result, node)
		}
	}
	return result
}

// GetNodesBySession gets all nodes for a session
func (kg *KnowledgeGraph) GetNodesBySession(sessionID string) []*Node {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	var result []*Node
	for _, node := range kg.nodes {
		if node.SessionID == sessionID {
			result = append(result, node)
		}
	}
	return result
}

// UpdateNode updates a node
func (kg *KnowledgeGraph) UpdateNode(node *Node) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	return kg.updateNode(node)
}

func (kg *KnowledgeGraph) updateNode(node *Node) error {
	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	dataJSON, _ := json.Marshal(node.Data)

	_, err = tx.Exec(`
		UPDATE nodes SET name = ?, data = ?, updated_at = ?, session_id = ?, game_id = ?, user_id = ?
		WHERE id = ?
	`, node.Name, string(dataJSON), node.UpdatedAt, node.SessionID, node.GameID, node.UserID, node.ID)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Update cache
	kg.nodes[node.ID] = node

	return nil
}

// DeleteNode deletes a node
func (kg *KnowledgeGraph) DeleteNode(id string) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Delete edges first
	_, err = tx.Exec("DELETE FROM edges WHERE source_id = ? OR target_id = ?", id, id)
	if err != nil {
		return err
	}

	// Delete node
	_, err = tx.Exec("DELETE FROM nodes WHERE id = ?", id)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Remove from cache. The node's OWN outgoing edges have to come off the
	// count too: they were deleted from the table and dropped from the cache
	// here, but only the incoming ones below were ever subtracted, so
	// GetStats kept reporting edges that no longer exist.
	delete(kg.nodes, id)
	kg.edgeCount -= len(kg.edges[id])
	delete(kg.edges, id)
	kg.nodeCount--

	// Remove edges pointing to this node
	for sourceID, edges := range kg.edges {
		newEdges := make([]*Edge, 0, len(edges))
		for _, edge := range edges {
			if edge.TargetID != id {
				newEdges = append(newEdges, edge)
			}
		}
		kg.edges[sourceID] = newEdges
		kg.edgeCount -= len(edges) - len(newEdges)
	}

	return nil
}

// =============================================================================
// Edge Operations
// =============================================================================

// AddEdge adds an edge to the graph
func (kg *KnowledgeGraph) AddEdge(edge *Edge) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	dataJSON, _ := json.Marshal(edge.Data)

	_, err = tx.Exec(`
		INSERT INTO edges (id, source_id, target_id, type, data, weight, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, edge.ID, edge.SourceID, edge.TargetID, edge.Type, string(dataJSON), edge.Weight, edge.CreatedAt)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Add to cache
	kg.edges[edge.SourceID] = append(kg.edges[edge.SourceID], edge)
	kg.edgeCount++

	return nil
}

// GetEdgesBySource gets all edges from a source node
func (kg *KnowledgeGraph) GetEdgesBySource(sourceID string) []*Edge {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	return kg.edges[sourceID]
}

// GetEdgesByTarget gets all edges to a target node
func (kg *KnowledgeGraph) GetEdgesByTarget(targetID string) []*Edge {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	var result []*Edge
	for _, edges := range kg.edges {
		for _, edge := range edges {
			if edge.TargetID == targetID {
				result = append(result, edge)
			}
		}
	}
	return result
}

// GetEdgesByType gets all edges of a specific type
func (kg *KnowledgeGraph) GetEdgesByType(edgeType EdgeType) []*Edge {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	var result []*Edge
	for _, edges := range kg.edges {
		for _, edge := range edges {
			if edge.Type == edgeType {
				result = append(result, edge)
			}
		}
	}
	return result
}

// DeleteEdge deletes an edge
func (kg *KnowledgeGraph) DeleteEdge(id string) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Get edge first to find source
	var sourceID string
	err = tx.QueryRow("SELECT source_id FROM edges WHERE id = ?", id).Scan(&sourceID)
	if err != nil {
		return err
	}

	_, err = tx.Exec("DELETE FROM edges WHERE id = ?", id)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Remove from cache
	if edges, ok := kg.edges[sourceID]; ok {
		newEdges := make([]*Edge, 0, len(edges))
		for _, edge := range edges {
			if edge.ID != id {
				newEdges = append(newEdges, edge)
			}
		}
		kg.edges[sourceID] = newEdges
		kg.edgeCount--
	}

	return nil
}

// =============================================================================
// Event Operations
// =============================================================================

// Event represents a tracked event
type Event struct {
	ID        string                 `json:"id"`
	Category  string                 `json:"category"`
	Name      string                 `json:"name"`
	Data      map[string]interface{} `json:"data,omitempty"`
	CreatedAt time.Time              `json:"createdAt"`
}

// NewEvent creates a new event
func NewEvent(category, name string) *Event {
	return &Event{
		ID:        fmt.Sprintf("%s-%s-%d", category, name, time.Now().UnixNano()),
		Category:  category,
		Name:      name,
		Data:      make(map[string]interface{}),
		CreatedAt: time.Now(),
	}
}

// SetData sets event data
func (e *Event) SetData(key string, value interface{}) {
	if e.Data == nil {
		e.Data = make(map[string]interface{})
	}
	e.Data[key] = value
}

// AddEvent adds an event to the knowledge graph
func (kg *KnowledgeGraph) AddEvent(category, name string, data map[string]interface{}) error {
	event := NewEvent(category, name)
	for k, v := range data {
		event.SetData(k, v)
	}

	return kg.AddEventObj(event)
}

// AddEventObj adds an event object to the knowledge graph
func (kg *KnowledgeGraph) AddEventObj(event *Event) error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	dataJSON, _ := json.Marshal(event.Data)

	_, err := kg.db.Exec(`
		INSERT INTO events (id, category, name, data, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, event.ID, event.Category, event.Name, string(dataJSON), event.CreatedAt)

	return err
}

// GetEventsByCategory gets all events in a category
func (kg *KnowledgeGraph) GetEventsByCategory(category string, limit int) ([]*Event, error) {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	// An empty category means every category. GetRecentEvents passes "" and
	// used to land in "WHERE category = ''", which no event matches, so
	// "recent events across all categories" always came back empty.
	query := "SELECT id, category, name, data, created_at FROM events"
	var args []interface{}
	if category != "" {
		query += " WHERE category = ?"
		args = append(args, category)
	}
	query += " ORDER BY created_at DESC"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	rows, err := kg.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*Event
	for rows.Next() {
		var id, category, name, dataStr, createdAtStr string
		if err := rows.Scan(&id, &category, &name, &dataStr, &createdAtStr); err != nil {
			continue
		}

		event := &Event{
			ID:       id,
			Category: category,
			Name:     name,
		}

		// Parse data
		if dataStr != "" {
			if err := json.Unmarshal([]byte(dataStr), &event.Data); err != nil {
				log.Printf("Warning: could not parse event data: %v", err)
			}
		} else {
			event.Data = make(map[string]interface{})
		}

		// Parse timestamp
		if t, err := time.Parse(time.RFC3339, createdAtStr); err == nil {
			event.CreatedAt = t
		}

		events = append(events, event)
	}

	return events, nil
}

// GetRecentEvents gets recent events across all categories
func (kg *KnowledgeGraph) GetRecentEvents(limit int) ([]*Event, error) {
	return kg.GetEventsByCategory("", limit)
}

// =============================================================================
// Query Operations
// =============================================================================

// QueryParams holds parameters for queries
type QueryParams struct {
	Limit      int
	Offset     int
	Filters    map[string]interface{}
	OrderBy    string
	Descending bool
}

// Query executes a custom query
func (kg *KnowledgeGraph) Query(query string, args ...interface{}) (*sql.Rows, error) {
	return kg.db.Query(query, args...)
}

// =============================================================================
// Statistics
// =============================================================================

// Stats holds knowledge graph statistics
type KnowledgeGraphStats struct {
	NodeCount  int
	EdgeCount  int
	EventCount int
	Categories map[string]int
	Types      map[string]int
}

// GetStats returns current statistics
func (kg *KnowledgeGraph) GetStats() KnowledgeGraphStats {
	kg.mu.RLock()
	defer kg.mu.RUnlock()

	stats := KnowledgeGraphStats{
		NodeCount:  kg.nodeCount,
		EdgeCount:  kg.edgeCount,
		Categories: make(map[string]int),
		Types:      make(map[string]int),
	}

	// Count types
	for _, node := range kg.nodes {
		stats.Types[string(node.Type)]++
	}

	// Count edge types
	for _, edges := range kg.edges {
		for _, edge := range edges {
			stats.Types[string(edge.Type)]++
		}
	}

	// Count event categories
	var eventCount int
	rows, err := kg.db.Query("SELECT COUNT(*) FROM events")
	if err == nil {
		defer rows.Close()
		if rows.Next() {
			rows.Scan(&eventCount)
		}
	}
	stats.EventCount = eventCount

	return stats
}

// =============================================================================
// Maintenance
// =============================================================================

// Clear removes all data from the knowledge graph
func (kg *KnowledgeGraph) Clear() error {
	kg.mu.Lock()
	defer kg.mu.Unlock()

	tx, err := kg.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec("DELETE FROM nodes")
	if err != nil {
		return err
	}

	_, err = tx.Exec("DELETE FROM edges")
	if err != nil {
		return err
	}

	_, err = tx.Exec("DELETE FROM events")
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	// Clear cache
	kg.nodes = make(map[string]*Node)
	kg.edges = make(map[string][]*Edge)
	kg.nodeCount = 0
	kg.edgeCount = 0

	return nil
}

// Vacuum optimizes the database
func (kg *KnowledgeGraph) Vacuum() error {
	_, err := kg.db.Exec("VACUUM")
	return err
}

// =============================================================================
// Session Management
// =============================================================================

// StartSession starts a new session
func (kg *KnowledgeGraph) StartSession(sessionID, userID string, metadata map[string]interface{}) error {
	sessionNode := NewNode(NodeTypeSession, sessionID, "Session")
	sessionNode.UserID = userID
	for k, v := range metadata {
		sessionNode.SetData(k, v)
	}

	return kg.AddNode(sessionNode)
}

// EndSession records that a session ended.
//
// This used to be `// For now, just a placeholder` with `return nil`, so
// every caller got a success and nothing was written: a graph of sessions
// that never end cannot say how long anything took, and the session is the
// unit every other node hangs off. An id that was never started is now an
// error rather than another silent success.
func (kg *KnowledgeGraph) EndSession(sessionID string) error {
	node, ok := kg.GetNode(sessionID)
	if !ok {
		return fmt.Errorf("session %q was never started", sessionID)
	}

	node.SetData("endedAt", time.Now().UTC().Format(time.RFC3339Nano))

	return kg.UpdateNode(node)
}

// GetSessionNodes gets all nodes for a session
func (kg *KnowledgeGraph) GetSessionNodes(sessionID string) []*Node {
	return kg.GetNodesBySession(sessionID)
}

// =============================================================================
// Helper Methods
// =============================================================================

// AddUser adds a user to the graph
func (kg *KnowledgeGraph) AddUser(userID, name string, metadata map[string]interface{}) error {
	user := NewNode(NodeTypeUser, userID, name)
	for k, v := range metadata {
		user.SetData(k, v)
	}
	return kg.AddNode(user)
}

// AddGame adds a game to the graph
func (kg *KnowledgeGraph) AddGame(gameID, name string, gameType string, metadata map[string]interface{}) error {
	game := NewNode(NodeTypeGame, gameID, name)
	game.SetData("type", gameType)
	for k, v := range metadata {
		game.SetData(k, v)
	}
	return kg.AddNode(game)
}

// AddAchievement adds an achievement to the graph
func (kg *KnowledgeGraph) AddAchievement(achievementID, name string, metadata map[string]interface{}) error {
	achievement := NewNode(NodeTypeAchievement, achievementID, name)
	for k, v := range metadata {
		achievement.SetData(k, v)
	}
	return kg.AddNode(achievement)
}

// LinkUserToAchievement links a user to an achievement
func (kg *KnowledgeGraph) LinkUserToAchievement(userID, achievementID string, data map[string]interface{}) error {
	edge := NewEdge(userID, achievementID, EdgeTypeUnlocks)
	for k, v := range data {
		edge.SetData(k, v)
	}
	return kg.AddEdge(edge)
}

// AddGameToSession links a game to a session
func (kg *KnowledgeGraph) AddGameToSession(sessionID, gameID string) error {
	edge := NewEdge(sessionID, gameID, EdgeTypePlays)
	return kg.AddEdge(edge)
}

// AddEventToSession links an event to a session
func (kg *KnowledgeGraph) AddEventToSession(sessionID, eventID string) error {
	edge := NewEdge(sessionID, eventID, EdgeTypeHas)
	return kg.AddEdge(edge)
}
