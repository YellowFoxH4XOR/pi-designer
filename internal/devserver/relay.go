package devserver

import (
	"bytes"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"time"
)

// maxPage bounds the HTML documents that are rewritten; larger ones pass as is.
const maxPage = 8 << 20

// newRelay returns a loopback server that passes everything, hot reload
// included, to the dev server on port and rewrites the pages it serves.
// πDesigner's element picker reaches a live app this way, without touching the
// project's files or its Vite configuration.
func newRelay(port int, rewrite func([]byte) []byte) (srv *http.Server, l net.Listener, err error) {
	l, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	target := &url.URL{Scheme: "http", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port))}
	quiet := log.New(io.Discard, "", 0)
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Header.Set("Accept-Encoding", "identity")
		},
		FlushInterval: -1,
		ErrorLog:      quiet,
		ModifyResponse: func(resp *http.Response) error {
			if rewrite == nil || resp.StatusCode != http.StatusOK || resp.Request.Method != http.MethodGet || !isPage(resp) {
				return nil
			}
			page, err := io.ReadAll(io.LimitReader(resp.Body, maxPage+1))
			if err != nil {
				return err
			}
			if len(page) > maxPage {
				resp.Body = struct {
					io.Reader
					io.Closer
				}{io.MultiReader(bytes.NewReader(page), resp.Body), resp.Body}
				return nil
			}
			resp.Body.Close()
			page = rewrite(page)
			resp.Body = io.NopCloser(bytes.NewReader(page))
			resp.ContentLength = int64(len(page))
			resp.Header.Set("Content-Length", strconv.Itoa(len(page)))
			resp.Header.Set("Cache-Control", "no-store")
			resp.Header.Del("ETag")
			return nil
		},
	}
	_, own, _ := net.SplitHostPort(l.Addr().String())
	srv = &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          quiet,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Vite refuses unknown hosts against DNS rebinding. It sees the
			// relay's host, so the relay has to refuse them itself.
			if r.Host != "127.0.0.1:"+own && r.Host != "localhost:"+own {
				http.Error(w, "Forbidden", http.StatusForbidden)
				return
			}
			proxy.ServeHTTP(w, r)
		}),
	}
	return srv, l, nil
}

// isPage reports whether a response is a document rather than HTML the app
// itself fetched.
func isPage(resp *http.Response) bool {
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if kind != "text/html" || resp.Header.Get("Content-Encoding") != "" {
		return false
	}
	switch resp.Request.Header.Get("Sec-Fetch-Dest") {
	case "", "document", "iframe":
		return true
	}
	return false
}
