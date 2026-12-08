package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// DefaultKeepAlive is how long Ollama keeps a model in memory after the last
// request of this program. Short gaps inside a job do not reload the model;
// an idle model frees its GPU memory soon after a job.
const DefaultKeepAlive = "2m"

// maxKeepAlive bounds the configurable idle time. A negative keep_alive (keep
// forever) is refused, so this program never pins a model in GPU memory.
const maxKeepAlive = 24 * time.Hour

// ParseKeepAlive validates a keep_alive duration such as "0s", "30s" or "2m"
// and returns it in the form sent to Ollama. Empty means DefaultKeepAlive.
func ParseKeepAlive(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultKeepAlive, nil
	}
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 || d > maxKeepAlive {
		return "", errors.New("keep-alive must be a duration from 0s to 24h, for example 2m")
	}
	return value, nil
}

// LoadedModel is one model the Ollama server holds in memory (/api/ps).
type LoadedModel struct {
	Name      string    `json:"name"`
	SizeBytes int64     `json:"size_bytes"`
	VRAMBytes int64     `json:"vram_bytes"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

// OllamaRuntime reads and frees the model memory of the loopback Ollama
// endpoint. Unloading uses the documented request with keep_alive 0; it never
// stops the model server or any other process, and it touches only the
// models it is asked to unload.
type OllamaRuntime struct {
	base   string
	client *http.Client
}

// NewOllamaRuntime accepts the same numeric loopback URL as the agent.
func NewOllamaRuntime(baseURL string) (*OllamaRuntime, error) {
	if err := checkLoopbackURL(baseURL); err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &OllamaRuntime{base: strings.TrimRight(baseURL, "/"), client: client}, nil
}

func checkLoopbackURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid Ollama URL")
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Opaque != "" || u.Fragment != "" || u.Path != "" {
		return errors.New("Ollama requires a numeric loopback HTTP URL without credentials/path/query")
	}
	return nil
}

// Loaded lists the models in memory, sorted by name.
func (r *OllamaRuntime) Loaded(ctx context.Context) ([]LoadedModel, error) {
	var out struct {
		Models []struct {
			Name      string    `json:"name"`
			Model     string    `json:"model"`
			Size      int64     `json:"size"`
			SizeVRAM  int64     `json:"size_vram"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"models"`
	}
	if err := r.call(ctx, http.MethodGet, "/api/ps", nil, &out); err != nil {
		return nil, err
	}
	models := make([]LoadedModel, 0, len(out.Models))
	for _, m := range out.Models {
		name := m.Name
		if name == "" {
			name = m.Model
		}
		models = append(models, LoadedModel{Name: name, SizeBytes: m.Size, VRAMBytes: m.SizeVRAM, ExpiresAt: m.ExpiresAt})
	}
	sort.Slice(models, func(i, j int) bool { return models[i].Name < models[j].Name })
	return models, nil
}

// Unload asks Ollama to free a model now. A model that is not loaded is not
// an error: Ollama answers the request without loading it.
func (r *OllamaRuntime) Unload(ctx context.Context, model string) error {
	model = strings.TrimSpace(model)
	if model == "" || strings.ContainsAny(model, "\r\n\x00") {
		return errors.New("model name required")
	}
	var ignored map[string]any
	return r.call(ctx, http.MethodPost, "/api/generate", map[string]any{"model": model, "keep_alive": 0, "stream": false}, &ignored)
}

// UnloadMany frees each named model once and returns the names it freed.
// Models that are not in memory are skipped, so no request loads a model.
func (r *OllamaRuntime) UnloadMany(ctx context.Context, models []string) ([]string, error) {
	loaded, err := r.Loaded(ctx)
	if err != nil {
		return nil, err
	}
	inMemory := map[string]bool{}
	for _, m := range loaded {
		inMemory[m.Name] = true
	}
	seen := map[string]bool{}
	var freed []string
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || seen[model] {
			continue
		}
		seen[model] = true
		if !inMemory[model] && !inMemory[model+":latest"] {
			continue
		}
		if err := r.Unload(ctx, model); err != nil {
			return freed, fmt.Errorf("unload %s: %w", model, err)
		}
		freed = append(freed, model)
	}
	return freed, nil
}

func (r *OllamaRuntime) call(ctx context.Context, method, path string, payload, out any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, r.base+path, body)
	if err != nil {
		return err
	}
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := r.client.Do(request)
	if err != nil {
		return &modelTransportError{cause: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return &modelTransportError{cause: err}
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Ollama HTTP %d; response omitted", response.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errors.New("Ollama returned invalid JSON")
	}
	return nil
}

// ModelNames lists the model this agent sends requests to, so the server can
// free it when no job needs it.
func (m *OllamaAgent) ModelNames() []string { return []string{m.model} }

// ModelNames lists each distinct model behind the role routes.
func (r *RoleRouter) ModelNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, role := range agentRoles {
		named, ok := r.models[role].(interface{ ModelNames() []string })
		if !ok {
			continue
		}
		for _, name := range named.ModelNames() {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}
