package server

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

func acquireGzipWriter(dst io.Writer) *gzip.Writer {
	w := gzipWriterPool.Get().(*gzip.Writer)
	w.Reset(dst)
	return w
}

func releaseGzipWriter(w *gzip.Writer) {
	w.Reset(io.Discard)
	gzipWriterPool.Put(w)
}

// compressMiddleware transparently gzip-compresses compressible HTTP responses
// when the client advertises gzip support. Streaming SSE endpoints, Range
// requests, HEAD requests, and already-compressed/binary types are passed
// through untouched.
func compressMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead ||
			r.Header.Get("Range") != "" ||
			r.URL.Path == "/api/events" ||
			strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream") ||
			!acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	compress    bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	h := g.Header()
	if code >= http.StatusOK &&
		code != http.StatusNoContent &&
		code != http.StatusNotModified &&
		h.Get("Content-Encoding") == "" &&
		isCompressibleContentType(h.Get("Content-Type")) {
		g.compress = true
		addVary(h, "Accept-Encoding")
		h.Del("Content-Length")
		h.Del("Accept-Ranges")
		h.Set("Content-Encoding", "gzip")
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Write(p []byte) (int, error) {
	if !g.wroteHeader {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(p))
		}
		g.WriteHeader(http.StatusOK)
	}
	if !g.compress {
		return g.ResponseWriter.Write(p)
	}
	if g.gz == nil {
		g.gz = acquireGzipWriter(g.ResponseWriter)
	}
	return g.gz.Write(p)
}

func (g *gzipResponseWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipResponseWriter) Close() {
	if g.compress && g.gz == nil {
		g.gz = acquireGzipWriter(g.ResponseWriter)
	}
	if g.gz == nil {
		return
	}
	err := g.gz.Close()
	if err == nil {
		releaseGzipWriter(g.gz)
	}
	g.gz = nil
}

func acceptsGzip(header string) bool {
	for _, part := range strings.Split(header, ",") {
		fields := strings.Split(strings.TrimSpace(part), ";")
		if len(fields) == 0 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(fields[0]), "gzip") {
			continue
		}
		allowed := true
		for _, param := range fields[1:] {
			k, v, ok := strings.Cut(param, "=")
			if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
				continue
			}
			if q, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && q <= 0 {
				allowed = false
			}
		}
		if allowed {
			return true
		}
	}
	return false
}

func isCompressibleContentType(ct string) bool {
	if ct == "" {
		return false
	}
	media, _, _ := strings.Cut(ct, ";")
	media = strings.ToLower(strings.TrimSpace(media))
	if media == "text/event-stream" {
		return false
	}
	if strings.HasPrefix(media, "text/") {
		return true
	}
	switch media {
	case "application/json", "application/javascript", "application/xml", "image/svg+xml":
		return true
	}
	return strings.HasSuffix(media, "+json") || strings.HasSuffix(media, "+xml")
}

func addVary(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, part := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(part), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}

func weakETag(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf(`W/"%x"`, sum[:8])
}

// ifNoneMatch reports whether an If-None-Match header matches etag using
// RFC 9110 weak comparison.
func ifNoneMatch(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	target := stripWeakPrefix(strings.TrimSpace(etag))
	for _, raw := range strings.Split(header, ",") {
		cand := strings.TrimSpace(raw)
		if cand == "*" {
			return true
		}
		if stripWeakPrefix(cand) == target {
			return true
		}
	}
	return false
}

func stripWeakPrefix(tag string) string {
	if strings.HasPrefix(tag, "W/") || strings.HasPrefix(tag, "w/") {
		return tag[2:]
	}
	return tag
}

// computeStaticETags precomputes a content-based weak ETag for each file in
// fsys so embedded static assets can be revalidated with 304 Not Modified.
func computeStaticETags(fsys fs.FS) map[string]string {
	etags := map[string]string{}
	if fsys == nil {
		return etags
	}
	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return nil
		}
		etags[p] = weakETag(data)
		return nil
	})
	return etags
}

// writeJSONConditional writes a JSON response with a weak ETag and
// Cache-Control: private, no-cache. When the client's If-None-Match matches,
// it responds with 304 Not Modified and no body.
func writeJSONConditional(w http.ResponseWriter, r *http.Request, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL", "Failed to encode JSON response.")
		return
	}
	body = append(body, '\n')
	etag := weakETag(body)
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Cache-Control", "private, no-cache")
	addVary(h, "Accept-Encoding")
	if ifNoneMatch(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
