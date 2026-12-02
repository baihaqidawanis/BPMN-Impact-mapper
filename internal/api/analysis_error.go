package api

import (
	"context"
	"errors"
	"strings"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/semantic"
)

// Classify stages without returning source excerpts, local paths, or subprocess output.
func analysisFailureMessage(err error) string {
	if errors.Is(err, errRepositoryNotAllowed) {
		return err.Error()
	}
	if errors.Is(err, semantic.ErrRuntimeMemory) {
		return "The local semantic model ran out of memory. Close other heavy workloads and retry, or explicitly select BM25. No fallback result was substituted."
	}
	if errors.Is(err, semantic.ErrInputLimit) {
		return "The semantic input is too large. Narrow the repository input or use BM25. Reducing Top-K alone does not reduce the embedding corpus."
	}
	if errors.Is(err, semantic.ErrRuntimeWorker) {
		return "The local semantic worker stopped unexpectedly. Check available memory and the backend log, then retry; BM25 remains available. No fallback result was substituted."
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "Analysis timed out or was cancelled. Retry without method comparison; check the backend log if it repeats."
	}
	message := err.Error()
	for _, stage := range []struct{ prefix, message string }{
		{"inventory repository:", "Repository could not be read. Check the server-local path, permissions, and inventory limits."},
		{"parse old BPMN:", "Baseline BPMN is invalid or exceeds parser limits. Check duplicate IDs and flow references; see the backend log."},
		{"parse new BPMN:", "New BPMN is invalid or exceeds parser limits. Check duplicate IDs and flow references; see the backend log."},
		{"apply ", "Mapping failed after BPMN parsing. Check the backend log for the selected method and local embedding runtime."},
	} {
		if strings.HasPrefix(message, stage.prefix) {
			return stage.message
		}
	}
	return "Analysis could not be completed. Check the backend log for the detailed cause."
}
