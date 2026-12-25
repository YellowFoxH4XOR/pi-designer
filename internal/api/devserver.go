package api

import (
	"net/http"

	"github.com/akki/pidesigner/internal/devserver"
)

// handleDevServer reports the project's live app preview, starting the Vite
// dev server when the app is ready. Projects without a Vite app are "none".
func (s *Server) handleDevServer(w http.ResponseWriter, r *http.Request) {
	proj, _, ok := s.resolveProject(w, r)
	if !ok {
		return
	}
	if s.DevServers == nil {
		writeJSON(w, http.StatusOK, devserver.Status{State: devserver.StateNone})
		return
	}
	if s.Runner.projectDeleting(proj.ID) {
		writeErr(w, http.StatusConflict, "this project is being deleted")
		return
	}
	status := s.DevServers.Status(proj.ID, proj.Dir)
	// A delete that began after the check above must not be left with a dev
	// server it has already finished stopping.
	if s.Runner.projectDeleting(proj.ID) {
		s.DevServers.Stop(proj.ID)
		writeErr(w, http.StatusConflict, "this project is being deleted")
		return
	}
	writeJSON(w, http.StatusOK, status)
}
