package api

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/akki/pidesigner/internal/model"
)

// ErrProjectBusy rejects changing a project that is being deleted or restored.
var ErrProjectBusy = errors.New("This project is being changed. Try again in a moment.")

// DeleteProject removes a project and everything πDesigner keeps for it: the
// database rows (conversations, messages, runs and their activity cascade),
// the project files, its preview renders, its version history and each
// conversation's pi session.
// No terminal can open in the project while it is being deleted.
func (r *Runner) DeleteProject(proj model.Project) error {
	r.mu.Lock()
	if r.active[proj.ID] {
		r.mu.Unlock()
		return ErrTerminalOpen
	}
	if r.deleting[proj.ID] {
		r.mu.Unlock()
		return errors.New("this project is already being deleted")
	}
	r.deleting[proj.ID] = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.deleting, proj.ID)
		r.mu.Unlock()
	}()

	// A running dev server has its working directory inside the project.
	if r.cfg.DevServers != nil {
		r.cfg.DevServers.Stop(proj.ID)
	}

	// Keep the row (and its unique slug) until every directory is removed.
	// A concurrent create must not reuse the path while RemoveAll is running.
	convs, err := r.store.ListConversations(proj.ID)
	if err != nil {
		return err
	}

	dirs := []string{proj.Dir}
	if r.cfg.RenderDir != "" {
		dirs = append(dirs, filepath.Join(r.cfg.RenderDir, proj.ID))
	}
	if r.cfg.SessionDir != "" {
		for _, c := range convs {
			dirs = append(dirs, filepath.Join(r.cfg.SessionDir, c.ID))
		}
	}
	var errs []error
	for _, dir := range dirs {
		if err := os.RemoveAll(dir); err != nil {
			errs = append(errs, err)
		}
	}
	if r.cfg.Versions != nil {
		if err := r.cfg.Versions.Delete(proj.ID); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("delete project files (project retained for retry): %w", err)
	}
	if r.cfg.Terminals != nil {
		r.cfg.Terminals.Forget(proj.ID)
	}
	return r.store.DeleteProject(proj.ID)
}

// projectDeleting reports whether the project is being deleted.
func (r *Runner) projectDeleting(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deleting[id]
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	proj, _, ok := s.resolveProject(w, r)
	if !ok {
		return
	}
	// Other routes accept names and unique substrings; a destructive call
	// must name exactly one project.
	if proj.ID != r.PathValue("id") {
		writeErr(w, http.StatusBadRequest, "Deleting a project requires its exact id ("+proj.ID+").")
		return
	}
	// The directory comes from the database; never recursively remove a path
	// outside the workspace's project root.
	if !insideDir(s.ProjectRoot, proj.Dir) {
		writeErr(w, http.StatusInternalServerError, "The project directory is outside the workspace; nothing was deleted.")
		return
	}
	if err := s.Runner.DeleteProject(proj); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, ErrTerminalOpen) {
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
		return
	}
	s.forgetProject(proj.ID)
	writeJSON(w, http.StatusOK, map[string]any{"deleted": proj.ID})
}

// forgetProject drops daemon state that refers to a deleted project.
func (s *Server) forgetProject(id string) {
	s.Hub.Unwatch(id)
	s.activeMu.Lock()
	if s.activeProject == id {
		s.activeProject = ""
	}
	s.activeMu.Unlock()
}

// insideDir reports whether path is strictly below root.
func insideDir(root, path string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
