package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// captured is what the fake endpoint saw.
type captured struct {
	auth string
	body map[string]interface{}
}

// fakeEndpoint serves one canned reply and records the request.
func fakeEndpoint(t *testing.T, status int, reply string) (*httptest.Server, *captured) {
	t.Helper()
	got := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.auth = r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv, got
}

func testClient(t *testing.T, baseURL string) *Client {
	t.Helper()
	cfg := DefaultMistralConfig()
	cfg.BaseURL = baseURL
	cfg.APIKey = "test-key-not-real"
	cfg.Timeout = 5 * time.Second
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func TestNewRequiresBaseURLAndModel(t *testing.T) {
	if _, err := New(Config{Model: "m"}); err == nil {
		t.Error("New accepted an empty BaseURL")
	}
	if _, err := New(Config{BaseURL: "https://x/v1"}); err == nil {
		t.Error("New accepted an empty Model")
	}
}

func TestNewFillsInDefaultsAndTrimsTheURL(t *testing.T) {
	c, err := New(Config{BaseURL: "https://x/v1/", Model: "m"})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.cfg.BaseURL != "https://x/v1" {
		t.Errorf("BaseURL = %q, want the trailing slash gone", c.cfg.BaseURL)
	}
	if c.cfg.APIKeyEnv != "MISTRAL_API_KEY" {
		t.Errorf("APIKeyEnv = %q, want the Mistral default", c.cfg.APIKeyEnv)
	}
	if c.cfg.Timeout <= 0 {
		t.Error("Timeout was left at zero, so a request could hang forever")
	}
	if c.Model() != "m" {
		t.Errorf("Model() = %q, want m", c.Model())
	}
}

// Morris's requirement: safe_prompt must go out false, or Mistral prefixes
// its own safety prompt and the model answers differently.
func TestSafePromptIsSentFalse(t *testing.T) {
	srv, got := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"hi"}}]}`)
	c := testClient(t, srv.URL)

	if _, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hello"}},
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	sp, ok := got.body["safe_prompt"]
	if !ok {
		t.Fatal("safe_prompt was not sent at all")
	}
	if sp != false {
		t.Errorf("safe_prompt = %v, want false", sp)
	}
}

func TestTheKeyGoesInTheAuthorizationHeader(t *testing.T) {
	srv, got := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"hi"}}]}`)
	c := testClient(t, srv.URL)

	if _, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hello"}},
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	if got.auth != "Bearer test-key-not-real" {
		t.Errorf("Authorization = %q, want the bearer key", got.auth)
	}
	// The key must not travel in the body as well.
	if raw, _ := json.Marshal(got.body); strings.Contains(string(raw), "test-key-not-real") {
		t.Error("the API key was sent in the request body")
	}
}

func TestTheKeyIsReadFromTheEnvironmentWhenNotConfigured(t *testing.T) {
	srv, got := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"hi"}}]}`)

	cfg := DefaultMistralConfig()
	cfg.BaseURL = srv.URL
	cfg.APIKeyEnv = "VACUUM_TEST_KEY"
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	t.Setenv("VACUUM_TEST_KEY", "from-env-not-real")
	if _, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got.auth != "Bearer from-env-not-real" {
		t.Errorf("Authorization = %q, want the key from the environment", got.auth)
	}
}

// A missing key must fail before any network call, and the message must say
// which variable to set.
func TestAMissingKeyIsRefusedWithoutCallingOut(t *testing.T) {
	cfg := DefaultMistralConfig()
	cfg.BaseURL = "http://127.0.0.1:1"
	cfg.APIKeyEnv = "VACUUM_TEST_ABSENT_KEY"
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Setenv("VACUUM_TEST_ABSENT_KEY", "")

	_, err = c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err == nil {
		t.Fatal("a missing key was accepted")
	}
	if !strings.Contains(err.Error(), "VACUUM_TEST_ABSENT_KEY") {
		t.Errorf("error %q does not name the variable to set", err)
	}
}

// An endpoint error must not quote the key back.
func TestAnEndpointErrorDoesNotLeakTheKey(t *testing.T) {
	srv, _ := fakeEndpoint(t, 401, `{"error":"unauthorized"}`)
	c := testClient(t, srv.URL)

	_, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err == nil {
		t.Fatal("a 401 was reported as success")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Errorf("error %q does not carry the status", err)
	}
	if strings.Contains(err.Error(), "test-key-not-real") {
		t.Errorf("the API key appeared in the error: %q", err)
	}
}

func TestNoChoicesIsAnError(t *testing.T) {
	srv, _ := fakeEndpoint(t, 200, `{"choices":[]}`)
	c := testClient(t, srv.URL)

	if _, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	}); err == nil {
		t.Error("an empty choices array was reported as success")
	}
}

func TestATemperatureOverrideIsSent(t *testing.T) {
	srv, got := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"hi"}}]}`)
	c := testClient(t, srv.URL)

	zero := 0.0
	if _, err := c.Complete(context.Background(), Request{
		Messages:    []Message{{Role: RoleUser, Content: "hi"}},
		Temperature: &zero,
		MaxTokens:   32,
	}); err != nil {
		t.Fatalf("Complete: %v", err)
	}

	// Temperature 0 is a real setting, not an absent one.
	if got.body["temperature"] != float64(0) {
		t.Errorf("temperature = %v, want 0", got.body["temperature"])
	}
	if got.body["max_tokens"] != float64(32) {
		t.Errorf("max_tokens = %v, want 32", got.body["max_tokens"])
	}
}

func TestPlainStringContentIsRead(t *testing.T) {
	srv, _ := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"a plain reply"}}]}`)
	c := testClient(t, srv.URL)

	got, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got != "a plain reply" {
		t.Errorf("reply = %q, want %q", got, "a plain reply")
	}
}

// Mistral's reasoning models return typed chunks. The hidden thinking must
// not reach the user.
func TestThinkingChunksAreDiscardedAndTextIsJoined(t *testing.T) {
	reply := `{"choices":[{"message":{"content":[
		{"type":"thinking","text":"the user wants X, I should"},
		{"type":"text","text":"Hello "},
		{"type":"text","text":"there."}
	]}}]}`
	srv, _ := fakeEndpoint(t, 200, reply)
	c := testClient(t, srv.URL)

	got, err := c.Complete(context.Background(), Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got != "Hello there." {
		t.Errorf("reply = %q, want %q", got, "Hello there.")
	}
	if strings.Contains(got, "the user wants") {
		t.Error("a hidden thinking chunk reached the caller")
	}
}

func TestExtractTextHandlesEmptyAndMalformedContent(t *testing.T) {
	if got, err := extractText(nil); err != nil || got != "" {
		t.Errorf("extractText(nil) = %q, %v; want empty and no error", got, err)
	}
	if got, err := extractText(json.RawMessage(`   `)); err != nil || got != "" {
		t.Errorf("extractText(blank) = %q, %v; want empty and no error", got, err)
	}
	if _, err := extractText(json.RawMessage(`{"unexpected":"object"}`)); err == nil {
		t.Error("extractText accepted an object it cannot read")
	}
}

// A cancelled context must stop the call rather than block.
func TestACancelledContextStopsTheRequest(t *testing.T) {
	srv, _ := fakeEndpoint(t, 200, `{"choices":[{"message":{"content":"hi"}}]}`)
	c := testClient(t, srv.URL)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := c.Complete(ctx, Request{
		Messages: []Message{{Role: RoleUser, Content: "hi"}},
	}); err == nil {
		t.Error("a cancelled context still produced a reply")
	}
}
