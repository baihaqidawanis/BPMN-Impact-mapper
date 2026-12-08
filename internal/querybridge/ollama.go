package querybridge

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
	"strings"
	"time"
)

// Ollama calls a local Ollama model through /api/chat with a JSON schema,
// temperature 0 and a fixed seed, so the same labels give the same words.
type Ollama struct {
	base        string
	model       string
	seed        int
	contextSize int
	client      *http.Client
	// KeepAlive is sent with every request so the bridge never leaves the
	// model in GPU memory longer than the planning agent does. Empty means
	// "2m", the agent's default.
	KeepAlive string
}

// NewOllama accepts only a numeric loopback HTTP URL and a local model, like
// the planning agent. contextSize should match the planning agent's, so
// Ollama keeps one loaded runner instead of reloading the model per call.
func NewOllama(baseURL, model string, seed, contextSize int, timeout time.Duration) (*Ollama, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, errors.New("invalid Ollama URL")
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.Path != "" || u.Fragment != "" {
		return nil, errors.New("query bridge requires a numeric loopback HTTP URL without credentials/path/query")
	}
	if strings.TrimSpace(model) == "" || strings.Contains(strings.ToLower(model), ":cloud") {
		return nil, errors.New("query bridge requires an explicit local model; cloud models are forbidden")
	}
	if seed < 0 {
		seed = 42
	}
	if contextSize <= 0 {
		contextSize = 32768
	}
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &Ollama{base: strings.TrimRight(baseURL, "/"), model: model, seed: seed, contextSize: contextSize, client: client}, nil
}

func (o *Ollama) Identity() string { return o.model }

// CacheIdentity adds the options that shape the answer, so a cached answer is
// reused only for the same model, seed and context size.
func (o *Ollama) CacheIdentity() string {
	return fmt.Sprintf("%s|seed=%d|num_ctx=%d|temperature=0|top_k=1", o.model, o.seed, o.contextSize)
}

func (o *Ollama) keepAlive() string {
	if o.KeepAlive == "" {
		return "2m"
	}
	return o.KeepAlive
}

func (o *Ollama) Generate(ctx context.Context, system, user string, schema map[string]any) (string, error) {
	payload := map[string]any{
		"model":      o.model,
		"stream":     false,
		"think":      false,
		"format":     schema,
		"keep_alive": o.keepAlive(),
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"options": map[string]any{"temperature": 0, "top_k": 1, "seed": o.seed, "num_predict": 4096, "num_ctx": o.contextSize},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := o.client.Do(request)
	if err != nil {
		return "", fmt.Errorf("model request: %w", err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("model returned HTTP %d", response.StatusCode)
	}
	var decoded struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return "", fmt.Errorf("decode model response: %w", err)
	}
	return decoded.Message.Content, nil
}
