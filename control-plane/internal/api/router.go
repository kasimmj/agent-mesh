// Package api exposes the orchestrator over HTTP.
package api

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/kasimmj/agent-mesh/control-plane/internal/orchestrator"
	"github.com/kasimmj/agent-mesh/control-plane/internal/registry"
	"github.com/kasimmj/agent-mesh/control-plane/internal/workflow"
)

// NewRouter builds the HTTP router.
func NewRouter(orch *orchestrator.Orchestrator, reg *registry.Registry) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/agents", listAgents(reg))
	mux.HandleFunc("/workflows", submitWorkflow(orch))
	return mux
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func listAgents(reg *registry.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reg.All())
	}
}

func submitWorkflow(orch *orchestrator.Orchestrator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		wf, err := workflow.Parse(body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		runID, err := orch.Submit(r.Context(), wf, nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"run_id": runID})
	}
}
