package api

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/akki/pidesigner/internal/knowledge"
)

func (s *Server) handleKnowledge(w http.ResponseWriter, r *http.Request) {
	if s.Knowledge == nil {
		writeErr(w, 503, "design references unavailable")
		return
	}
	s.writeKnowledge(w)
}

// writeKnowledge reports the design references and how much of each component
// library's documentation is available offline.
func (s *Server) writeKnowledge(w http.ResponseWriter) {
	libraries := []knowledge.LibraryStatus{}
	if s.Libraries != nil {
		libraries = s.Libraries.Status()
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": s.Knowledge.List(), "libraries": libraries})
}

func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	} // CLI/MCP callers do not send Origin.
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
}

func (s *Server) handleKnowledgeCheck(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, 503, "design references unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	e, err := s.Knowledge.Check(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, e)
}
func (s *Server) handleKnowledgePreview(w http.ResponseWriter, r *http.Request) {
	if s.Knowledge == nil {
		writeErr(w, 503, "design references unavailable")
		return
	}
	doc, err := s.Knowledge.Preview(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"content": doc})
}
func (s *Server) handleKnowledgeApply(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, 503, "design references unavailable")
		return
	}
	e, err := s.Knowledge.Apply(r.PathValue("id"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, e)
}

func (s *Server) handleKnowledgeRollback(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, 503, "design references unavailable")
		return
	}
	e, err := s.Knowledge.Rollback(r.PathValue("id"))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, e)
}

// handleKnowledgeReference resolves only an approved source selected by the model.
// Missing text is fetched into a hash-verified, unreviewed cache; never installed.
func (s *Server) handleKnowledgeReference(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin request refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	path, status, err := s.Knowledge.Reference(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "design reference unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path, "status": status})
}

// handleKnowledgeSync refreshes every approved text reference now, the same
// way the startup and daily sync does. Per-source failures are reported in
// each source's state; the response is the updated list.
func (s *Server) handleKnowledgeSync(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin update refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	var wg sync.WaitGroup
	wg.Go(func() { _ = s.Knowledge.Sync(ctx) })
	if s.Libraries != nil {
		wg.Go(func() { _ = s.Libraries.SyncNow(ctx) })
	}
	wg.Wait()
	s.writeKnowledge(w)
}
