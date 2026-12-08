package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agenttools"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/api"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/filestore"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/ingest"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/llm"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/repoupload"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/semantic"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/wiring"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
}

func run(arguments []string) error {
	wiring.InstallInvisibleTaskRuleBook()
	flags := flag.NewFlagSet("bpmn-impact-mapper-server", flag.ContinueOnError)
	address := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDirectory := flags.String("data-dir", ".data", "local report and temporary artifact directory")
	analysisTimeout := flags.Duration("analysis-timeout", 10*time.Minute, "maximum duration for one HTTP analysis")
	maxRequestBytes := flags.Int64("max-request-bytes", 20<<20, "maximum multipart request bytes")
	maxBPMNBytes := flags.Int64("max-bpmn-bytes", 8<<20, "maximum bytes per uploaded BPMN file")
	agentModel := flags.String("agent-model", "", "opt-in local Ollama model for Planning")
	analystModel := flags.String("analyst-model", "", "optional fixed Analyst model; falls back to --agent-model")
	plannerModel := flags.String("planner-model", "", "optional fixed Planner model; falls back to --agent-model")
	reviewerModel := flags.String("reviewer-model", "", "optional fixed Reviewer model; falls back to --agent-model")
	agentURL := flags.String("agent-url", "http://127.0.0.1:11435", "local Ollama tunnel URL")
	agentContext := flags.Int("agent-context", 32768, "agent context tokens (maximum 32768; only used with --agent-model)")
	agentThink := flags.Bool("agent-think", false, "opt-in thinking for a local model advertising thinking capability; requires a fresh agent session")
	agentReviewComparisons := flags.Bool("agent-review-comparisons", false, "experimental evidence/implementation comparison audit; not validated for automatic sign-off")
	agentReviewJSON := flags.Bool("agent-review-json", false, "experimental explicit-schema JSON Reviewer with file reviews plus final contract check")
	agentOutput := flags.Int("agent-output", 4096, "maximum agent output tokens, including thinking (32-8192)")
	agentSeed := flags.Int("agent-seed", -1, "optional non-negative sampling seed override (e.g. 42, 43, 44); -1 uses profile default")
	agentParallel := flags.Int("agent-parallel", 1, "Ultra Light file strategy: BPMN changes analysed at once (1-4); use >1 only when the Ollama server runs requests in parallel (OLLAMA_NUM_PARALLEL)")
	agentStrategy := flags.String("agent-strategy", planning.StrategyFast, "default Ultra Light strategy when the UI does not choose one: detailed (one batch per BPMN change), standard (each source file planned once) or fast (source read before a single Analyst turn, review without correction)")
	agentKeepAlive := flags.String("agent-keep-alive", llm.DefaultKeepAlive, "how long Ollama keeps the agent model in GPU memory after this program's last request (0s to 24h; never forever)")
	agentIdleUnload := flags.Duration("agent-idle-unload", time.Minute, "free the agent and query-bridge models from GPU memory this long after the last review ends, unless a new review starts; 0 leaves it to --agent-keep-alive")
	foldRetargets := flags.Bool("agent-fold-retargets", false, "fold a sequence flow whose only change is a new target that was itself added into that element (fewer agent targets; changes the context ID)")
	patternRules := flags.String("pattern-rules", "on", "pattern-specific Skip/Redo/Switch/NFC detectors and guards: on, or off for ablation runs")
	tauContext := flags.String("tau-context", "on", "invisible prime task (τ) labels in the BPMN change context: on, or off to reproduce analyses made without the rule book; BPMN_IMPACT_TAU_CONTEXT=0 also turns it off")
	queryBridge := flags.String("query-bridge", "on", "map BPMN labels to the repository's code words with the --agent-model before retrieval: on, or off for ablation runs (needs --agent-model)")
	pairedFiles := flags.String("paired-files", "on", "add the test of a ranked file and the code of a ranked test to the planner's candidates: on, or off for ablation runs")
	agentProfile := flags.String("agent-profile", "baseline", "generation profile: baseline or coding (explicit sampling options)")
	analystProfile := flags.String("analyst-profile", "", "optional Analyst profile; falls back to --agent-profile")
	plannerProfile := flags.String("planner-profile", "", "optional Planner profile; falls back to --agent-profile")
	reviewerProfile := flags.String("reviewer-profile", "", "optional Reviewer profile; falls back to --agent-profile")
	analystThinking := flags.String("analyst-thinking", "inherit", "Analyst reasoning mode: inherit, on or off")
	plannerThinking := flags.String("planner-thinking", "inherit", "Planner reasoning mode: inherit, on or off")
	reviewerThinking := flags.String("reviewer-thinking", "inherit", "Reviewer reasoning mode: inherit, on or off")
	uploadDirectory := flags.String("upload-dir", "", "directory for uploaded ZIP repository snapshots (default <data-dir>/repositories)")
	maxArchiveMB := flags.Int64("max-archive-mb", 200, "maximum uploaded repository ZIP size in MiB; 0 disables uploads")
	maxExtractedMB := flags.Int64("max-extracted-mb", 1024, "maximum extracted size of one uploaded repository in MiB")
	allowLocalRepos := flags.Bool("allow-local-repos", true, "accept any server-local repository path; set false on shared deployments so only uploads and --repository-roots are analysable")
	repositoryRoots := flags.String("repository-roots", "", "optional list of extra directories (separated by the OS path list separator) whose repositories are analysable when --allow-local-repos=false")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}
	if *analysisTimeout <= 0 || *maxRequestBytes <= 0 || *maxBPMNBytes <= 0 {
		return errors.New("timeouts and byte limits must be positive")
	}
	keepAlive, err := llm.ParseKeepAlive(*agentKeepAlive)
	if err != nil {
		return fmt.Errorf("--agent-keep-alive: %w", err)
	}
	if *agentIdleUnload < 0 {
		return errors.New("--agent-idle-unload must be 0 or positive")
	}
	overrides, err := agentRoleOverrides(
		map[planning.AgentRole]string{planning.Analyst: *analystModel, planning.Planner: *plannerModel, planning.Reviewer: *reviewerModel},
		map[planning.AgentRole]string{planning.Analyst: *analystProfile, planning.Planner: *plannerProfile, planning.Reviewer: *reviewerProfile},
		map[planning.AgentRole]string{planning.Analyst: *analystThinking, planning.Planner: *plannerThinking, planning.Reviewer: *reviewerThinking},
	)
	if err != nil {
		return err
	}
	hasRoleOverrides := len(overrides) > 0
	if *agentModel == "" && hasRoleOverrides {
		return errors.New("role model overrides require an explicit --agent-model fallback")
	}
	root, err := filepath.Abs(*dataDirectory)
	if err != nil {
		return fmt.Errorf("resolve data directory: %w", err)
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	var uploads *repoupload.Store
	if *maxArchiveMB > 0 {
		dir := *uploadDirectory
		if dir == "" {
			dir = filepath.Join(root, "repositories")
		}
		if dir, err = filepath.Abs(dir); err != nil {
			return fmt.Errorf("resolve upload directory: %w", err)
		}
		limits := repoupload.Limits{}
		limits.ArchiveBytes = *maxArchiveMB << 20
		if *maxExtractedMB > 0 {
			limits.ExtractedBytes = *maxExtractedMB << 20
		}
		uploads = &repoupload.Store{Root: dir, Limits: limits}
	}
	policy := api.RepositoryPolicy{LocalPathsDisabled: !*allowLocalRepos}
	for _, r := range filepath.SplitList(*repositoryRoots) {
		if r = strings.TrimSpace(r); r != "" {
			policy.Roots = append(policy.Roots, r)
		}
	}
	if policy.LocalPathsDisabled && uploads == nil && len(policy.Roots) == 0 {
		return errors.New("--allow-local-repos=false needs uploads (--max-archive-mb > 0) or --repository-roots")
	}
	embedder := semantic.NewPythonEmbedderFromEnvironment()
	base, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var agents *agentjobs.Service
	if *agentModel != "" {
		if *agentSeed < -1 {
			return errors.New("--agent-seed must be -1 (profile default) or >= 0")
		}
		var explicitSeed *int
		if *agentSeed >= 0 {
			seedVal := *agentSeed
			explicitSeed = &seedVal
		}
		config := llm.OllamaAgentConfig{BaseURL: *agentURL, Model: *agentModel, ContextSize: *agentContext, Think: *agentThink, ReviewComparisons: *agentReviewComparisons, ReviewJSONMode: *agentReviewJSON, MaxOutput: *agentOutput, Profile: *agentProfile, Seed: explicitSeed, KeepAlive: keepAlive}
		config.OnInference = func(m llm.InferenceMetric) {
			log.Printf("agent inference role=%s model=%q profile=%s thinking=%t outcome=%s duration_ms=%d load_ms=%d input_tokens=%d generated_tokens=%d", m.Role, m.Model, m.Profile, m.Think, m.Outcome, m.Milliseconds, m.LoadMilliseconds, m.PromptTokens, m.GeneratedTokens)
		}
		var model llm.PreparedAgent
		if hasRoleOverrides {
			model, err = llm.NewOllamaRoleRouter(config, overrides)
		} else {
			model, err = llm.NewOllamaAgent(config)
		}
		if err != nil {
			return err
		}
		agents = &agentjobs.Service{Configuration: webAgentConfiguration(config, overrides), Model: model, Sessions: filestore.AgentSessionStore{Root: filepath.Join(root, "agent-sessions")}, Plans: filestore.PlanStore{Root: filepath.Join(root, "plans")}, Base: base, Source: func(ctx context.Context, repo string) (agentjobs.Snapshot, error) {
			if err := agenttools.CheckOutputBoundary(repo, root); err != nil {
				return nil, err
			}
			return agenttools.New(ctx, repo, ingest.Options{})
		}}
		agents.LogError = func(err error) { log.Printf("agent session error: %v", err) }
		agents.LogInfo = func(message string) { log.Print(message) }
		agents.MapperBuild = mapperBuild()
		runtime, err := llm.NewOllamaRuntime(*agentURL)
		if err != nil {
			return err
		}
		agents.Runtime = ollamaMemory{runtime}
		agents.KeepAlive = keepAlive
		agents.IdleUnload = *agentIdleUnload
		log.Printf("model memory: keep-alive=%s idle-unload=%s (unloads through the Ollama API; no process is stopped)", keepAlive, *agentIdleUnload)
		if !planning.ValidStrategy(*agentStrategy) {
			return errors.New("--agent-strategy must be detailed, standard or fast")
		}
		agents.DefaultStrategy = *agentStrategy
		log.Printf("ultra light default strategy=%s protocol=%s", *agentStrategy, planning.UltraLightProtocol(*agentStrategy))
		if *agentParallel < 1 || *agentParallel > planning.MaxAnalystParallel {
			return fmt.Errorf("--agent-parallel must be between 1 and %d", planning.MaxAnalystParallel)
		}
		agents.AnalystParallel = *agentParallel
		if *agentParallel > 1 {
			log.Printf("analyst parallel=%d (requires OLLAMA_NUM_PARALLEL >= %d on the model server)", *agentParallel, *agentParallel)
		}
		switch *patternRules {
		case "on":
		case "off":
			agents.DisablePatternRules = true
			log.Printf("pattern rules disabled (ablation run)")
		default:
			return errors.New("--pattern-rules must be on or off")
		}
		if *foldRetargets {
			agents.GroupRetargetFlows = true
			log.Printf("agent targets: flows retargeted to added elements are folded into those elements")
		}
		agents.DetectRevision = func(repo string) string {
			if rev := ingest.DetectGitRevision(repo); rev != "" {
				return rev
			}
			if uploads != nil {
				return uploads.RevisionFor(repo)
			}
			return ""
		}
		log.Printf("mapper build commit=%q dirty=%s source=%s", agents.MapperBuild.Commit, agents.MapperBuild.Dirty, agents.MapperBuild.Source)
	}
	analyzer := wiring.NewAnalyzerWithSemanticEmbedder(embedder)
	switch *tauContext {
	case "on":
		analyzer.InvisibleTaskContext = !wiring.InvisibleTaskContextExplicitlyOff()
	case "off":
		analyzer.InvisibleTaskContext = false
	default:
		return errors.New("--tau-context must be on or off")
	}
	log.Printf("invisible task (τ) context=%t", analyzer.InvisibleTaskContext)
	switch *pairedFiles {
	case "on", "off":
		wiring.SetPairedFiles(&analyzer, *pairedFiles == "on")
	default:
		return errors.New("--paired-files must be on or off")
	}
	switch *queryBridge {
	case "on":
		if *agentModel == "" {
			log.Printf("query bridge off: no --agent-model")
			break
		}
		bridge, err := wiring.NewQueryBridge(*agentURL, *agentModel, wiring.DefaultQueryBridgeSeed, *agentContext, keepAlive, filepath.Join(root, "query-bridge-cache"))
		if err != nil {
			return fmt.Errorf("query bridge: %w", err)
		}
		bridge.OnStoreError = func(err error) { log.Printf("query bridge cache: %v", err) }
		analyzer.QueryBridge = bridge
		if agents != nil {
			agents.ExtraModels = append(agents.ExtraModels, *agentModel)
		}
	case "off":
	default:
		return errors.New("--query-bridge must be on or off")
	}
	log.Printf("query bridge=%t paired files=%t", analyzer.QueryBridge != nil, analyzer.PairedFiles != nil)
	var semanticProbe struct {
		sync.Mutex
		ready bool
	}
	handler := api.Handler{
		Library:          filestore.BPMNLibrary{Root: filepath.Join(root, "bpmn-library")},
		Versions:         filestore.NewBPMNVersionStore(filepath.Join(root, "bpmn-versions")),
		Agents:           agents,
		Analyzer:         analyzer,
		Store:            filestore.ReportStore{Root: filepath.Join(root, "analyses")},
		Planner:          planning.Orchestrator{Provider: llm.NoLLMProvider{}},
		PlanStore:        filestore.PlanStore{Root: filepath.Join(root, "plans")},
		TempRoot:         filepath.Join(root, "tmp"),
		MaxRequestSize:   *maxRequestBytes,
		MaxBPMNSize:      *maxBPMNBytes,
		LogError:         func(err error) { log.Printf("request error: %v", err) },
		Uploads:          uploads,
		RepositoryPolicy: policy,
		SemanticCheck: func(ctx context.Context) (string, string, error) {
			identity := embedder.Identity()
			semanticProbe.Lock()
			defer semanticProbe.Unlock()
			if semanticProbe.ready {
				return identity.Provider, identity.Model, nil
			}
			_, err := embedder.Embed(ctx, []string{"semantic runtime readiness"})
			semanticProbe.ready = err == nil
			return identity.Provider, identity.Model, err
		},
	}
	server := &http.Server{
		Addr:              *address,
		Handler:           withTimeout(handler, *analysisTimeout),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      *analysisTimeout + 15*time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownComplete := make(chan struct{})
	go func() {
		<-base.Done()
		shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownContext); err != nil {
			log.Printf("graceful shutdown: %v", err)
		}
		if agents != nil {
			if err := agents.Wait(shutdownContext); err != nil {
				log.Printf("agent shutdown: %v", err)
			}
			// Free this server's models so closing the program frees GPU memory.
			if freed, err := agents.FreeModelMemory(shutdownContext); err != nil {
				log.Printf("model memory at shutdown: %v", err)
			} else if len(freed) > 0 {
				log.Printf("model memory freed at shutdown: %s", strings.Join(freed, ", "))
			}
		}
		close(shutdownComplete)
	}()

	log.Printf("BPMN Impact Mapper API listening on http://%s", *address)
	err = server.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-shutdownComplete
	return nil
}

func withTimeout(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx, cancel := context.WithTimeout(request.Context(), timeout)
		defer cancel()
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

// mapperBuild prefers the `go build` vcs stamp. A `go run` binary has none, so
// the commit falls back to .git/HEAD while dirty stays "unknown": use a
// `go build` binary for evaluation runs.
func mapperBuild() planning.MapperBuild {
	build := planning.StampedMapperBuild()
	if build.Commit == "" {
		if commit := ingest.DetectGitRevision("."); commit != "" {
			build.Commit = commit
			build.Source = planning.MapperBuildHeadFallback
			build.Dirty = planning.MapperDirtyUnknown
		}
	}
	return build
}
