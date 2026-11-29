package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmnver"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/report"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/reportstore"
)

func (h Handler) bpmnVersions(w http.ResponseWriter, r *http.Request) {
	if h.Versions == nil {
		writeAPIError(w, http.StatusServiceUnavailable, "VERSIONS_UNAVAILABLE", "BPMN version history is not configured.")
		return
	}
	const base = "/api/v1/bpmn-versions"
	path := r.URL.Path
	switch {
	case path == base+"/processes" && r.Method == http.MethodGet:
		h.listVersionProcesses(w)
	case path == base+"/processes" && r.Method == http.MethodPost:
		h.createVersionProcess(w, r)
	case path == base+"/versions" && r.Method == http.MethodPost:
		h.saveBPMNVersion(w, r)
	case strings.HasPrefix(path, base+"/versions/") && r.Method == http.MethodGet:
		h.getBPMNVersion(w, strings.TrimPrefix(path, base+"/versions/"))
	case path == base+"/compare" && r.Method == http.MethodPost:
		h.compareBPMNVersions(w, r)
	case path == base+"/link-analysis" && r.Method == http.MethodPost:
		h.linkAnalysisToVersions(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h Handler) listVersionProcesses(w http.ResponseWriter) {
	processes, err := h.Versions.ListProcesses()
	if err != nil {
		h.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"processes": processes})
}

func (h Handler) createVersionProcess(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	defer r.Body.Close()
	var input struct {
		Repository     string `json:"repository"`
		RepositoryPath string `json:"repository_path,omitempty"`
		ProcessName    string `json:"process_name"`
		Level          *int   `json:"level,omitempty"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid process payload.")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Request must contain one JSON object.")
		return
	}
	proc, err := h.Versions.CreateProcess(input.Repository, input.RepositoryPath, input.ProcessName, input.Level)
	if errors.Is(err, bpmnver.ErrInvalidInput) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, proc)
}

func (h Handler) saveBPMNVersion(w http.ResponseWriter, r *http.Request) {
	maxReq := h.MaxRequestSize
	if maxReq <= 0 {
		maxReq = defaultRequestBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxReq)
	defer r.Body.Close()
	var input bpmnver.SaveVersionInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&input); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_VERSION", "Invalid or oversized BPMN version payload.")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_VERSION", "Request must contain one JSON object.")
		return
	}
	res, err := h.Versions.SaveVersion(input)
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Selected process was not found.")
		return
	}
	if errors.Is(err, bpmnver.ErrInvalidInput) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_VERSION", err.Error())
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	status := http.StatusCreated
	if res.Deduplicated {
		status = http.StatusOK
	}
	writeJSON(w, status, res)
}

func (h Handler) getBPMNVersion(w http.ResponseWriter, id string) {
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, &http.Request{})
		return
	}
	ver, err := h.Versions.GetVersion(id)
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "BPMN version not found.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, ver)
}

func (h Handler) compareBPMNVersions(w http.ResponseWriter, r *http.Request) {
	if h.Store == nil {
		h.internalError(w, errors.New("report store is not configured"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	defer r.Body.Close()
	var req struct {
		ProcessID         string `json:"process_id"`
		BeforeVersionID   string `json:"before_version_id"`
		AfterVersionID    string `json:"after_version_id"`
		RepoPath          string `json:"repo_path"`
		RepositoryName    string `json:"repository_name,omitempty"`
		Revision          string `json:"revision,omitempty"`
		Method            string `json:"method,omitempty"`
		TopK              int    `json:"top_k,omitempty"`
		MappingConfigPath string `json:"mapping_config_path,omitempty"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid compare request payload.")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Request must contain one JSON object.")
		return
	}
	req.ProcessID = strings.TrimSpace(req.ProcessID)
	req.BeforeVersionID = strings.TrimSpace(req.BeforeVersionID)
	req.AfterVersionID = strings.TrimSpace(req.AfterVersionID)
	if req.ProcessID == "" || req.BeforeVersionID == "" || req.AfterVersionID == "" {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "process_id, before_version_id, and after_version_id are required.")
		return
	}
	if req.BeforeVersionID == req.AfterVersionID {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Select two different versions to compare.")
		return
	}
	proc, err := h.Versions.GetProcess(req.ProcessID)
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Process was not found.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	beforeVer, err := h.Versions.GetVersion(req.BeforeVersionID)
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Before BPMN version was not found.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	afterVer, err := h.Versions.GetVersion(req.AfterVersionID)
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "After BPMN version was not found.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	if beforeVer.ProcessID != proc.ID || afterVer.ProcessID != proc.ID {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Both selected versions must belong to the same process.")
		return
	}

	temporaryRoot := h.TempRoot
	if temporaryRoot == "" {
		temporaryRoot = os.TempDir()
	}
	if err := os.MkdirAll(temporaryRoot, 0o750); err != nil {
		h.internalError(w, fmt.Errorf("create upload root: %w", err))
		return
	}
	temporaryDirectory, err := os.MkdirTemp(temporaryRoot, "analysis-ver-*")
	if err != nil {
		h.internalError(w, fmt.Errorf("create upload workspace: %w", err))
		return
	}
	defer os.RemoveAll(temporaryDirectory)

	oldPath := filepath.Join(temporaryDirectory, "old_bpmn.bpmn")
	newPath := filepath.Join(temporaryDirectory, "new_bpmn.bpmn")
	if err := os.WriteFile(oldPath, []byte(beforeVer.XML), 0o600); err != nil {
		h.internalError(w, err)
		return
	}
	if err := os.WriteFile(newPath, []byte(afterVer.XML), 0o600); err != nil {
		h.internalError(w, err)
		return
	}

	repoName := strings.TrimSpace(req.RepositoryName)
	if repoName == "" {
		repoName = proc.Repository
	}
	fields := map[string]string{
		"repo_path":           strings.TrimSpace(req.RepoPath),
		"repository_name":     repoName,
		"revision":            strings.TrimSpace(req.Revision),
		"method":              strings.TrimSpace(req.Method),
		"mapping_config_path": strings.TrimSpace(req.MappingConfigPath),
	}
	if req.TopK > 0 {
		fields["top_k"] = strconv.Itoa(req.TopK)
	}
	files := map[string]string{
		"old_bpmn": oldPath,
		"new_bpmn": newPath,
	}
	input, err := webRequest(fields, files)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	value, err := h.Analyzer.Analyze(r.Context(), input)
	if err != nil {
		h.log(err)
		writeAPIError(w, http.StatusUnprocessableEntity, "ANALYSIS_FAILED", analysisFailureMessage(err))
		return
	}
	if err := h.Store.Save(r.Context(), value); err != nil {
		h.internalError(w, err)
		return
	}
	if storage, ok := h.Store.(reportstore.BPMNStore); ok {
		if e := storage.SaveBPMN(r.Context(), domain.BPMNPair{
			AnalysisID:       value.AnalysisID,
			InputFingerprint: value.InputFingerprint,
			BeforeXML:        beforeVer.XML,
			AfterXML:         afterVer.XML,
		}); e != nil {
			h.internalError(w, e)
			return
		}
	}
	if _, linkErr := h.Versions.LinkAnalysis(proc.ID, beforeVer.ID, afterVer.ID, value.AnalysisID, input.RepositoryPath); linkErr != nil {
		h.log(fmt.Errorf("link version analysis: %w", linkErr))
	}

	w.Header().Set("Location", "/api/v1/analyses/"+value.AnalysisID)
	data, err := report.JSON(value)
	if err != nil {
		h.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(data)
}

func (h Handler) linkAnalysisToVersions(w http.ResponseWriter, r *http.Request) {
	if h.Store == nil {
		h.internalError(w, errors.New("report store is not configured"))
		return
	}
	storage, ok := h.Store.(reportstore.BPMNStore)
	if !ok {
		writeAPIError(w, http.StatusUnprocessableEntity, "BPMN_NOT_SAVED", "Saved BPMN inputs are not available in this store.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	defer r.Body.Close()
	var req struct {
		AnalysisID     string `json:"analysis_id"`
		ProcessID      string `json:"process_id,omitempty"`
		Repository     string `json:"repository,omitempty"`
		RepositoryPath string `json:"repository_path,omitempty"`
		ProcessName    string `json:"process_name,omitempty"`
		BeforeLabel    string `json:"before_label,omitempty"`
		AfterLabel     string `json:"after_label,omitempty"`
		BeforeNote     string `json:"before_note,omitempty"`
		AfterNote      string `json:"after_note,omitempty"`
		Level          *int   `json:"level,omitempty"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid link-analysis payload.")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "Request must contain one JSON object.")
		return
	}
	req.AnalysisID = strings.TrimSpace(req.AnalysisID)
	if req.AnalysisID == "" {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", "analysis_id is required.")
		return
	}
	savedReport, err := h.Store.Get(r.Context(), req.AnalysisID)
	if errors.Is(err, reportstore.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Saved analysis was not found.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	pair, err := storage.GetBPMN(r.Context(), savedReport.AnalysisID)
	if errors.Is(err, reportstore.ErrNotFound) {
		writeAPIError(w, http.StatusUnprocessableEntity, "BPMN_NOT_SAVED", "This older saved analysis has no stored BPMN XML files.")
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	repo := strings.TrimSpace(req.Repository)
	if repo == "" && strings.TrimSpace(req.ProcessID) == "" {
		repo = strings.TrimSpace(savedReport.Repository.Name)
	}
	beforeNote := strings.TrimSpace(req.BeforeNote)
	if beforeNote == "" {
		beforeNote = fmt.Sprintf("Linked Before BPMN from saved analysis %s", savedReport.AnalysisID[:8])
	}
	afterNote := strings.TrimSpace(req.AfterNote)
	if afterNote == "" {
		afterNote = fmt.Sprintf("Linked After BPMN from saved analysis %s", savedReport.AnalysisID[:8])
	}
	beforeRes, err := h.Versions.SaveVersion(bpmnver.SaveVersionInput{
		ProcessID:      req.ProcessID,
		Repository:     repo,
		RepositoryPath: req.RepositoryPath,
		ProcessName:    req.ProcessName,
		Label:          req.BeforeLabel,
		Note:           beforeNote,
		Level:          req.Level,
		FileName:       "before.bpmn",
		XML:            pair.BeforeXML,
	})
	if errors.Is(err, bpmnver.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "Selected process was not found.")
		return
	}
	if errors.Is(err, bpmnver.ErrInvalidInput) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	afterRes, err := h.Versions.SaveVersion(bpmnver.SaveVersionInput{
		ProcessID:      beforeRes.Process.ID,
		RepositoryPath: req.RepositoryPath,
		Label:          req.AfterLabel,
		Note:           afterNote,
		Level:          req.Level,
		FileName:       "after.bpmn",
		XML:            pair.AfterXML,
	})
	if errors.Is(err, bpmnver.ErrInvalidInput) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	if err != nil {
		h.internalError(w, err)
		return
	}
	updatedProc, err := h.Versions.LinkAnalysis(beforeRes.Process.ID, beforeRes.Version.ID, afterRes.Version.ID, savedReport.AnalysisID, req.RepositoryPath)
	if err != nil {
		h.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"process":             updatedProc,
		"before_version":      beforeRes.Version,
		"after_version":       afterRes.Version,
		"before_deduplicated": beforeRes.Deduplicated,
		"after_deduplicated":  afterRes.Deduplicated,
	})
}
