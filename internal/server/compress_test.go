package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"maintainer-board/internal/ao"
)

func gunzip(t *testing.T, data []byte) []byte {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer r.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("gunzip read: %v", err)
	}
	return out
}

func TestGzipCompressionAndNegotiation(t *testing.T) {
	hn := newHarness(t)
	hn.ao.conversations["s1"] = &ao.Conversation{
		Messages: []ao.Message{{ID: "m1", Role: "assistant", Text: strings.Repeat("volcano scheduler ", 80), Sequence: 1}},
	}

	// Gzip-enabled request to /api/sessions/s1/conversation should be compressed.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/sessions/s1/conversation", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")
	rec := httptest.NewRecorder()
	hn.h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", rec.Header().Get("Vary"))
	}
	raw := gunzip(t, rec.Body.Bytes())
	if rec.Body.Len() >= len(raw) {
		t.Fatalf("expected gzipped body (%d) to be smaller than raw (%d)", rec.Body.Len(), len(raw))
	}
	var conv ao.Conversation
	if err := json.Unmarshal(raw, &conv); err != nil {
		t.Fatalf("unmarshal gunzipped conversation: %v", err)
	}
	if len(conv.Messages) != 1 || conv.Messages[0].ID != "m1" {
		t.Fatalf("unexpected decoded conversation: %+v", conv)
	}

	// Explicitly rejecting gzip (q=0) returns plain JSON.
	req2 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/sessions/s1/conversation", nil)
	req2.Header.Set("Accept-Encoding", "gzip;q=0")
	rec2 := httptest.NewRecorder()
	hn.h.ServeHTTP(rec2, req2)
	if got := rec2.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty when gzip;q=0", got)
	}
	if !bytes.Equal(rec2.Body.Bytes(), raw) {
		t.Fatalf("plain response differed from gunzipped response")
	}

	// HEAD request must not emit a gzipped body.
	req3 := httptest.NewRequest(http.MethodHead, "http://127.0.0.1:3012/", nil)
	req3.Header.Set("Accept-Encoding", "gzip")
	rec3 := httptest.NewRecorder()
	hn.h.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("HEAD / status = %d, want 200", rec3.Code)
	}
	if rec3.Body.Len() != 0 {
		t.Fatalf("HEAD / body len = %d, want 0", rec3.Body.Len())
	}
}

func TestStaticAssetETagAndGzip(t *testing.T) {
	hn := newHarness(t)
	web := fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><title>Maintainer Board</title>")},
		"app.js":     {Data: []byte(strings.Repeat("console.log('maintainer-board');\n", 40))},
	}
	hn.srv = New(Config{DefaultRepo: "volcano-sh/volcano", AOURL: "http://ao.test"}, hn.store, hn.ao, hn.gh, hn.ai, web, nil)
	hn.h = hn.srv.Handler()

	for _, path := range []string{"/", "/app.js"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012"+path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		hn.h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Fatalf("GET %s Content-Encoding = %q, want gzip", path, got)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("GET %s missing ETag header", path)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q, want no-cache", path, cc)
		}
		// Ensure decompressed bytes match the embedded file.
		key := strings.TrimPrefix(path, "/")
		if key == "" {
			key = "index.html"
		}
		if got := gunzip(t, rec.Body.Bytes()); !bytes.Equal(got, web[key].Data) {
			t.Fatalf("GET %s decompressed body mismatch", path)
		}

		// Conditional request with matching ETag returns 304 Not Modified with empty body.
		req304 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012"+path, nil)
		req304.Header.Set("Accept-Encoding", "gzip")
		req304.Header.Set("If-None-Match", etag)
		rec304 := httptest.NewRecorder()
		hn.h.ServeHTTP(rec304, req304)

		if rec304.Code != http.StatusNotModified {
			t.Fatalf("conditional GET %s = %d, want 304", path, rec304.Code)
		}
		if rec304.Body.Len() != 0 {
			t.Fatalf("304 GET %s body len = %d, want 0", path, rec304.Body.Len())
		}
		if ce := rec304.Header().Get("Content-Encoding"); ce != "" {
			t.Fatalf("304 GET %s Content-Encoding = %q, want empty", path, ce)
		}
	}
}

func TestConditionalJSONBoardAndConversation(t *testing.T) {
	hn := newHarness(t)
	hn.ao.conversations["s1"] = &ao.Conversation{
		Messages: []ao.Message{{ID: "m1", Role: "user", Text: "hello", Sequence: 1}},
	}

	// First conversation fetch returns 200 + ETag.
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/sessions/s1/conversation", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	hn.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	etag1 := rec.Header().Get("ETag")
	if etag1 == "" {
		t.Fatalf("missing ETag on conversation")
	}

	// Unchanged conversation returns 304 with zero body.
	req304 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/sessions/s1/conversation", nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", etag1)
	rec304 := httptest.NewRecorder()
	hn.h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("unchanged conversation = %d (len %d), want 304 (len 0)", rec304.Code, rec304.Body.Len())
	}

	// Mutating conversation invalidates the ETag and returns 200 with updated content.
	hn.ao.conversations["s1"].Messages = append(hn.ao.conversations["s1"].Messages, ao.Message{
		ID: "m2", Role: "assistant", Text: "world", Sequence: 2,
	})
	reqUpdated := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/sessions/s1/conversation", nil)
	reqUpdated.Header.Set("Accept-Encoding", "gzip")
	reqUpdated.Header.Set("If-None-Match", etag1)
	recUpdated := httptest.NewRecorder()
	hn.h.ServeHTTP(recUpdated, reqUpdated)
	if recUpdated.Code != http.StatusOK {
		t.Fatalf("updated conversation = %d, want 200", recUpdated.Code)
	}
	if recUpdated.Header().Get("ETag") == etag1 {
		t.Fatalf("ETag did not change after conversation update")
	}
	var conv ao.Conversation
	if err := json.Unmarshal(gunzip(t, recUpdated.Body.Bytes()), &conv); err != nil {
		t.Fatalf("decode updated conversation: %v", err)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("messages = %d, want 2", len(conv.Messages))
	}

	// /api/board also supports ETag / 304.
	reqB := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/board", nil)
	reqB.Header.Set("Accept-Encoding", "gzip")
	recB := httptest.NewRecorder()
	hn.h.ServeHTTP(recB, reqB)
	if recB.Code != http.StatusOK || recB.Header().Get("ETag") == "" {
		t.Fatalf("/api/board = %d etag=%q", recB.Code, recB.Header().Get("ETag"))
	}
	reqB304 := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3012/api/board", nil)
	reqB304.Header.Set("Accept-Encoding", "gzip")
	reqB304.Header.Set("If-None-Match", recB.Header().Get("ETag"))
	recB304 := httptest.NewRecorder()
	hn.h.ServeHTTP(recB304, reqB304)
	if recB304.Code != http.StatusNotModified {
		t.Fatalf("conditional /api/board = %d, want 304", recB304.Code)
	}
}

func TestEventsStreamSkipsGzip(t *testing.T) {
	hn := newHarness(t)
	srv := httptest.NewServer(hn.h)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "gzip")
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/events = %d, want 200", resp.StatusCode)
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "" {
		t.Fatalf("/api/events Content-Encoding = %q, want empty", ce)
	}
	buf := make([]byte, 256)
	n, err := resp.Body.Read(buf)
	if err != nil {
		t.Fatalf("read SSE stream: %v", err)
	}
	if !strings.Contains(string(buf[:n]), "event: board") {
		t.Fatalf("/api/events body missing SSE event: %q", string(buf[:n]))
	}
}
