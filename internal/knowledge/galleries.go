package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// mkdirDirectoryURL is the only directory index fetched by the daemon.
const (
	mkdirDirectoryURL   = "https://mkdir.directory/"
	maxGalleryIndex     = 2 << 20
	gallerySnapshotFile = "galleries.json"
)

// Gallery is one link-only directory entry. Links are never fetched or copied.
type Gallery struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// GallerySnapshot is the last complete directory index.
type GallerySnapshot struct {
	Galleries   []Gallery `json:"galleries"`
	RefreshedAt string    `json:"refreshedAt,omitempty"`
}

var (
	galleryRowRe    = regexp.MustCompile(`(?is)<li\b[^>]*\bdata-row\b[^>]*>(.*?)</li>`)
	galleryAnchorRe = regexp.MustCompile(`(?is)<a\b([^>]*)>`)
	galleryAttrRe   = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	galleryLabelRe  = regexp.MustCompile(`(?is)^(.*),\s*rank\s+\d+,\s*opens in a new tab$`)
)

// Galleries returns the last complete snapshot without touching the network.
func (m *Manager) Galleries() GallerySnapshot {
	m.galleryMu.Lock()
	defer m.galleryMu.Unlock()
	return cloneGallerySnapshot(m.galleries)
}

// RefreshGalleries fetches the fixed mkdir index and atomically replaces the
// persistent snapshot. A failed fetch or malformed page keeps the last good
// snapshot, which is returned with the error.
func (m *Manager) RefreshGalleries(ctx context.Context) (GallerySnapshot, error) {
	m.galleryRefresh.Lock()
	defer m.galleryRefresh.Unlock()

	galleries, err := m.fetchGalleries(ctx)
	if err == nil {
		snapshot := GallerySnapshot{
			Galleries:   cloneGalleries(galleries),
			RefreshedAt: time.Now().UTC().Format(time.RFC3339),
		}
		var raw []byte
		if raw, err = json.MarshalIndent(snapshot, "", "  "); err == nil {
			err = atomic(filepath.Join(m.Dir, gallerySnapshotFile), raw)
		}
		if err == nil {
			m.galleryMu.Lock()
			m.galleries = snapshot
			m.galleryMu.Unlock()
			return cloneGallerySnapshot(snapshot), nil
		}
	}
	return m.Galleries(), err
}

func (m *Manager) fetchGalleries(ctx context.Context) ([]Gallery, error) {
	indexURL := m.GalleryURL
	if indexURL == "" {
		indexURL = mkdirDirectoryURL
	}
	source, err := url.Parse(indexURL)
	if err != nil || !strings.EqualFold(source.Scheme, "https") || source.Host == "" || source.User != nil || source.Opaque != "" {
		return nil, errors.New("gallery index must be an HTTPS origin")
	}
	source.Fragment = ""

	client := http.Client{Timeout: 15 * time.Second}
	if m.Client != nil {
		client = *m.Client
	}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 2 || !strings.EqualFold(req.URL.Scheme, "https") || req.URL.Host != source.Host {
			return errors.New("gallery redirect refused")
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PiDesigner-Knowledge/1")
	req.Header.Set("Accept", "text/html")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mkdirdirectory returned %d", res.StatusCode)
	}
	if ct := strings.ToLower(res.Header.Get("Content-Type")); ct != "" && !strings.Contains(ct, "text/html") {
		return nil, errors.New("unexpected directory content type")
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxGalleryIndex+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > maxGalleryIndex {
		return nil, errors.New("directory index empty or too large")
	}
	return parseGalleryIndex(b)
}

// parseGalleryIndex accepts only rendered directory rows. Navigation, vote
// buttons and other links on the page are not entries.
func parseGalleryIndex(b []byte) ([]Gallery, error) {
	rows := galleryRowRe.FindAllSubmatch(b, -1)
	if len(rows) == 0 {
		return nil, errors.New("unexpected directory format: no rows")
	}
	out := make([]Gallery, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		for _, anchor := range galleryAnchorRe.FindAllSubmatch(row[1], -1) {
			attrs := map[string]string{}
			for _, attr := range galleryAttrRe.FindAllSubmatch(anchor[1], -1) {
				value := attr[2]
				if len(value) == 0 {
					value = attr[3]
				}
				attrs[strings.ToLower(string(attr[1]))] = html.UnescapeString(string(value))
			}
			label := galleryLabelRe.FindStringSubmatch(attrs["aria-label"])
			if label == nil {
				continue
			}
			name := strings.TrimSpace(label[1])
			link, ok := safeGalleryLink(attrs["href"])
			if !ok || name == "" || seen[link] {
				continue
			}
			seen[link] = true
			out = append(out, Gallery{Name: name, URL: link})
			break
		}
	}
	if len(out) == 0 {
		return nil, errors.New("unexpected directory format: no directory links")
	}
	return out, nil
}

// safeGalleryLink keeps only plain public HTTPS destinations and removes
// mkdir's tracking parameter. Nothing is fetched from these links.
func safeGalleryLink(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
		return "", false
	}
	query := u.Query()
	query.Del("ref")
	u.RawQuery = query.Encode()
	u.Fragment = ""
	u.Scheme = "https"
	return u.String(), true
}

func cloneGalleries(in []Gallery) []Gallery {
	out := make([]Gallery, len(in))
	copy(out, in)
	return out
}

func cloneGallerySnapshot(in GallerySnapshot) GallerySnapshot {
	return GallerySnapshot{Galleries: cloneGalleries(in.Galleries), RefreshedAt: in.RefreshedAt}
}
