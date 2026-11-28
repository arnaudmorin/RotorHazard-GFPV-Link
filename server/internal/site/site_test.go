package site

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func serve(h http.Handler, method, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestRoutes(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"api":"`+r.URL.Path+`"}`)
	})
	app := fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>shell</title>")},
		"sw.js":                {Data: []byte("// sw")},
		"icon.svg":             {Data: []byte("<svg/>")},
		"manifest.webmanifest": {Data: []byte(`{"name":"GFPV Link"}`)},
		"assets/index-abc.js":  {Data: []byte(strings.Repeat("console.log(1);", 200))},
		"assets/index-abc.css": {Data: []byte("body{}")},
	}
	h := Handler(api, app)

	for _, tc := range []struct {
		path, want, cache string
		status            int
	}{
		{"/", "shell", "no-cache", 200},
		{"/e/gfpv-cup-x7k2/bracket", "shell", "no-cache", 200},
		{"/admin", "shell", "no-cache", 200},
		{"/app/index.html", "shell", "no-cache", 200},
		{"/app/assets/index-abc.js", "console.log", "public, max-age=31536000, immutable", 200},
		{"/app/icon.svg", "<svg", "no-cache", 200},
		{"/sw.js", "// sw", "no-cache", 200},
		{"/app/assets/gone-123.js", "", "", 404},
		{"/app/assets/", "", "", 404},
		{"/api/v2/health", `"api":"/api/v2/health"`, "", 200},
	} {
		w := serve(h, "GET", tc.path)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.want) || w.Header().Get("Cache-Control") != tc.cache {
			t.Errorf("%s: %d %q cache=%q", tc.path, w.Code, w.Body.String(), w.Header().Get("Cache-Control"))
		}
	}

	for path, to := range map[string]string{"/view-elimination.php": "/", "/index.php": "/", "/register/": "/admin"} {
		w := serve(h, "GET", path+"?eventid=12")
		if w.Code != 301 || w.Header().Get("Location") != to {
			t.Errorf("%s: %d -> %q", path, w.Code, w.Header().Get("Location"))
		}
	}
	if ct := serve(h, "GET", "/app/manifest.webmanifest").Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Errorf("manifest type %q", ct)
	}
	if w := serve(h, "POST", "/e/x"); w.Code != 405 {
		t.Errorf("POST page: %d", w.Code)
	}
}

func TestGzip(t *testing.T) {
	h := Handler(http.NotFoundHandler(), fstest.MapFS{
		"assets/a.js": {Data: []byte(strings.Repeat("let a = 1;", 500))},
		"index.html":  {Data: []byte("x")},
	})
	w := serve(h, "GET", "/app/assets/a.js", "Accept-Encoding", "gzip, br")
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Content-Length") != "" {
		t.Fatalf("not compressed: %v", w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(zr)
	if len(body) != 5000 {
		t.Errorf("decompressed %d bytes", len(body))
	}
	if w := serve(h, "GET", "/app/assets/a.js"); w.Header().Get("Content-Encoding") != "" || w.Body.Len() != 5000 {
		t.Errorf("compressed without Accept-Encoding")
	}
}

func TestNotBuilt(t *testing.T) {
	h := Handler(http.NotFoundHandler(), fstest.MapFS{})
	if w := serve(h, "GET", "/"); w.Code != 503 {
		t.Errorf("unbuilt shell: %d", w.Code)
	}
}
