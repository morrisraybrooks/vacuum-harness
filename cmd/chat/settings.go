package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/morris/vacuum-agents/harness"
)

// Settings holds the user-configurable options for the chat harness.
type Settings struct {
	MistralAPIKey string  `json:"mistral_api_key"`
	Model         string  `json:"model"`
	BaseURL       string  `json:"base_url"`
	Temperature   float64 `json:"temperature"`
	MaxTokens     int     `json:"max_tokens"`
	SafePrompt    bool    `json:"safe_prompt"`
}

// DefaultSettings returns the default configuration.
func DefaultSettings() Settings {
	return Settings{
		MistralAPIKey: os.Getenv("MISTRAL_API_KEY"),
		Model:         "mistral-small-latest",
		BaseURL:       "https://api.mistral.ai/v1",
		Temperature:   0.9,
		MaxTokens:     1024,
		SafePrompt:    false,
	}
}

// SettingsStore manages settings persistence.
type SettingsStore struct {
	mu       sync.Mutex
	settings Settings
	filePath string
}

// NewSettingsStore creates a new settings store.
func NewSettingsStore(filePath string) *SettingsStore {
	store := &SettingsStore{
		settings: DefaultSettings(),
		filePath: filePath,
	}
	if err := store.load(); err != nil {
		log.Printf("Warning: could not load settings: %v", err)
	}
	return store
}

// Get returns the current settings.
func (s *SettingsStore) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// Set updates the settings.
func (s *SettingsStore) Set(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = settings
	return s.save()
}

// SetAPIKey updates just the API key.
func (s *SettingsStore) SetAPIKey(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.MistralAPIKey = key
	return s.save()
}

func (s *SettingsStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // No file yet, use defaults
		}
		return err
	}
	var settings Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return err
	}
	// Temperature 0 is deterministic sampling, a choice the form offers via
	// min="0" — so "absent" and "zero" cannot be the same thing here. The
	// probe decode distinguishes them; a missing key stays nil, a stored 0
	// comes back as a pointer to 0. MaxTokens needs no probe: its input is
	// min="1", so 0 there really is unset.
	var probe struct {
		Temperature *float64 `json:"temperature"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	// Merge with defaults for any empty values
	defaults := DefaultSettings()
	if settings.BaseURL == "" {
		settings.BaseURL = defaults.BaseURL
	}
	if settings.Model == "" {
		settings.Model = defaults.Model
	}
	if probe.Temperature == nil {
		settings.Temperature = defaults.Temperature
	}
	if settings.MaxTokens == 0 {
		settings.MaxTokens = defaults.MaxTokens
	}
	s.settings = settings
	return nil
}

func (s *SettingsStore) save() error {
	data, err := json.MarshalIndent(s.settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.filePath, data, 0600)
}

// handleSettingsPage serves the settings HTML page.
func handleSettingsPage(w http.ResponseWriter, r *http.Request, store *SettingsStore) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	settings := store.Get()

	html := `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Settings — Machine</title>
<style>
  :root {
    --base:#101417; --panel:#181E22; --raised:#212A2F; --sunk:#0B0E10;
    --rule:#35424A; --rule-soft:#262F35;
    --text:#E8EEF1; --dim:#93A4AD;
    --signal:#E8A33D; --signal-dim:#8A6425; --stop:#E5484D;
    --r:3px;
  }
  * { box-sizing:border-box; }
  body { margin:0; background:var(--base); color:var(--text);
         font:20px/1.55 "Inter","IBM Plex Sans","Source Sans 3",
              system-ui,-apple-system,"Segoe UI",sans-serif; }
  :focus-visible { outline:2px solid var(--signal); outline-offset:2px; }
  header { display:flex; align-items:baseline; gap:16px; padding:16px 24px;
           background:var(--panel); border-bottom:1px solid var(--rule); }
  header h1 { font-size:24px; font-weight:600; margin:0; letter-spacing:-0.01em; }
  main { max-width:620px; margin:0 auto; padding:24px; }
  .back { display:inline-block; color:var(--dim); text-decoration:none;
          font-size:17px; border-bottom:1px solid var(--rule); margin-bottom:24px; }
  .back:hover { color:var(--text); border-bottom-color:var(--signal); }
  .field { margin:22px 0; }
  label { display:block; font-size:17px; margin-bottom:7px; color:var(--dim); }
  .hint { font-size:16px; color:var(--dim); margin:7px 0 0; }
  .hint a { color:var(--signal); }
  input, select { font:inherit; font-size:19px; padding:12px 14px;
                  border:1px solid var(--rule); border-radius:var(--r);
                  background:var(--sunk); color:var(--text); width:100%; }
  input:focus, select:focus { border-color:var(--signal); }
  input::placeholder { color:#6C7C85; }
  .check { display:flex; align-items:center; gap:10px; }
  .check input { width:auto; }
  .check label { margin:0; color:var(--text); font-size:19px; }
  button { font:inherit; font-size:19px; font-weight:600; padding:13px 24px;
           border:1px solid var(--signal-dim); border-radius:var(--r);
           background:var(--signal); color:#17120A; cursor:pointer; margin-top:10px; }
  button:hover { background:#F2B254; }
  button:disabled { background:var(--raised); color:var(--dim);
                    border-color:var(--rule); cursor:default; }
  .success { color:var(--signal); font-size:17px; margin-top:14px; }
  .error { color:#F5A3A5; font-size:17px; margin-top:14px; }
  @media (max-width:640px) { main { padding:16px; } }
</style>
</head>
<body>
<header>
  <h1>Settings</h1>
</header>
<main>
  <a class="back" href="/">Back to the console</a>
  
  <form id="settingsForm">
    <div class="field">
      <label for="apiKey">Mistral API Key</label>
      <input type="password" id="apiKey" name="api_key" value="" placeholder="` + keyPlaceholder(settings.MistralAPIKey) + `">
      <p class="hint">Leave blank to keep the key already stored.</p>
      <p class="hint">Get a key from the <a href="https://console.mistral.ai/" target="_blank" rel="noopener">Mistral console</a>.</p>
    </div>
    
    <div class="field">
      <label for="model">Model</label>
      <select id="model" name="model">
        <option value="mistral-small-latest" ` + selected(settings.Model, "mistral-small-latest") + `>Mistral Small</option>
        <option value="mistral-medium-latest" ` + selected(settings.Model, "mistral-medium-latest") + `>Mistral Medium</option>
        <option value="mistral-large-latest" ` + selected(settings.Model, "mistral-large-latest") + `>Mistral Large</option>
        <option value="qwen-coder" ` + selected(settings.Model, "qwen-coder") + `>Qwen Coder</option>
      </select>
    </div>
    
    <div class="field">
      <label for="baseUrl">API Base URL</label>
      <input type="url" id="baseUrl" name="base_url" value="` + escapeHTML(settings.BaseURL) + `" placeholder="https://api.mistral.ai/v1">
    </div>
    
    <div class="field">
      <label for="temperature">Temperature</label>
      <input type="number" id="temperature" name="temperature" value="` + fmtFloat(settings.Temperature) + `" step="0.1" min="0" max="2">
    </div>
    
    <div class="field">
      <label for="maxTokens">Max Tokens</label>
      <input type="number" id="maxTokens" name="max_tokens" value="` + fmtInt(settings.MaxTokens) + `" min="1" max="4096">
    </div>
    
    <div class="field">
      <div class="check">
        <input type="checkbox" id="safePrompt" name="safe_prompt" ` + checked(settings.SafePrompt) + `>
        <label for="safePrompt">Apply the provider's content filter</label>
      </div>
    </div>
    
    <button type="submit">Save settings</button>
    <p id="message" class="success" style="display:none;"></p>
    <p id="error" class="error" style="display:none;"></p>
  </form>
</main>

<script>
const form = document.getElementById('settingsForm');
const message = document.getElementById('message');
const errorEl = document.getElementById('error');

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  message.style.display = 'none';
  errorEl.style.display = 'none';
  
  const data = {
    mistral_api_key: form.apiKey.value,
    model: form.model.value,
    base_url: form.baseUrl.value,
    temperature: parseFloat(form.temperature.value),
    max_tokens: parseInt(form.maxTokens.value),
    safe_prompt: form.safePrompt.checked
  };
  
  try {
    const resp = await fetch('/api/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(data)
    });
    
    if (!resp.ok) {
      const err = await resp.json();
      throw new Error(err.error || 'Failed to save');
    }
    
    message.textContent = 'Saved. New sessions will use these settings.';
    message.style.display = 'block';
  } catch (err) {
    errorEl.textContent = err.message;
    errorEl.style.display = 'block';
  }
});
</script>
</body>
</html>`

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(html))
}

// handleGetSettings returns the current settings as JSON.
func handleGetSettings(w http.ResponseWriter, r *http.Request, store *SettingsStore) {
	settings := store.Get()
	// The key is never served back out. Callers only learn whether one is set.
	hasKey := strings.TrimSpace(settings.MistralAPIKey) != ""
	settings.MistralAPIKey = ""
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Settings
		HasAPIKey bool `json:"has_api_key"`
	}{settings, hasKey})
}

// handleSaveSettings updates the settings.
func handleSaveSettings(w http.ResponseWriter, r *http.Request, store *SettingsStore, mgr *harness.Manager) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var settings Settings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		http.Error(w, `{"error":"Invalid JSON"}`, http.StatusBadRequest)
		return
	}

	// A blank key field means "leave the stored key alone", so that the page
	// never has to echo the key back just to re-save the other fields.
	if strings.TrimSpace(settings.MistralAPIKey) == "" {
		settings.MistralAPIKey = store.Get().MistralAPIKey
	}

	// Save settings to file
	if err := store.Set(settings); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	// Create new LLM client with updated settings
	client, err := llmClientFromSettings(settings)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	// Update the manager's LLM client (affects new sessions only)
	mgr.SetLLMClient(client)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok", "message": "Settings saved. New sessions will use the updated configuration."})
}

// escapeHTML escapes a value for use inside an HTML attribute.
func escapeHTML(s string) string {
	return html.EscapeString(s)
}

// keyPlaceholder describes the stored key without revealing it.
func keyPlaceholder(key string) string {
	if strings.TrimSpace(key) == "" {
		return "mstrl_..."
	}
	return "a key is already stored \u2014 leave blank to keep it"
}

// selected returns "selected" if value matches option.
func selected(value, option string) string {
	if value == option {
		return "selected"
	}
	return ""
}

// checked returns "checked" if value is true.
func checked(value bool) string {
	if value {
		return "checked"
	}
	return ""
}

// fmtFloat formats a float for HTML input.
func fmtFloat(v float64) string {
	if v == 0 {
		return "0.9"
	}
	return fmt.Sprintf("%.1f", v)
}

// fmtInt formats an int for HTML input.
func fmtInt(v int) string {
	if v == 0 {
		return "1024"
	}
	return fmt.Sprintf("%d", v)
}
