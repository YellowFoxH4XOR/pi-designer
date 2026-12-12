package api

import (
	"errors"
	"net/http"

	"github.com/akki/pidesigner/internal/knowledge"
)

// handleSavedReferences lists pinned examples or saves a new one.
func (s *Server) handleSavedReferences(w http.ResponseWriter, r *http.Request) {
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{"references": s.Knowledge.SavedReferences()})
		return
	}
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req struct {
		Title, URL, Source, Note, Preview string
	}
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ref, err := s.Knowledge.SaveReference(req.Title, req.URL, req.Source, req.Note, req.Preview)
	if err != nil {
		if errors.Is(err, knowledge.ErrInvalidSavedReference) {
			writeErr(w, http.StatusBadRequest, err.Error())
		} else {
			writeErr(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusCreated, ref)
}

// handleSavedReferenceDelete removes a pinned example and its local preview.
func (s *Server) handleSavedReferenceDelete(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	if err := s.Knowledge.DeleteSavedReference(r.PathValue("id")); err != nil {
		if errors.Is(err, knowledge.ErrSavedReferenceNotFound) {
			writeErr(w, http.StatusNotFound, err.Error())
		} else {
			writeErr(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleSavedReferencePreview serves only a raster the user explicitly pinned
// and permitted; saved URLs are never fetched.
func (s *Server) handleSavedReferencePreview(w http.ResponseWriter, r *http.Request) {
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	raw, mime, err := s.Knowledge.SavedPreview(r.PathValue("id"))
	if err != nil {
		if errors.Is(err, knowledge.ErrSavedReferenceNotFound) {
			writeErr(w, http.StatusNotFound, err.Error())
		} else {
			writeErr(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
