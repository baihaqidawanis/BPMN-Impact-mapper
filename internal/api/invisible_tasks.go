package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/bpmn"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/diff"
)

// invisibleTasks runs the invisible prime task rule book (skip, redo,
// switch) on a before/after BPMN pair for display only, for example as a
// Canvas overlay. It reads no repository and stores nothing.
func (handler Handler) invisibleTasks(writer http.ResponseWriter, request *http.Request) {
	limit := handler.MaxBPMNSize
	if limit <= 0 {
		limit = defaultBPMNBytes
	}
	var body struct {
		BeforeXML string `json:"before_xml"`
		AfterXML  string `json:"after_xml"`
	}
	data, err := io.ReadAll(io.LimitReader(request.Body, 2*limit+4096))
	if err != nil || int64(len(data)) > 2*limit+4095 {
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "TOO_LARGE", "BPMN pair is too large.")
		return
	}
	if err := json.Unmarshal(data, &body); err != nil || body.BeforeXML == "" || body.AfterXML == "" {
		writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", "before_xml and after_xml are required.")
		return
	}
	before, err := bpmn.Parse([]byte(body.BeforeXML), bpmn.Limits{})
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "INVALID_BPMN", "Baseline BPMN could not be parsed.")
		return
	}
	after, err := bpmn.Parse([]byte(body.AfterXML), bpmn.Limits{})
	if err != nil {
		writeAPIError(writer, http.StatusUnprocessableEntity, "INVALID_BPMN", "New BPMN could not be parsed.")
		return
	}
	tasks := diff.DetectInvisibleTasks(before, after)
	if tasks == nil {
		tasks = []diff.DetectedInvisibleTask{}
	}
	candidates := diff.NonFreeChoiceCandidates(before, after)
	if candidates == nil {
		candidates = []diff.NonFreeChoiceCandidate{}
	}
	writeJSON(writer, http.StatusOK, map[string]any{"policy": diff.InvisibleRuleVersion(), "tasks": tasks, "nfc_candidates": candidates})
}
