package api

import (
	"context"
	"log"
	"net/http"
	"time"
)

func (s *Server) handleReferenceGalleries(w http.ResponseWriter, r *http.Request) {
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	writeJSON(w, http.StatusOK, s.Knowledge.Galleries())
}

// handleReferenceGalleriesRefresh fetches a new index. A failed fetch or
// malformed page is reported, while the last complete snapshot remains stored
// for the next GET and for restart.
func (s *Server) handleReferenceGalleriesRefresh(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin refresh refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	snapshot, err := s.Knowledge.RefreshGalleries(ctx)
	if err != nil {
		log.Printf("reference galleries refresh: %v", err)
		writeErr(w, http.StatusBadGateway, "Could not refresh the gallery index; the last saved list is still available")
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}
