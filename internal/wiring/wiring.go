// Package wiring is the composition root. It is the only internal package that
// knows both application use cases and concrete mapping adapters.
package wiring

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/app"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/configmapping"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/fusion"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/hierarchy"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/index"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/mapping"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/querybridge"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/relationprobe"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/retrieval"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/semantic"
)

func NewAnalyzer() app.Analyzer {
	return NewAnalyzerWithSemanticEmbedder(semantic.NewPythonEmbedderFromEnvironment())
}

// NewAnalyzerWithSemanticEmbedder keeps runtime construction in the composition
// root while allowing the server to share one configured embedder with its
// capability check.
func NewAnalyzerWithSemanticEmbedder(embedder semantic.Embedder) app.Analyzer {
	registry := index.SourceContextRegistry()
	analyzer := app.Analyzer{Resolver: strategyResolver{semanticEmbedder: embedder}, Indexers: &registry, IncludeSourceCallers: true, SourceCallers: relationprobe.CallerFiles}
	analyzer.Hierarchy = hierarchy.Resolve
	analyzer.InvisibleTaskContext = InvisibleTaskContextFromEnvironment()
	SetPairedFiles(&analyzer, !envOff(PairedFilesEnvironment))
	return analyzer
}

// SetPairedFiles turns the test/implementation pairs on or off.
func SetPairedFiles(analyzer *app.Analyzer, on bool) {
	if on {
		analyzer.PairedFiles, analyzer.PairedFilePolicy = relationprobe.PairedFiles, relationprobe.PairedFilePolicy
		return
	}
	analyzer.PairedFiles, analyzer.PairedFilePolicy = nil, ""
}

// PairedFilesEnvironment set to "0", "off", "false" or "no" turns off the
// test/implementation pairs added to the planner's candidates.
const PairedFilesEnvironment = "BPMN_IMPACT_PAIRED_FILES"

// QueryBridgeModelEnvironment names the local Ollama model the CLI uses to
// bridge BPMN labels to code words; unset leaves the bridge off.
// QueryBridgeURLEnvironment overrides the loopback Ollama URL.
const (
	QueryBridgeModelEnvironment = "BPMN_IMPACT_QUERY_BRIDGE_MODEL"
	QueryBridgeURLEnvironment   = "BPMN_IMPACT_QUERY_BRIDGE_URL"
	DefaultQueryBridgeURL       = "http://127.0.0.1:11435"
	DefaultQueryBridgeSeed      = 42
	// DefaultQueryBridgeContext matches the server's default --agent-context.
	DefaultQueryBridgeContext = 32768
)

// NewQueryBridge returns a bridge that asks model at baseURL with the given
// context size (the planning agent's, so the model is not reloaded) and the
// agent's keep-alive (empty means the agent default). A non-empty cacheDir
// keeps its answers across restarts, so every run of a case after the first
// retrieves with the same words.
func NewQueryBridge(baseURL, model string, seed, contextSize int, keepAlive, cacheDir string) (*querybridge.Bridge, error) {
	generator, err := querybridge.NewOllama(baseURL, model, seed, contextSize, 3*time.Minute)
	if err != nil {
		return nil, err
	}
	generator.KeepAlive = keepAlive
	bridge := &querybridge.Bridge{Generator: generator}
	if cacheDir != "" {
		bridge.Store = querybridge.DirCache{Root: cacheDir}
	}
	return bridge, nil
}

// QueryBridgeFromEnvironment returns the CLI bridge, or nil when no model is
// set.
func QueryBridgeFromEnvironment() (*querybridge.Bridge, error) {
	model := strings.TrimSpace(os.Getenv(QueryBridgeModelEnvironment))
	if model == "" {
		return nil, nil
	}
	url := strings.TrimSpace(os.Getenv(QueryBridgeURLEnvironment))
	if url == "" {
		url = DefaultQueryBridgeURL
	}
	return NewQueryBridge(url, model, DefaultQueryBridgeSeed, DefaultQueryBridgeContext, "", "")
}

func envOff(name string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(name))) {
	case "0", "off", "false", "no":
		return true
	}
	return false
}

// InvisibleTaskEnvironment switches on the invisible prime task rule book
// (skip, redo, switch drawn as direct flows or τ tasks). Unset or "0" keeps
// the frozen analysis identities; "1", "on" or "true" enables it.
const InvisibleTaskEnvironment = "BPMN_IMPACT_TAU_CONTEXT"

// InvisibleTaskContextFromEnvironment reads InvisibleTaskEnvironment.
func InvisibleTaskContextFromEnvironment() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(InvisibleTaskEnvironment))) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

// InvisibleTaskContextExplicitlyOff reports an explicit "0", "off", "false"
// or "no" in InvisibleTaskEnvironment, which a server defaulting to τ context
// honours.
func InvisibleTaskContextExplicitlyOff() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(InvisibleTaskEnvironment))) {
	case "0", "off", "false", "no":
		return true
	}
	return false
}

type strategyResolver struct{ semanticEmbedder semantic.Embedder }

func (resolver strategyResolver) Resolve(method domain.AnalysisMethod, configPath string) (mapping.Strategy, []byte, error) {
	switch method {
	case domain.MethodHybrid:
		rrfK, err := RRFKFromEnvironment()
		if err != nil {
			return nil, nil, err
		}
		semanticStrategy, identity, err := resolver.semanticStrategy()
		if err != nil {
			return nil, nil, err
		}
		semanticStrategy.IncludeProcessContext = true
		return fusion.Strategy{
			MethodName: domain.MethodHybrid, Left: retrieval.ContextBM25{}, Right: semanticStrategy,
			PreserveLeftActions: false,
			DiversifyFiles:      true,
			ConservativeSymbols: true,
			FileLevelFusion:     true,
			K:                   rrfK,
		}, fusionIdentity(domain.MethodHybrid, rrfK, identity), nil
	case domain.MethodBM25:
		return retrieval.BM25Only{DiversifyFiles: true}, nil, nil
	case domain.MethodSemantic:
		strategy, identity, err := resolver.semanticStrategy()
		if err != nil {
			return nil, nil, err
		}
		strategy.DiversifyFiles = true
		return strategy, identity, nil
	case domain.MethodFusion:
		rrfK, err := RRFKFromEnvironment()
		if err != nil {
			return nil, nil, err
		}
		semanticStrategy, identity, err := resolver.semanticStrategy()
		if err != nil {
			return nil, nil, err
		}
		return fusion.Strategy{
			MethodName: domain.MethodFusion, Left: retrieval.BM25Only{}, Right: semanticStrategy,
			DiversifyFiles: true, K: rrfK,
		}, fusionIdentity(domain.MethodFusion, rrfK, identity), nil
	case domain.MethodConfiguration:
		mapper, err := configmapping.Load(configPath)
		if err != nil {
			return nil, nil, err
		}
		canonical, err := json.Marshal(mapper.Config)
		if err != nil {
			return nil, nil, err
		}
		return mapper, canonical, nil
	default:
		return nil, nil, fmt.Errorf("unsupported analysis method %q", method)
	}
}

func (resolver strategyResolver) semanticStrategy() (semantic.Strategy, []byte, error) {
	if resolver.semanticEmbedder == nil {
		return semantic.Strategy{}, nil, fmt.Errorf("semantic embedder is not configured")
	}
	identityValue := resolver.semanticEmbedder.Identity()
	// Resolver identity must remain stable before and after the first runtime
	// call. Dynamic package/model metadata is added to the final analysis
	// identity by app.Analyzer after retrieval completes.
	identityValue.PythonVersion = ""
	identityValue.SentenceTransformersVersion = ""
	identityValue.ModelArtifactSHA256 = ""
	identityValue.EmbeddingDimension = 0
	identity, err := json.Marshal(identityValue)
	if err != nil {
		return semantic.Strategy{}, nil, err
	}
	return semantic.Strategy{Embedder: resolver.semanticEmbedder}, identity, nil
}

// RRFKEnvironment overrides the RRF constant for fusion and hybrid. It exists
// for sensitivity studies (for example k = 20, 60, 80); unset keeps
// fusion.DefaultRRFK so frozen analysis identities stay unchanged.
const RRFKEnvironment = "BPMN_IMPACT_RRF_K"

// RRFKFromEnvironment returns the configured RRF constant, or
// fusion.DefaultRRFK when the variable is unset.
func RRFKFromEnvironment() (int, error) {
	raw := strings.TrimSpace(os.Getenv(RRFKEnvironment))
	if raw == "" {
		return fusion.DefaultRRFK, nil
	}
	k, err := strconv.Atoi(raw)
	if err != nil || k < 1 || k > 1000 {
		return 0, fmt.Errorf("%s must be an integer between 1 and 1000, got %q", RRFKEnvironment, raw)
	}
	return k, nil
}

func fusionIdentity(method domain.AnalysisMethod, rrfK int, semanticIdentity []byte) []byte {
	identity, _ := json.Marshal(struct {
		Method   domain.AnalysisMethod `json:"method"`
		Fusion   string                `json:"fusion"`
		RRFK     int                   `json:"rrf_k"`
		Semantic json.RawMessage       `json:"semantic"`
	}{method, "reciprocal-rank-fusion-v2-full-pool", rrfK, semanticIdentity})
	return identity
}
