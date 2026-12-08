package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestParseKeepAliveRefusesForever(t *testing.T) {
	for value, want := range map[string]string{"": DefaultKeepAlive, "0s": "0s", "30s": "30s", " 2m ": "2m"} {
		got, err := ParseKeepAlive(value)
		if err != nil || got != want {
			t.Fatalf("ParseKeepAlive(%q) = %q, %v; want %q", value, got, err, want)
		}
	}
	for _, value := range []string{"-1", "-1s", "25h", "forever", "5"} {
		if _, err := ParseKeepAlive(value); err == nil {
			t.Fatalf("ParseKeepAlive(%q) accepted", value)
		}
	}
}

func TestOllamaRuntimeUnloadsOnlyLoadedModels(t *testing.T) {
	var mu sync.Mutex
	var unloaded []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/ps":
			json.NewEncoder(w).Encode(map[string]any{"models": []map[string]any{
				{"name": "qwen:35b", "size": 30, "size_vram": 20},
				{"name": "other:latest", "size": 10, "size_vram": 10},
			}})
		case "/api/generate":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			unloaded = append(unloaded, body)
			mu.Unlock()
			json.NewEncoder(w).Encode(map[string]any{"done": true, "done_reason": "unload"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	runtime, err := NewOllamaRuntime(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := runtime.Loaded(context.Background())
	if err != nil || len(loaded) != 2 || loaded[1].Name != "qwen:35b" || loaded[1].VRAMBytes != 20 {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}
	freed, err := runtime.UnloadMany(context.Background(), []string{"qwen:35b", "qwen:35b", "not-loaded", "other"})
	if err != nil {
		t.Fatal(err)
	}
	if len(freed) != 2 || freed[0] != "qwen:35b" || freed[1] != "other" {
		t.Fatalf("freed %v; want each loaded model once and no request for a model not in memory", freed)
	}
	for _, body := range unloaded {
		if body["keep_alive"] != float64(0) {
			t.Fatalf("unload request %v does not set keep_alive 0", body)
		}
	}
	if len(unloaded) != 2 {
		t.Fatalf("%d unload requests; want 2", len(unloaded))
	}
}

func TestNewOllamaRuntimeRefusesRemoteURL(t *testing.T) {
	for _, raw := range []string{"http://10.0.0.5:11434", "https://127.0.0.1:11434", "http://127.0.0.1:11434/api", "http://localhost:11434"} {
		if _, err := NewOllamaRuntime(raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestAgentSendsConfiguredKeepAlive(t *testing.T) {
	if _, err := NewOllamaAgent(OllamaAgentConfig{BaseURL: "http://127.0.0.1:11434", Model: "local", KeepAlive: "-1"}); err == nil {
		t.Fatal("agent accepted a keep-alive that pins the model forever")
	}
	agent, err := NewOllamaAgent(OllamaAgentConfig{BaseURL: "http://127.0.0.1:11434", Model: "local"})
	if err != nil {
		t.Fatal(err)
	}
	if agent.keepAlive != DefaultKeepAlive {
		t.Fatalf("default keep-alive %q", agent.keepAlive)
	}
	agent, err = NewOllamaAgent(OllamaAgentConfig{BaseURL: "http://127.0.0.1:11434", Model: "local", KeepAlive: "30s"})
	if err != nil || agent.keepAlive != "30s" {
		t.Fatalf("configured keep-alive %q, %v", agent.keepAlive, err)
	}
	if names := agent.ModelNames(); len(names) != 1 || names[0] != "local" {
		t.Fatalf("model names %v", names)
	}
}
