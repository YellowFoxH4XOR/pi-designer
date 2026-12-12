package knowledge

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// SavedReference is a user-pinned example URL with its provenance and note.
// URLs are stored as data only; they are never fetched.
type SavedReference struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Source     string `json:"source"`
	Note       string `json:"note"`
	HasPreview bool   `json:"hasPreview"`
}

var (
	ErrSavedReferenceNotFound = errors.New("saved reference not found")
	ErrInvalidSavedReference  = errors.New("invalid saved reference")
)

const (
	maxSavedTitle    = 200
	maxSavedURL      = 2048
	maxSavedSource   = 200
	maxSavedNote     = 4000
	maxPreviewBytes  = 1 << 20
	maxPreviewSide   = 4096
	maxPreviewPixels = 4 << 20
)

type savedRecord struct {
	SavedReference
	PreviewExt string `json:"previewExt,omitempty"`
}

type savedState struct {
	References map[string]*savedRecord `json:"references"`
}

func (m *Manager) savedDir() string { return filepath.Join(m.Dir, "saved") }

func (m *Manager) openSavedLocked() error {
	dir := m.savedDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	m.saved = savedState{References: map[string]*savedRecord{}}
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var loaded savedState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return fmt.Errorf("invalid saved references: %w", err)
	}
	for id, rec := range loaded.References {
		if rec == nil || !validSavedID(id) {
			continue
		}
		rec.ID = id
		if rec.PreviewExt != "png" && rec.PreviewExt != "jpg" {
			rec.PreviewExt = ""
		}
		rec.HasPreview = rec.PreviewExt != "" && fileExists(filepath.Join(dir, id+"."+rec.PreviewExt))
		m.saved.References[id] = rec
	}
	return nil
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func validSavedID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func newSavedID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// SavedReferences lists pinned references sorted by title.
func (m *Manager) SavedReferences() []SavedReference {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SavedReference, 0, len(m.saved.References))
	for _, rec := range m.saved.References {
		out = append(out, m.savedViewLocked(rec))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Title != out[j].Title {
			return out[i].Title < out[j].Title
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (m *Manager) savedViewLocked(rec *savedRecord) SavedReference {
	ref := rec.SavedReference
	ref.HasPreview = rec.PreviewExt != "" && fileExists(filepath.Join(m.savedDir(), rec.ID+"."+rec.PreviewExt))
	return ref
}

// SavedReference returns one pinned reference by its opaque id.
func (m *Manager) SavedReference(id string) (SavedReference, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.saved.References[id]
	if !ok || !validSavedID(id) {
		return SavedReference{}, ErrSavedReferenceNotFound
	}
	return m.savedViewLocked(rec), nil
}

// SavedPreview returns the verified raster bytes and MIME type for a pinned
// reference, or ErrSavedReferenceNotFound when it has no permitted image.
func (m *Manager) SavedPreview(id string) ([]byte, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.saved.References[id]
	if !ok || !validSavedID(id) || rec.PreviewExt == "" {
		return nil, "", ErrSavedReferenceNotFound
	}
	if rec.PreviewExt != "png" && rec.PreviewExt != "jpg" {
		return nil, "", ErrSavedReferenceNotFound
	}
	raw, err := os.ReadFile(filepath.Join(m.savedDir(), id+"."+rec.PreviewExt))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, "", ErrSavedReferenceNotFound
		}
		return nil, "", err
	}
	mime := http.DetectContentType(raw)
	if mime != "image/png" && mime != "image/jpeg" {
		return nil, "", ErrSavedReferenceNotFound
	}
	return raw, mime, nil
}

// SaveReference pins one example URL, optionally with a data-URL PNG or JPEG
// preview. Nothing is fetched; the image is validated and stored locally.
func (m *Manager) SaveReference(title, rawURL, source, note, preview string) (SavedReference, error) {
	title = strings.TrimSpace(title)
	rawURL = strings.TrimSpace(rawURL)
	source = strings.TrimSpace(source)
	note = strings.TrimSpace(note)
	if title == "" || len(title) > maxSavedTitle {
		return SavedReference{}, fmt.Errorf("%w: title must be 1-%d characters", ErrInvalidSavedReference, maxSavedTitle)
	}
	if len(rawURL) > maxSavedURL {
		return SavedReference{}, fmt.Errorf("%w: url is too long", ErrInvalidSavedReference)
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return SavedReference{}, fmt.Errorf("%w: url must be an https address", ErrInvalidSavedReference)
	}
	if len(source) > maxSavedSource || len(note) > maxSavedNote {
		return SavedReference{}, fmt.Errorf("%w: source or note is too long", ErrInvalidSavedReference)
	}
	var raster []byte
	var ext string
	if preview != "" {
		raster, ext, err = decodePreview(preview)
		if err != nil {
			return SavedReference{}, err
		}
	}

	id, err := newSavedID()
	if err != nil {
		return SavedReference{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if raster != nil {
		if err := atomic(filepath.Join(m.savedDir(), id+"."+ext), raster); err != nil {
			return SavedReference{}, err
		}
	}
	rec := &savedRecord{SavedReference: SavedReference{ID: id, Title: title, URL: rawURL, Source: source, Note: note}, PreviewExt: ext}
	m.saved.References[id] = rec
	if err := m.saveSavedLocked(); err != nil {
		delete(m.saved.References, id)
		if ext != "" {
			_ = os.Remove(filepath.Join(m.savedDir(), id+"."+ext))
		}
		return SavedReference{}, err
	}
	return m.savedViewLocked(rec), nil
}

// DeleteSavedReference removes the metadata and its local preview file.
func (m *Manager) DeleteSavedReference(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.saved.References[id]
	if !ok || !validSavedID(id) {
		return ErrSavedReferenceNotFound
	}
	delete(m.saved.References, id)
	if err := m.saveSavedLocked(); err != nil {
		m.saved.References[id] = rec
		return err
	}
	if rec.PreviewExt == "png" || rec.PreviewExt == "jpg" {
		if err := os.Remove(filepath.Join(m.savedDir(), id+"."+rec.PreviewExt)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (m *Manager) saveSavedLocked() error {
	raw, err := json.MarshalIndent(m.saved, "", "  ")
	if err != nil {
		return err
	}
	return atomic(filepath.Join(m.savedDir(), "state.json"), raw)
}

// decodePreview accepts only a base64 data URL whose bytes sniff and decode as
// a bounded PNG or JPEG. SVG and remote images are refused.
func decodePreview(dataURL string) ([]byte, string, error) {
	const prefix = "data:"
	if !strings.HasPrefix(dataURL, prefix) {
		return nil, "", fmt.Errorf("%w: preview must be a data URL", ErrInvalidSavedReference)
	}
	header, payload, ok := strings.Cut(dataURL[len(prefix):], ",")
	if !ok || !strings.HasSuffix(header, ";base64") {
		return nil, "", fmt.Errorf("%w: preview must be base64 encoded", ErrInvalidSavedReference)
	}
	mime := strings.TrimSuffix(header, ";base64")
	if mime != "image/png" && mime != "image/jpeg" {
		return nil, "", fmt.Errorf("%w: preview must be PNG or JPEG", ErrInvalidSavedReference)
	}
	if len(payload) > base64.StdEncoding.EncodedLen(maxPreviewBytes)+4 {
		return nil, "", fmt.Errorf("%w: preview is too large", ErrInvalidSavedReference)
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(raw) == 0 || len(raw) > maxPreviewBytes {
		return nil, "", fmt.Errorf("%w: preview is not valid base64 or is too large", ErrInvalidSavedReference)
	}
	if sniffed := http.DetectContentType(raw); sniffed != mime {
		return nil, "", fmt.Errorf("%w: preview content does not match its type", ErrInvalidSavedReference)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, "", fmt.Errorf("%w: preview is not a valid image", ErrInvalidSavedReference)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxPreviewSide || cfg.Height > maxPreviewSide || cfg.Width*cfg.Height > maxPreviewPixels {
		return nil, "", fmt.Errorf("%w: preview dimensions are out of range", ErrInvalidSavedReference)
	}
	// DecodeConfig only reads the header; a truncated file can pass it. Decode
	// once, after the pixel bounds above, so the stored raster is complete.
	decoded, decodedFormat, err := image.Decode(bytes.NewReader(raw))
	if err != nil || decodedFormat != format || decoded.Bounds().Dx() != cfg.Width || decoded.Bounds().Dy() != cfg.Height {
		return nil, "", fmt.Errorf("%w: preview is incomplete or corrupt", ErrInvalidSavedReference)
	}
	switch format {
	case "png":
		return raw, "png", nil
	case "jpeg":
		return raw, "jpg", nil
	default:
		return nil, "", fmt.Errorf("%w: preview must be PNG or JPEG", ErrInvalidSavedReference)
	}
}
