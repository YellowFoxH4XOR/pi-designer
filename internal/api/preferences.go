package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"

	"github.com/akki/pidesigner/internal/agents"
)

type preferences struct {
	// Agent is an id from internal/agents, or "" to pick an installed one.
	Agent string `json:"agent"`
}

// Keep preferences in the workspace, not origin-scoped localStorage: the Mac
// app binds a fresh loopback port on every launch.
func (s *Server) handlePreferences(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(filepath.Dir(s.ProjectRoot), "preferences.json")
	p := s.loadPreferences()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, p)
		return
	}
	// Fields the client leaves out keep their saved value.
	if err := decodeBody(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, ok := agents.Lookup(p.Agent); !ok && p.Agent != "" {
		writeErr(w, http.StatusBadRequest, "Unknown agent")
		return
	}
	b, _ := json.Marshal(p)
	// Atomic replacement so a force-quit can't leave a partial settings file.
	temp := path + ".tmp"
	if err := os.WriteFile(temp, b, 0o600); err != nil {
		writeErr(w, 500, "Preferences could not be saved")
		return
	}
	if err := os.Rename(temp, path); err != nil {
		writeErr(w, 500, "Preferences could not be saved")
		return
	}
	writeJSON(w, http.StatusOK, p)
}
