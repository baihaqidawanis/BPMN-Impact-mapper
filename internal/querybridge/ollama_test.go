package querybridge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOllamaSendsDeterministicSchemaRequest(t *testing.T) {
	var got map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Method != http.MethodPost {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"message":{"content":"{\"labels\":[]}"}}`))
	}))
	defer server.Close()
	o, err := NewOllama(server.URL, "local-model", 42, 32768, 0)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := o.Generate(context.Background(), "system", "user", answerSchema)
	if err != nil || answer != `{"labels":[]}` {
		t.Fatalf("answer = %q, err = %v", answer, err)
	}
	options, _ := got["options"].(map[string]any)
	if got["model"] != "local-model" || got["think"] != false || got["stream"] != false || got["format"] == nil ||
		options["temperature"] != float64(0) || options["seed"] != float64(42) || options["num_ctx"] != float64(32768) {
		t.Fatalf("payload = %v", got)
	}
	// Without an explicit keep-alive the model server's default applies, which
	// may keep the model in GPU memory indefinitely.
	if got["keep_alive"] != "2m" {
		t.Fatalf("keep_alive = %v; want the agent default 2m", got["keep_alive"])
	}
	o.KeepAlive = "30s"
	if _, err := o.Generate(context.Background(), "system", "user", answerSchema); err != nil || got["keep_alive"] != "30s" {
		t.Fatalf("keep_alive = %v, err = %v; want 30s", got["keep_alive"], err)
	}
}

func TestOllamaRejectsRemoteURLsAndCloudModels(t *testing.T) {
	for _, c := range []struct{ url, model string }{
		{"http://10.0.0.5:11434", "local-model"},
		{"https://127.0.0.1:11434", "local-model"},
		{"http://127.0.0.1:11434/api", "local-model"},
		{"http://127.0.0.1:11434", "qwen:cloud"},
		{"http://127.0.0.1:11434", " "},
	} {
		if _, err := NewOllama(c.url, c.model, 42, 0, 0); err == nil || !strings.Contains(err.Error(), "query bridge") {
			t.Fatalf("%s %q accepted: %v", c.url, c.model, err)
		}
	}
}
