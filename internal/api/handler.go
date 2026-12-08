// Package api is the HTTP transport adapter for the analysis application.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/app"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnlib"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnver"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/mapping"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planning"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/planstore"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/report"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/reportstore"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/repoupload"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/semantic"
)

const (
	defaultRequestBytes = int64(20 << 20)
	defaultBPMNBytes    = int64(8 << 20)
	maxFieldBytes       = int64(16 << 10)
)

type Handler struct {
	Library        bpmnlib.Store
	Versions       bpmnver.Store
	Agents         *agentjobs.Service
	Analyzer       app.Analyzer
	Store          reportstore.Store
	Planner        planning.Orchestrator
	PlanStore      planstore.Store
	TempRoot       string
	MaxRequestSize int64
	MaxBPMNSize    int64
	LogError       func(error)
	SemanticCheck  func(context.Context) (provider, model string, err error)
	// Uploads stores ZIP repository snapshots; nil disables uploads.
	Uploads *repoupload.Store
	// RepositoryPolicy restricts analysable directories on shared servers.
	RepositoryPolicy RepositoryPolicy
}

func (handler Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	switch {
	case request.URL.Path == "/api/v1/repositories":
		handler.repositories(writer, request)
	case request.URL.Path == "/api/v1/agent-settings" || request.URL.Path == "/api/v1/agent-models":
		handler.agentSettings(writer, request)
	case request.URL.Path == "/api/v1/agent-memory":
		handler.agentMemory(writer, request)
	case request.URL.Path == "/api/v1/bpmn-library" || strings.HasPrefix(request.URL.Path, "/api/v1/bpmn-library/"):
		handler.library(writer, request)
	case strings.HasPrefix(request.URL.Path, "/api/v1/bpmn-versions/"):
		handler.bpmnVersions(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/capabilities/agents/check":
		handler.agentCapability(writer, request)
	case request.Method == http.MethodPost && isAgentStart(request.URL.Path):
		handler.startAgents(writer, request)
	case request.Method == http.MethodGet && isAgentStart(request.URL.Path):
		handler.listAgentSessions(writer, request)
	case request.Method == http.MethodPost && strings.HasPrefix(request.URL.Path, "/api/v1/agent-sessions/") && strings.HasSuffix(request.URL.Path, "/draft-plan"):
		handler.exportAgentDraft(writer, request)
	case request.Method == http.MethodDelete && strings.HasPrefix(request.URL.Path, "/api/v1/agent-sessions/"):
		handler.stopAgents(writer, request)
	case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/agent-sessions/"):
		handler.getAgentSession(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/capabilities/semantic/check":
		handler.checkSemanticRuntime(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/review-packs":
		handler.prepareReviewPack(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/reviews/reconcile":
		handler.reconcileReviews(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/evaluations":
		handler.evaluateReports(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/invisible-tasks":
		handler.invisibleTasks(writer, request)
	case request.Method == http.MethodGet && request.URL.Path == "/api/v1/health":
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	case request.Method == http.MethodGet && request.URL.Path == "/api/v1/analyses":
		handler.listAnalyses(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/analyses":
		handler.createAnalysis(writer, request)
	case request.Method == http.MethodPost && isAnalysisPlansPath(request.URL.Path):
		handler.createPlan(writer, request)
	case request.Method == http.MethodDelete && strings.HasPrefix(request.URL.Path, "/api/v1/analyses/"):
		handler.deleteAnalysis(writer, request)
	case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/analyses/"):
		handler.getAnalysis(writer, request)
	case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/plans/"):
		handler.getPlan(writer, request)
	case request.Method == http.MethodPost && request.URL.Path == "/analyze":
		handler.legacyAnalyze(writer, request)
	default:
		http.NotFound(writer, request)
	}
}

func (handler Handler) checkSemanticRuntime(writer http.ResponseWriter, request *http.Request) {
	type response struct {
		Available bool   `json:"available"`
		Provider  string `json:"provider,omitempty"`
		Model     string `json:"model,omitempty"`
		Message   string `json:"message"`
	}
	if handler.SemanticCheck == nil {
		writeJSON(writer, http.StatusOK, response{Message: "Semantic runtime is not configured on this server."})
		return
	}
	provider, model, err := handler.SemanticCheck(request.Context())
	if filepath.IsAbs(model) {
		model = filepath.Base(model)
	}
	if err != nil {
		handler.log(fmt.Errorf("semantic capability check: %w", err))
		message := "Semantic runtime is unavailable. Select BM25 or configure the local Python embedding model."
		if errors.Is(err, semantic.ErrRuntimeMemory) || errors.Is(err, semantic.ErrInputLimit) {
			message = analysisFailureMessage(err)
		}
		writeJSON(writer, http.StatusOK, response{
			Provider: provider,
			Model:    model,
			Message:  message,
		})
		return
	}
	writeJSON(writer, http.StatusOK, response{
		Available: true,
		Provider:  provider,
		Model:     model,
		Message:   "Offline semantic runtime is ready.",
	})
}

func (handler Handler) listAnalyses(writer http.ResponseWriter, request *http.Request) {
	if handler.Store == nil {
		handler.internalError(writer, errors.New("report store is not configured"))
		return
	}
	values, err := handler.Store.List(request.Context())
	if err != nil {
		handler.internalError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Analyses []domain.ReportSummary `json:"analyses"`
	}{values})
}

func (handler Handler) deleteAnalysis(writer http.ResponseWriter, request *http.Request) {
	if handler.Store == nil {
		handler.internalError(writer, errors.New("report store is not configured"))
		return
	}
	id := strings.TrimPrefix(request.URL.Path, "/api/v1/analyses/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(writer, request)
		return
	}
	if handler.Agents != nil && handler.Agents.IsAnalysisActive(id) {
		writeAPIError(writer, http.StatusConflict, "AGENT_BUSY", "Stop the active AI review for this analysis before deleting it.")
		return
	}
	deleter, ok := handler.Store.(reportstore.Deleter)
	if !ok {
		writeAPIError(writer, http.StatusNotImplemented, "DELETE_UNSUPPORTED", "Deleting saved analyses is not supported by this store.")
		return
	}
	if err := deleter.Delete(request.Context(), id); errors.Is(err, reportstore.ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "NOT_FOUND", "Analysis report not found.")
		return
	} else if err != nil {
		handler.internalError(writer, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

func (handler Handler) createAnalysis(writer http.ResponseWriter, request *http.Request) {
	if handler.Store == nil {
		handler.internalError(writer, errors.New("report store is not configured"))
		return
	}
	maxRequest := handler.MaxRequestSize
	if maxRequest <= 0 {
		maxRequest = defaultRequestBytes
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maxRequest)
	defer request.Body.Close()

	temporaryRoot := handler.TempRoot
	if temporaryRoot == "" {
		temporaryRoot = os.TempDir()
	}
	if err := os.MkdirAll(temporaryRoot, 0o750); err != nil {
		handler.internalError(writer, fmt.Errorf("create upload root: %w", err))
		return
	}
	temporaryDirectory, err := os.MkdirTemp(temporaryRoot, "analysis-*")
	if err != nil {
		handler.internalError(writer, fmt.Errorf("create upload workspace: %w", err))
		return
	}
	defer os.RemoveAll(temporaryDirectory)

	fields, files, err := handler.readMultipart(request, temporaryDirectory)
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	input, err := webRequest(fields, files)
	if err != nil {
		writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	value, err := handler.analyze(request.Context(), input)
	if err != nil {
		handler.log(err)
		writeAPIError(writer, http.StatusUnprocessableEntity, "ANALYSIS_FAILED", analysisFailureMessage(err))
		return
	}
	if err := handler.Store.Save(request.Context(), value); err != nil {
		handler.internalError(writer, err)
		return
	}
	if storage, ok := handler.Store.(reportstore.BPMNStore); ok {
		before, e := os.ReadFile(files["old_bpmn"])
		if e != nil {
			handler.internalError(writer, e)
			return
		}
		after, e := os.ReadFile(files["new_bpmn"])
		if e != nil {
			handler.internalError(writer, e)
			return
		}
		if e := storage.SaveBPMN(request.Context(), domain.BPMNPair{AnalysisID: value.AnalysisID, InputFingerprint: value.InputFingerprint, BeforeXML: string(before), AfterXML: string(after)}); e != nil {
			handler.internalError(writer, e)
			return
		}
	}
	writer.Header().Set("Location", "/api/v1/analyses/"+value.AnalysisID)
	data, err := report.JSON(value)
	if err != nil {
		handler.internalError(writer, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusCreated)
	_, _ = writer.Write(data)
}

func (handler Handler) readMultipart(request *http.Request, temporaryDirectory string) (map[string]string, map[string]string, error) {
	reader, err := request.MultipartReader()
	if err != nil {
		return nil, nil, errors.New("content type must be multipart/form-data")
	}
	fields := map[string]string{}
	files := map[string]string{}
	partCount, related := 0, 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, errors.New("invalid multipart body")
		}
		partCount++
		if partCount > 24+app.MaxRelatedBPMN {
			_ = part.Close()
			return nil, nil, errors.New("too many multipart fields")
		}
		name := part.FormName()
		if name == "" {
			_ = part.Close()
			return nil, nil, errors.New("multipart field name is required")
		}
		if part.FileName() != "" && name == "related_bpmn" {
			related++
			if related > app.MaxRelatedBPMN {
				_ = part.Close()
				return nil, nil, fmt.Errorf("at most %d related BPMN levels are allowed", app.MaxRelatedBPMN)
			}
			directory := filepath.Join(temporaryDirectory, "related", strconv.Itoa(related))
			if err := os.MkdirAll(directory, 0o700); err != nil {
				_ = part.Close()
				return nil, nil, errors.New("create temporary BPMN directory")
			}
			path := filepath.Join(directory, relatedBPMNName(part.FileName()))
			if err := handler.copyBPMN(path, part); err != nil {
				_ = part.Close()
				return nil, nil, err
			}
			files[relatedFilePrefix+strconv.Itoa(related)] = path
		} else if part.FileName() != "" {
			if name != "old_bpmn" && name != "new_bpmn" {
				_ = part.Close()
				return nil, nil, fmt.Errorf("unsupported file field %q", name)
			}
			if files[name] != "" {
				_ = part.Close()
				return nil, nil, fmt.Errorf("duplicate file field %q", name)
			}
			path := filepath.Join(temporaryDirectory, name+".bpmn")
			if err := handler.copyBPMN(path, part); err != nil {
				_ = part.Close()
				return nil, nil, err
			}
			files[name] = path
		} else {
			if !validTextField(name) {
				_ = part.Close()
				return nil, nil, fmt.Errorf("unsupported field %q", name)
			}
			if _, exists := fields[name]; exists {
				_ = part.Close()
				return nil, nil, fmt.Errorf("duplicate field %q", name)
			}
			data, err := io.ReadAll(io.LimitReader(part, maxFieldBytes+1))
			if err != nil {
				_ = part.Close()
				return nil, nil, fmt.Errorf("read field %q", name)
			}
			if int64(len(data)) > maxFieldBytes {
				_ = part.Close()
				return nil, nil, fmt.Errorf("field %q is too large", name)
			}
			fields[name] = strings.TrimSpace(string(data))
		}
		if err := part.Close(); err != nil {
			return nil, nil, errors.New("close multipart field")
		}
	}
	return fields, files, nil
}

func (handler Handler) copyBPMN(path string, source *multipart.Part) error {
	limit := handler.MaxBPMNSize
	if limit <= 0 {
		limit = defaultBPMNBytes
	}
	destination, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return errors.New("create temporary BPMN file")
	}
	written, copyErr := io.Copy(destination, io.LimitReader(source, limit+1))
	closeErr := destination.Close()
	if copyErr != nil || closeErr != nil {
		return errors.New("store uploaded BPMN file")
	}
	if written > limit {
		return fmt.Errorf("BPMN file exceeds %d bytes", limit)
	}
	return nil
}

func webRequest(fields, files map[string]string) (app.Request, error) {
	repositoryPath := strings.TrimSpace(fields["repo_path"])
	if repositoryPath == "" {
		return app.Request{}, errors.New("repo_path is required")
	}
	if files["old_bpmn"] == "" || files["new_bpmn"] == "" {
		return app.Request{}, errors.New("old_bpmn and new_bpmn files are required")
	}
	method := domain.AnalysisMethod(fields["method"])
	if method == "" {
		method = domain.MethodHybrid
	}
	if !method.Valid() {
		return app.Request{}, fmt.Errorf("unsupported method %q", method)
	}
	if method == domain.MethodConfiguration && fields["mapping_config_path"] == "" {
		return app.Request{}, errors.New("mapping_config_path is required for configuration method")
	}
	topK := 10
	if fields["top_k"] != "" {
		value, err := strconv.Atoi(fields["top_k"])
		if err != nil || value < 1 || value > 100 {
			return app.Request{}, errors.New("top_k must be between 1 and 100")
		}
		topK = value
	}
	multiLevel := false
	switch strings.ToLower(strings.TrimSpace(fields["multi_level"])) {
	case "", "false", "0", "off":
	case "true", "1", "on":
		multiLevel = true
	default:
		return app.Request{}, errors.New("multi_level must be true or false")
	}
	var relatedPaths []string
	for index := 1; files[relatedFilePrefix+strconv.Itoa(index)] != ""; index++ {
		relatedPaths = append(relatedPaths, files[relatedFilePrefix+strconv.Itoa(index)])
	}
	if len(relatedPaths) > 0 && !multiLevel {
		return app.Request{}, errors.New("related_bpmn requires multi_level")
	}
	return app.Request{
		RelatedBPMNPaths:  relatedPaths,
		RepositoryPath:    repositoryPath,
		OldBPMNPath:       files["old_bpmn"],
		NewBPMNPath:       files["new_bpmn"],
		RepositoryName:    fields["repository_name"],
		Revision:          fields["revision"],
		Method:            method,
		MappingConfigPath: fields["mapping_config_path"],
		Retrieval:         mapping.Options{TopK: topK},
		MultiLevel:        multiLevel,
	}, nil
}

func validTextField(name string) bool {
	switch name {
	case "repo_path", "repository_name", "revision", "method", "mapping_config_path", "top_k", "multi_level":
		return true
	default:
		return false
	}
}

func (handler Handler) getAnalysis(writer http.ResponseWriter, request *http.Request) {
	if handler.Store == nil {
		handler.internalError(writer, errors.New("report store is not configured"))
		return
	}
	remainder := strings.TrimPrefix(request.URL.Path, "/api/v1/analyses/")
	parts := strings.Split(remainder, "/")
	if len(parts) > 2 || parts[0] == "" {
		http.NotFound(writer, request)
		return
	}
	value, err := handler.Store.Get(request.Context(), parts[0])
	if errors.Is(err, reportstore.ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "NOT_FOUND", "Analysis report was not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, err)
		return
	}
	format := "report.json"
	if len(parts) == 2 {
		format = parts[1]
	}
	switch format {
	case "bpmn-inputs.json":
		storage, ok := handler.Store.(reportstore.BPMNStore)
		if !ok {
			writeAPIError(writer, 404, "BPMN_NOT_SAVED", "BPMN inputs are unavailable; upload the pair and run a new analysis.")
			return
		}
		pair, e := storage.GetBPMN(request.Context(), value.AnalysisID)
		if errors.Is(e, reportstore.ErrNotFound) {
			writeAPIError(writer, 404, "BPMN_NOT_SAVED", "BPMN inputs were not saved for this older report. Upload both files and run analysis again.")
			return
		}
		if e != nil {
			handler.internalError(writer, e)
			return
		}
		writer.Header().Set("Cache-Control", "no-store")
		writeJSON(writer, http.StatusOK, pair)
	case "report.json":
		data, err := report.JSON(value)
		if err != nil {
			handler.internalError(writer, err)
			return
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="impact-report-%s.json"`, value.AnalysisID))
		_, _ = writer.Write(data)
	case "report.md":
		writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="impact-report-%s.md"`, value.AnalysisID))
		_, _ = writer.Write(report.Markdown(value))
	case "planning-context.json":
		data, err := planning.BundleJSON(planning.BuildEvidenceBundle(value, planning.DefaultLimits()))
		if err != nil {
			handler.internalError(writer, err)
			return
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="planning-context-%s.json"`, value.AnalysisID))
		_, _ = writer.Write(data)
	case "plans":
		if handler.PlanStore == nil {
			handler.internalError(writer, errors.New("plan store is not configured"))
			return
		}
		plans, err := handler.PlanStore.ListByAnalysis(request.Context(), value.AnalysisID)
		if err != nil {
			handler.internalError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, struct {
			Plans []planning.PlanSummary `json:"plans"`
		}{plans})
	default:
		http.NotFound(writer, request)
	}
}

func isAnalysisPlansPath(path string) bool {
	parts := strings.Split(strings.TrimPrefix(path, "/api/v1/analyses/"), "/")
	return strings.HasPrefix(path, "/api/v1/analyses/") && len(parts) == 2 && parts[0] != "" && parts[1] == "plans"
}

func (handler Handler) createPlan(writer http.ResponseWriter, request *http.Request) {
	if handler.Store == nil || handler.PlanStore == nil {
		handler.internalError(writer, errors.New("planning stores are not configured"))
		return
	}
	parts := strings.Split(strings.TrimPrefix(request.URL.Path, "/api/v1/analyses/"), "/")
	reportValue, err := handler.Store.Get(request.Context(), parts[0])
	if errors.Is(err, reportstore.ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "NOT_FOUND", "Analysis report was not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, err)
		return
	}
	plan, err := handler.Planner.Run(request.Context(), reportValue)
	if err != nil {
		handler.log(err)
		writeAPIError(writer, http.StatusUnprocessableEntity, "PLANNING_FAILED", "The planning provider could not produce a valid evidence-grounded plan.")
		return
	}
	if err := handler.PlanStore.Save(request.Context(), plan); err != nil {
		handler.internalError(writer, err)
		return
	}
	writer.Header().Set("Location", "/api/v1/plans/"+plan.PlanID)
	writeJSON(writer, http.StatusCreated, plan)
}

func (handler Handler) getPlan(writer http.ResponseWriter, request *http.Request) {
	if handler.PlanStore == nil {
		handler.internalError(writer, errors.New("plan store is not configured"))
		return
	}
	parts := strings.Split(strings.TrimPrefix(request.URL.Path, "/api/v1/plans/"), "/")
	if len(parts) > 2 || parts[0] == "" {
		http.NotFound(writer, request)
		return
	}
	value, err := handler.PlanStore.Get(request.Context(), parts[0])
	if errors.Is(err, planstore.ErrNotFound) {
		writeAPIError(writer, http.StatusNotFound, "NOT_FOUND", "Change plan was not found.")
		return
	}
	if err != nil {
		handler.internalError(writer, err)
		return
	}
	format := "change-plan.json"
	if len(parts) == 2 {
		format = parts[1]
	}
	switch format {
	case "change-plan.json":
		data, err := planning.JSON(value)
		if err != nil {
			handler.internalError(writer, err)
			return
		}
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="change-plan-%s.json"`, value.PlanID))
		_, _ = writer.Write(data)
	case "change-plan.md":
		writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		writer.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="change-plan-%s.md"`, value.PlanID))
		_, _ = writer.Write(planning.Markdown(value))
	default:
		http.NotFound(writer, request)
	}
}

func (handler Handler) legacyAnalyze(writer http.ResponseWriter, request *http.Request) {
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	defer request.Body.Close()
	var input app.Request
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		http.Error(writer, "invalid request", http.StatusBadRequest)
		return
	}
	value, err := handler.analyze(request.Context(), input)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	data, err := report.JSON(value)
	if err != nil {
		http.Error(writer, "encode report", http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(data)
}

func (handler Handler) internalError(writer http.ResponseWriter, err error) {
	handler.log(err)
	writeAPIError(writer, http.StatusInternalServerError, "INTERNAL_ERROR", "The server could not complete the request.")
}

func (handler Handler) log(err error) {
	if handler.LogError != nil {
		handler.LogError(err)
	}
}

func writeAPIError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

const relatedFilePrefix = "related_bpmn:"

var unsafeBPMNName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// relatedBPMNName keeps the uploaded base name (it may carry the model level,
// for example "role-staff-l3-x.bpmn") with only safe characters.
func relatedBPMNName(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.Trim(unsafeBPMNName.ReplaceAllString(base, "-"), ".-")
	if base == "" {
		base = "related"
	}
	if !strings.EqualFold(filepath.Ext(base), ".bpmn") {
		base += ".bpmn"
	}
	if len(base) > 120 {
		base = base[len(base)-120:]
	}
	return base
}
