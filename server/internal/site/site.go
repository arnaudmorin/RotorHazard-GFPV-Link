// Package site puts the API and the embedded web app (web/, built into dist/app) behind one handler.
package site

import (
	"bytes"
	"compress/gzip"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// dist/app is written by `npm run build` in web/. Without it the API still works
// and pages answer 503.
//
//go:embed all:dist
var dist embed.FS

func init() {
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

var v1Page = regexp.MustCompile(`^/(index|view-[a-z]+|pull|push|healthcheck)\.php$`)

// App is the embedded web app build.
func App() fs.FS {
	app, _ := fs.Sub(dist, "dist/app")
	return app
}

// Handler routes /api/* to api and everything else to the web app in app (see App).
func Handler(api http.Handler, app fs.FS) http.Handler {
	shell, _ := fs.ReadFile(app, "index.html")
	files := http.StripPrefix("/app", http.FileServerFS(app))

	serveShell := func(w http.ResponseWriter, r *http.Request) {
		if shell == nil {
			http.Error(w, "The web app is not built: run `npm run build` in web/, then rebuild the server.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(shell))
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method != http.MethodGet && r.Method != http.MethodHead:
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)

		// v1 page URLs (old QR codes, bookmarks).
		case v1Page.MatchString(p):
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
		case p == "/register" || p == "/register/":
			http.Redirect(w, r, "/admin", http.StatusMovedPermanently)

		// Service worker at the site root so it covers every page.
		case p == "/sw.js":
			w.Header().Set("Cache-Control", "no-cache")
			serveFile(w, r, files, app, "/app/sw.js")

		case strings.HasPrefix(p, "/app/") && isFile(app, strings.TrimPrefix(p, "/app/")):
			if strings.HasPrefix(p, "/app/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // hashed names
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			if p == "/app/index.html" {
				serveShell(w, r)
				return
			}
			files.ServeHTTP(w, r)
		case strings.HasPrefix(p, "/app/assets/"):
			http.NotFound(w, r) // an old build's asset: don't answer with the shell

		// Everything else (/, /e/<slug>/…, /admin) is a page of the web app.
		default:
			serveShell(w, r)
		}
	})
	return gzipHandler(securityHeaders(mux))
}

func isFile(fsys fs.FS, name string) bool {
	st, err := fs.Stat(fsys, name)
	return err == nil && !st.IsDir()
}

func serveFile(w http.ResponseWriter, r *http.Request, files http.Handler, app fs.FS, path string) {
	if !isFile(app, strings.TrimPrefix(path, "/app/")) {
		http.NotFound(w, r)
		return
	}
	r2 := r.Clone(r.Context())
	r2.URL.Path = path
	files.ServeHTTP(w, r2)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

// --- gzip ------------------------------------------------------------------
// The event JSON shrinks about 8x, which matters on a race field's 4G.

var compressible = []string{"application/json", "text/", "application/javascript", "image/svg+xml", "application/manifest+json"}

var gzPool = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(nil, gzip.DefaultCompression); return w }}

func gzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		r.Header.Del("Range") // ranges of a compressed body would be wrong
		gw := &gzipWriter{ResponseWriter: w}
		defer gw.finish()
		next.ServeHTTP(gw, r)
	})
}

type gzipWriter struct {
	http.ResponseWriter
	gz      *gzip.Writer
	decided bool
}

func (g *gzipWriter) WriteHeader(status int) {
	if !g.decided {
		g.decided = true
		h := g.Header()
		h.Add("Vary", "Accept-Encoding")
		ct := h.Get("Content-Type")
		if status == http.StatusOK && h.Get("Content-Encoding") == "" && hasPrefix(ct, compressible) {
			h.Del("Content-Length")
			h.Set("Content-Encoding", "gzip")
			g.gz = gzPool.Get().(*gzip.Writer)
			g.gz.Reset(g.ResponseWriter)
		}
	}
	g.ResponseWriter.WriteHeader(status)
}

func (g *gzipWriter) Write(b []byte) (int, error) {
	if !g.decided {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(b))
		}
		g.WriteHeader(http.StatusOK)
	}
	if g.gz != nil {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipWriter) finish() {
	if g.gz != nil {
		g.gz.Close()
		gzPool.Put(g.gz)
	}
}

func hasPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
