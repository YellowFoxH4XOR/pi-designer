package api

// Design tools for editor agents (pidesigner-mcp): render a project page,
// and read craft and reference documents. They mirror render_preview in the pi
// extension, so an outside agent gets the same eyes.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/akki/pidesigner/internal/devserver"
	"github.com/akki/pidesigner/internal/project"
)

// renderSlots caps concurrent WebKit renderer processes started by API callers.
var renderSlots = make(chan struct{}, 2)

// modelImageEdge matches MODEL_IMAGE_EDGE in pidesigner.ts.
const modelImageEdge = 1568

type viewportSize struct{ width, height int }

var viewports = map[string]viewportSize{
	"web":     {1440, 900},
	"desktop": {1280, 800},
	"mobile":  {390, 844},
}

type renderRequest struct {
	Path     string `json:"path,omitempty"`
	Viewport string `json:"viewport,omitempty"`
	FullPage bool   `json:"fullPage,omitempty"`
	Slide    int    `json:"slide,omitempty"`
	At       int    `json:"at,omitempty"`
	Wait     int    `json:"wait,omitempty"`
}

// renderReport is the JSON line pidesigner-render prints.
type renderReport struct {
	OK           bool     `json:"ok"`
	Error        string   `json:"error,omitempty"`
	Width        int      `json:"width,omitempty"`
	Height       int      `json:"height,omitempty"`
	ScrollWidth  int      `json:"scrollWidth,omitempty"`
	ScrollHeight int      `json:"scrollHeight,omitempty"`
	OverflowX    bool     `json:"overflowX"`
	Errors       []string `json:"errors"`
	BrokenImages []string `json:"brokenImages"`
	Title        string   `json:"title,omitempty"`
	Seeked       int      `json:"seeked,omitempty"`
}

type inlineImage struct {
	MIMEType string `json:"mimeType"`
	Data     string `json:"data"`
}

// builtPage builds the project's Vite app if it changed and returns the page to
// render: the app's own index.html means its built page.
func builtPage(ctx context.Context, pm *project.Manager, rel string) (abs, clean string, err error) {
	if entry := devserver.Entry(pm.Root()); entry != "" {
		rel = strings.TrimLeft(strings.TrimSpace(rel), "/")
		source := path.Join(path.Dir(path.Dir(entry)), "index.html")
		if rel == "" || path.Clean(rel) == source || path.Clean(rel) == entry {
			if err := devserver.Build(ctx, pm.Root()); err != nil {
				return "", "", err
			}
			rel = entry
		}
	}
	return projectPage(pm, rel)
}

// projectPage resolves a project HTML file to an absolute path, rejecting
// anything (including symlinks) that leaves the project directory.
func projectPage(pm *project.Manager, rel string) (abs, clean string, err error) {
	rel = strings.TrimLeft(strings.TrimSpace(rel), "/")
	if rel == "" {
		rel = "index.html"
	}
	if ext := strings.ToLower(filepath.Ext(rel)); ext != ".html" && ext != ".htm" {
		return "", "", fmt.Errorf("%s is not an HTML file", rel)
	}
	lexical, err := pm.Resolve(rel)
	if err != nil {
		return "", "", err
	}
	root, err := filepath.EvalSymlinks(pm.Root())
	if err != nil {
		return "", "", err
	}
	file, err := filepath.EvalSymlinks(lexical)
	if err != nil {
		return "", "", fmt.Errorf("%s does not exist in the project yet. Write it first", rel)
	}
	if !strings.HasPrefix(file, root+string(filepath.Separator)) {
		return "", "", fmt.Errorf("%s is outside the project", rel)
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("%s is not a file", rel)
	}
	clean, _ = filepath.Rel(root, file)
	return file, filepath.ToSlash(clean), nil
}

// renderPage runs pidesigner-render once and returns its report.
func (r *Runner) renderPage(ctx context.Context, args []string) (renderReport, error) {
	select {
	case renderSlots <- struct{}{}:
		defer func() { <-renderSlots }()
	case <-ctx.Done():
		return renderReport{}, ctx.Err()
	}
	out, _ := exec.CommandContext(ctx, r.cfg.Renderer, args...).Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var report renderReport
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &report); err != nil {
		if ctx.Err() != nil {
			return report, fmt.Errorf("render timed out")
		}
		return report, fmt.Errorf("renderer returned no report")
	}
	if !report.OK {
		return report, fmt.Errorf("render failed: %s", report.Error)
	}
	return report, nil
}

// renderTarget reserves the project's render directory, refusing projects
// that are being deleted.
func (r *Runner) renderTarget(projectID string) (string, error) {
	if r.cfg.Renderer == "" || r.cfg.RenderDir == "" {
		return "", fmt.Errorf("rendering is unavailable: pidesigner-render was not found beside the daemon")
	}
	r.mu.Lock()
	deleting := r.deleting[projectID]
	r.mu.Unlock()
	if deleting {
		return "", fmt.Errorf("project is being deleted")
	}
	dir := filepath.Join(r.cfg.RenderDir, projectID)
	return dir, os.MkdirAll(dir, 0o755)
}

// modelImage returns a JPEG bounded to what a model can usefully see, or the
// original PNG when sips is unavailable.
func modelImage(ctx context.Context, png string) (inlineImage, error) {
	jpeg := strings.TrimSuffix(png, ".png") + ".model.jpg"
	defer os.Remove(jpeg)
	err := exec.CommandContext(ctx, "/usr/bin/sips", "-s", "format", "jpeg", "-s", "formatOptions", "82",
		"-Z", strconv.Itoa(modelImageEdge), png, "--out", jpeg).Run()
	if err == nil {
		if b, err := os.ReadFile(jpeg); err == nil {
			return inlineImage{MIMEType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(b)}, nil
		}
	}
	b, err := os.ReadFile(png)
	if err != nil {
		return inlineImage{}, err
	}
	return inlineImage{MIMEType: "image/png", Data: base64.StdEncoding.EncodeToString(b)}, nil
}

func (s *Server) handleRenderPage(w http.ResponseWriter, r *http.Request) {
	proj, pm, ok := s.resolveProject(w, r)
	if !ok {
		return
	}
	var req renderRequest
	if err := decodeBody(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Viewport == "" {
		req.Viewport = "web"
	}
	vp, known := viewports[req.Viewport]
	switch {
	case !known:
		writeErr(w, http.StatusBadRequest, "viewport must be web, desktop or mobile")
		return
	case req.Slide < 0 || req.At < 0 || req.At > 60000 || req.Wait < 0 || req.Wait > 20000:
		writeErr(w, http.StatusBadRequest, "slide must be ≥ 1, at 0–60000 ms and wait 0–20000 ms")
		return
	}
	file, rel, err := builtPage(r.Context(), pm, req.Path)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	dir, err := s.Runner.renderTarget(proj.ID)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	suffix := ""
	switch {
	case req.Slide > 0:
		suffix = "-s" + strconv.Itoa(req.Slide)
	case req.FullPage:
		suffix = "-full"
	case req.At > 0:
		suffix = "-t" + strconv.Itoa(req.At)
	}
	name := fmt.Sprintf("%d-%s%s.png", time.Now().UnixMilli(), req.Viewport, suffix)
	out := filepath.Join(dir, name)
	args := []string{"--url", (&url.URL{Scheme: "file", Path: file}).String(),
		"--width", strconv.Itoa(vp.width), "--height", strconv.Itoa(vp.height), "--out", out}
	if req.Slide > 0 {
		args = append(args, "--slide", strconv.Itoa(req.Slide))
	} else if req.FullPage {
		args = append(args, "--full-page")
	}
	if req.At > 0 {
		args = append(args, "--at", strconv.Itoa(req.At))
	}
	if req.Wait > 0 {
		args = append(args, "--wait", strconv.Itoa(req.Wait))
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	report, err := s.Runner.renderPage(ctx, args)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	img, err := modelImage(ctx, out)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":     rel,
		"viewport": req.Viewport,
		"width":    vp.width,
		"height":   vp.height,
		"render":   "/api/projects/" + proj.ID + "/renders/" + name,
		"preview":  "/preview/" + proj.ID + "/" + rel,
		"report":   report,
		"image":    img,
	})
}

func (s *Server) handleCraftDoc(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !strings.HasSuffix(name, ".md") {
		name += ".md"
	}
	// Only indexed names resolve, so a client-supplied name cannot leave craft/.
	for _, doc := range s.Catalog.CraftIndex() {
		if doc == name {
			writeJSON(w, http.StatusOK, map[string]string{"name": name, "content": s.Catalog.CraftDoc(name)})
			return
		}
	}
	writeErr(w, http.StatusNotFound, "craft guide not found: "+name)
}

// handleKnowledgeDocument returns an approved reference's verified text,
// fetching it into the unreviewed cache when it is not present yet.
func (s *Server) handleKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		writeErr(w, http.StatusForbidden, "cross-origin request refused")
		return
	}
	if s.Knowledge == nil {
		writeErr(w, http.StatusServiceUnavailable, "design references unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	path, status, err := s.Knowledge.Reference(ctx, r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadGateway, "design reference unavailable: "+err.Error())
		return
	}
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]string{"status": status, "content": ""})
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": status, "content": string(b)})
}
