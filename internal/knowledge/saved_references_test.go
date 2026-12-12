package knowledge

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testSavedImage(t *testing.T, format string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, nil)
	} else {
		err = png.Encode(&buf, img)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testDataURL(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

func testTruncatedPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range 64 {
		img.Set(i, i, color.RGBA{R: uint8(i * 4), G: 128, B: 255, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()[:buf.Len()*2/3]
	if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
		t.Fatalf("fixture lost its header: %v", err)
	}
	return raw
}

func TestSavedReferencesPersistAcrossRestartAndRefresh(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.Sources = []Source{{ID: "link-only", Name: "Link only"}}
	preview := testSavedImage(t, "png")
	ref, err := m.SaveReference("  Dashboard row  ", "https://example.com/ui", "Gallery", "  dense table  ", testDataURL("image/png", preview))
	if err != nil {
		t.Fatal(err)
	}
	if ref.Title != "Dashboard row" || ref.Note != "dense table" || !ref.HasPreview || len(ref.ID) != 32 {
		t.Fatalf("unexpected saved reference: %+v", ref)
	}
	if err := m.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := reopened.SavedReferences()
	if len(list) != 1 || list[0].ID != ref.ID || list[0].URL != "https://example.com/ui" {
		t.Fatalf("pins did not survive restart/refresh: %+v", list)
	}
	raw, mime, err := reopened.SavedPreview(ref.ID)
	if err != nil || mime != "image/png" || !bytes.Equal(raw, preview) {
		t.Fatalf("preview lost: %q %q %v", mime, raw, err)
	}
	got, err := reopened.SavedReference(ref.ID)
	if err != nil || got != list[0] {
		t.Fatalf("SavedReference mismatch: %+v %v", got, err)
	}
}

func TestSavedReferenceAcceptsJPEGAndRejectsBadInput(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	jpegBytes := testSavedImage(t, "jpeg")
	if _, err := m.SaveReference("Photo", "https://example.com/photo", "", "", testDataURL("image/jpeg", jpegBytes)); err != nil {
		t.Fatalf("valid jpeg refused: %v", err)
	}
	pngBytes := testSavedImage(t, "png")
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect width="1" height="1"/></svg>`)
	truncated := testTruncatedPNG(t)
	for name, tc := range map[string]struct{ title, url, source, note, preview string }{
		"empty title":   {"", "https://example.com", "", "", ""},
		"long title":    {strings.Repeat("x", 201), "https://example.com", "", "", ""},
		"http url":      {"x", "http://example.com/a", "", "", ""},
		"ftp url":       {"x", "ftp://example.com/a", "", "", ""},
		"javascript":    {"x", "javascript:alert(1)", "", "", ""},
		"credentials":   {"x", "https://user:pass@example.com/a", "", "", ""},
		"long url":      {"x", "https://example.com/" + strings.Repeat("a", 2048), "", "", ""},
		"long note":     {"x", "https://example.com", "", strings.Repeat("a", 4001), ""},
		"not data url":  {"x", "https://example.com", "", "", "https://example.com/a.png"},
		"svg preview":   {"x", "https://example.com", "", "", testDataURL("image/png", svg)},
		"svg mime":      {"x", "https://example.com", "", "", testDataURL("image/svg+xml", pngBytes)},
		"mime mismatch": {"x", "https://example.com", "", "", testDataURL("image/jpeg", pngBytes)},
		"bad base64":    {"x", "https://example.com", "", "", "data:image/png;base64,!!!"},
		"truncated png": {"x", "https://example.com", "", "", testDataURL("image/png", truncated)},
		"empty preview": {"x", "https://example.com", "", "", "data:image/png;base64,"},
	} {
		if _, err := m.SaveReference(tc.title, tc.url, tc.source, tc.note, tc.preview); err == nil || !strings.Contains(err.Error(), ErrInvalidSavedReference.Error()) {
			t.Fatalf("%s: expected invalid reference error, got %v", name, err)
		}
	}
	if got := m.SavedReferences(); len(got) != 1 {
		t.Fatalf("rejected saves changed state: %+v", got)
	}
}

func TestSavedReferenceDeleteAndOpaqueIDs(t *testing.T) {
	dir := t.TempDir()
	m, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := m.SaveReference("Pin", "https://example.com/a", "Gallery", "note", testDataURL("image/png", testSavedImage(t, "png")))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "unknown", "../../state", strings.Repeat("a", 32)} {
		if _, err := m.SavedReference(id); err != ErrSavedReferenceNotFound {
			t.Fatalf("SavedReference(%q) = %v", id, err)
		}
		if _, _, err := m.SavedPreview(id); err != ErrSavedReferenceNotFound {
			t.Fatalf("SavedPreview(%q) = %v", id, err)
		}
		if err := m.DeleteSavedReference(id); err != ErrSavedReferenceNotFound {
			t.Fatalf("DeleteSavedReference(%q) = %v", id, err)
		}
	}
	previewPath := filepath.Join(m.savedDir(), ref.ID+".png")
	if _, err := os.Stat(previewPath); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteSavedReference(ref.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(previewPath); !os.IsNotExist(err) {
		t.Fatalf("preview file not removed: %v", err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.SavedReferences(); len(got) != 0 {
		t.Fatalf("deleted pin came back: %+v", got)
	}
}
