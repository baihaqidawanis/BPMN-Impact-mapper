package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/agentjobs"
)

// agentMemory shows which models the model server holds in GPU memory (GET)
// and frees this server's models now (POST). Freeing goes through the model
// server's API; no process is stopped.
func (h Handler) agentMemory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeAPIError(w, 405, "METHOD_NOT_ALLOWED", "Use GET or POST.")
		return
	}
	if h.Agents == nil {
		writeAPIError(w, 503, "AGENTS_DISABLED", "Start the backend with --agent-model first.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if r.Method == http.MethodPost {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			writeAPIError(w, 400, "INVALID_REQUEST", "Send a same-origin request.")
			return
		}
		freed, err := h.Agents.FreeModelMemory(ctx)
		switch {
		case errors.Is(err, agentjobs.ErrBusy):
			writeAPIError(w, 409, "AGENT_BUSY", "A review is running. Stop it or wait for it to finish before freeing the model.")
			return
		case errors.Is(err, agentjobs.ErrConfiguration):
			writeAPIError(w, 503, "MEMORY_UNAVAILABLE", "This backend has no model runtime.")
			return
		case err != nil:
			writeAPIError(w, 503, "MODEL_SERVER_UNAVAILABLE", "The model server did not answer. Check the VPN and the SSH tunnel.")
			return
		}
		view, err := h.Agents.ModelMemory(ctx)
		if err != nil {
			writeJSON(w, 200, map[string]any{"freed": freed})
			return
		}
		writeJSON(w, 200, map[string]any{"freed": freed, "memory": view})
		return
	}
	view, err := h.Agents.ModelMemory(ctx)
	switch {
	case errors.Is(err, agentjobs.ErrConfiguration):
		writeAPIError(w, 503, "MEMORY_UNAVAILABLE", "This backend has no model runtime.")
		return
	case err != nil:
		writeAPIError(w, 503, "MODEL_SERVER_UNAVAILABLE", "The model server did not answer. Check the VPN and the SSH tunnel.")
		return
	}
	writeJSON(w, 200, view)
}
