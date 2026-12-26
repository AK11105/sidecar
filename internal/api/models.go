package api

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/AK11105/sidecar/internal/core"
)

type modelEntry struct {
	ID          string `json:"id"`
	Object      string `json:"object"`       // OpenAI shape
	Type        string `json:"type"`         // Claude shape
	DisplayName string `json:"display_name"` // Claude shape
	CreatedAt   string `json:"created_at"`   // Claude shape
	OwnedBy     string `json:"owned_by"`     // OpenAI shape
	Harness     string `json:"harness"`      // Sidecar: "cli" or "raw"
}

// handleModels lists every adapter's models and every preset, in a body
// that both the Anthropic and OpenAI SDKs can read.
func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	names := s.Router.Adapters()
	lists := make([][]core.ModelInfo, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Add(1)
		go func(i int, a core.Adapter) {
			defer wg.Done()
			if ms, err := a.Models(ctx); err == nil {
				lists[i] = ms
			}
		}(i, s.Router.Adapter(n))
	}
	wg.Wait()
	created := "1970-01-01T00:00:00Z"
	var data []modelEntry
	for i, ms := range lists {
		for _, m := range ms {
			data = append(data, modelEntry{ID: m.ID, Object: "model", Type: "model", DisplayName: m.ID,
				CreatedAt: created, OwnedBy: names[i], Harness: m.Harness})
		}
	}
	for _, p := range s.Router.Presets() {
		data = append(data, modelEntry{ID: "preset/" + p, Object: "model", Type: "model", DisplayName: "preset/" + p,
			CreatedAt: created, OwnedBy: "preset", Harness: "preset"})
	}
	if data == nil {
		data = []modelEntry{}
	}
	body := map[string]any{"object": "list", "data": data, "has_more": false, "first_id": nil, "last_id": nil}
	if len(data) > 0 {
		body["first_id"], body["last_id"] = data[0].ID, data[len(data)-1].ID
	}
	writeJSON(w, http.StatusOK, body)
}
