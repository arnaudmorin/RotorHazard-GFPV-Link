// Package api is the GFPV Link HTTP API (docs/protocol.md) on top of SQLite.
package api

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	Protocol = 2
	Version  = "2.0.0"
)

// Config holds the server settings.
type Config struct {
	MaxBody       int64         // max accepted push body, bytes
	BadTokenDelay time.Duration // wait before answering a bad token or password (slows brute force)
	// Web admin (/admin). AdminPasswordHash (bcrypt) wins over AdminPassword. Both empty = admin off.
	AdminPassword     string
	AdminPasswordHash string
	Log               *log.Logger
}

// HTTPError becomes a JSON error answer: {"error": Code, "message": Message}.
type HTTPError struct {
	Status  int
	Code    string
	Message string
}

func (e *HTTPError) Error() string { return e.Message }

func httpErr(status int, code, format string, args ...any) *HTTPError {
	return &HTTPError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

// App serves /api/*.
type App struct {
	store *Store
	cfg   Config
}

func New(store *Store, cfg Config) *App {
	if cfg.MaxBody == 0 {
		cfg.MaxBody = 4 << 20
	}
	if cfg.Log == nil {
		cfg.Log = log.New(io.Discard, "", 0)
	}
	return &App{store: store, cfg: cfg}
}

// response is what a route returns; ServeHTTP writes it.
type response struct {
	status  int
	headers map[string]string
	body    any // JSON-encoded unless nil
}

func jsonRes(status int, body any) *response {
	return &response{status: status, headers: map[string]string{}, body: body}
}

var (
	eventPath      = regexp.MustCompile(`^/api/v2/events/([a-z0-9-]{1,64})(?:/(snapshot|delta))?$`)
	adminEventPath = regexp.MustCompile(`^/events/([a-z0-9-]{1,64})(/token)?$`)
	bearer         = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)
	basic          = regexp.MustCompile(`(?i)^Basic\s+(\S+)$`)
	encSuffix      = regexp.MustCompile(`-(gzip|br|zstd)"$`)
	isoDate        = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	res, err := a.route(r)
	if err != nil {
		var he *HTTPError
		if !errors.As(err, &he) {
			a.cfg.Log.Printf("ERROR %s %s: %v", r.Method, r.URL.Path, err)
			he = httpErr(500, "server_error", "Internal error")
		}
		res = jsonRes(he.Status, map[string]string{"error": he.Code, "message": he.Message})
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
	for k, v := range res.headers {
		h.Set(k, v)
	}
	if res.body == nil || res.status == http.StatusNotModified {
		w.WriteHeader(res.status)
		return
	}
	body, err := json.Marshal(res.body)
	if err != nil {
		a.cfg.Log.Printf("ERROR encode: %v", err)
		http.Error(w, `{"error":"server_error","message":"Internal error"}`, 500)
		return
	}
	h.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(res.status)
	w.Write(body)
}

func (a *App) route(r *http.Request) (*response, error) {
	path := strings.TrimRight(r.URL.Path, "/")
	if path == "" {
		path = "/"
	}
	m := r.Method

	if m == http.MethodOptions {
		return &response{status: 204, headers: map[string]string{
			"Access-Control-Allow-Methods": "GET, OPTIONS",
			"Access-Control-Allow-Headers": "If-None-Match",
			"Access-Control-Max-Age":       "86400",
		}}, nil
	}
	if path == "/api/v2/health" && m == http.MethodGet {
		return jsonRes(200, map[string]any{"protocol": Protocol, "server": Version}), nil
	}
	if path == "/api/v2/events" && m == http.MethodGet {
		list, err := a.store.ListVisible()
		if err != nil {
			return nil, err
		}
		res := jsonRes(200, map[string]any{"events": list})
		res.headers["Cache-Control"] = "no-cache"
		return res, nil
	}
	if strings.HasPrefix(path, "/api/v2/admin/") {
		if err := a.requireAdmin(r); err != nil {
			return nil, err
		}
		res, err := a.admin(r, strings.TrimPrefix(path, "/api/v2/admin"))
		if err != nil {
			return nil, err
		}
		res.headers["Cache-Control"] = "no-store"
		return res, nil
	}
	if mm := eventPath.FindStringSubmatch(path); mm != nil {
		slug, action := mm[1], mm[2]
		switch {
		case action == "" && m == http.MethodGet:
			return a.getEvent(r, slug)
		case action == "snapshot" && m == http.MethodPut:
			return a.push(r, slug, true)
		case action == "delta" && m == http.MethodPost:
			return a.push(r, slug, false)
		}
		return nil, httpErr(405, "method_not_allowed", "%s not allowed here", m)
	}
	return nil, httpErr(404, "not_found", "No such endpoint")
}

func (a *App) getEvent(r *http.Request, slug string) (*response, error) {
	e, err := a.requireEvent(slug)
	if err != nil {
		return nil, err
	}
	// Most polls end here: the phone already has this revision.
	etag := fmt.Sprintf(`W/"%s-%d"`, e.Slug, e.Revision)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		return &response{status: 304, headers: map[string]string{"ETag": etag, "Cache-Control": "no-cache"}}, nil
	}
	pub, err := a.store.ReadEvent(e)
	if err != nil {
		return nil, err
	}
	res := jsonRes(200, pub)
	res.headers["ETag"] = fmt.Sprintf(`W/"%s-%d"`, pub.Event.Slug, pub.Revision) // a push may have landed since
	res.headers["Cache-Control"] = "no-cache"
	return res, nil
}

// etagMatches compares without an encoding suffix: a reverse proxy that compresses
// may send the ETag as W/"x-gzip" (or -br), and browsers send that back.
// If-None-Match may also be a list.
func etagMatches(header, etag string) bool {
	if header == "" {
		return false
	}
	for _, c := range strings.Split(header, ",") {
		c = encSuffix.ReplaceAllString(strings.TrimSpace(c), `"`)
		if c == etag || c == "*" {
			return true
		}
	}
	return false
}

func (a *App) push(r *http.Request, slug string, snapshot bool) (*response, error) {
	e, err := a.requireEvent(slug)
	if err != nil {
		return nil, err
	}
	token := r.Header.Get("X-GFPV-Token")
	if token == "" {
		if mm := bearer.FindStringSubmatch(r.Header.Get("Authorization")); mm != nil {
			token = mm[1]
		}
	}
	if token == "" || !e.TokenMatches(token) {
		a.cfg.Log.Printf("WARN [%s] bad token from %s", slug, r.RemoteAddr)
		time.Sleep(a.cfg.BadTokenDelay)
		return nil, httpErr(401, "bad_token", "Missing or wrong push token")
	}
	if e.Status != "live" {
		return nil, httpErr(423, "locked", "Event is %s", e.Status)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, a.cfg.MaxBody+1))
	if err != nil {
		return nil, httpErr(400, "bad_body", "Could not read the body")
	}
	if int64(len(body)) > a.cfg.MaxBody {
		return nil, httpErr(413, "too_large", "Body too large")
	}
	raw, err := decodeJSON(body)
	if err != nil {
		return nil, httpErr(400, "bad_json", "%s", err.Error())
	}
	p, err := ValidatePayload(raw, snapshot)
	if err != nil {
		return nil, err
	}
	var rev int64
	if snapshot {
		rev, err = a.store.ApplySnapshot(e.ID, p)
	} else {
		rev, err = a.store.ApplyDelta(e.ID, p)
	}
	if err != nil {
		return nil, err
	}
	kind := "delta"
	if snapshot {
		kind = "snapshot"
	}
	a.cfg.Log.Printf("INFO [%s] %s ok rev=%d bytes=%d", slug, kind, rev, len(body))
	return jsonRes(200, map[string]any{"ok": true, "revision": rev}), nil
}

// requireAdmin checks the admin password, sent as HTTP Basic auth by the admin page.
// No WWW-Authenticate header is sent, so browsers show the page's own login form
// instead of their dialog.
func (a *App) requireAdmin(r *http.Request) error {
	if a.cfg.AdminPasswordHash == "" && a.cfg.AdminPassword == "" {
		return httpErr(403, "admin_disabled", "Admin is off: set GFPV_ADMIN_PASSWORD (or GFPV_ADMIN_PASSWORD_HASH) and restart")
	}
	if mm := basic.FindStringSubmatch(r.Header.Get("Authorization")); mm != nil {
		password := ""
		if decoded, err := base64.StdEncoding.DecodeString(mm[1]); err == nil {
			if _, pw, ok := strings.Cut(string(decoded), ":"); ok {
				password = pw
			}
		}
		if password != "" && a.passwordOK(password) {
			return nil
		}
		a.cfg.Log.Printf("WARN bad admin password from %s", r.RemoteAddr)
		time.Sleep(a.cfg.BadTokenDelay)
	}
	return httpErr(401, "admin_auth", "Admin password required")
}

func (a *App) passwordOK(password string) bool {
	if a.cfg.AdminPasswordHash != "" {
		return bcrypt.CompareHashAndPassword([]byte(a.cfg.AdminPasswordHash), []byte(password)) == nil
	}
	return subtle.ConstantTimeCompare([]byte(a.cfg.AdminPassword), []byte(password)) == 1
}

func (a *App) admin(r *http.Request, path string) (*response, error) {
	m := r.Method
	if path == "/events" {
		switch m {
		case http.MethodGet:
			list, err := a.store.ListAll()
			if err != nil {
				return nil, err
			}
			return jsonRes(200, map[string]any{"events": list}), nil
		case http.MethodPost:
			body, err := jsonBody(r)
			if err != nil {
				return nil, err
			}
			name, err := eventName(body)
			if err != nil {
				return nil, err
			}
			date, err := eventDate(body)
			if err != nil {
				return nil, err
			}
			created, err := a.store.Create(name, date)
			if err != nil {
				return nil, err
			}
			a.cfg.Log.Printf("INFO [%s] admin created event", created.Slug)
			return jsonRes(201, created), nil
		}
		return nil, httpErr(405, "method_not_allowed", "%s not allowed here", m)
	}
	mm := adminEventPath.FindStringSubmatch(path)
	if mm == nil {
		return nil, httpErr(404, "not_found", "No such endpoint")
	}
	e, err := a.requireEvent(mm[1])
	if err != nil {
		return nil, err
	}
	slug := e.Slug
	if mm[2] == "/token" {
		if m != http.MethodPost {
			return nil, httpErr(405, "method_not_allowed", "%s not allowed here", m)
		}
		token, err := a.store.RotateToken(slug)
		if err != nil {
			return nil, err
		}
		a.cfg.Log.Printf("INFO [%s] admin rotated token", slug)
		return jsonRes(200, Created{Slug: slug, Token: token}), nil
	}
	if m != http.MethodPatch {
		return nil, httpErr(405, "method_not_allowed", "%s not allowed here", m)
	}
	body, err := jsonBody(r)
	if err != nil {
		return nil, err
	}
	_, hasName := body["name"]
	_, hasDate := body["date"]
	if hasName || hasDate {
		name, date := e.Name, e.Date
		if hasName {
			if name, err = eventName(body); err != nil {
				return nil, err
			}
		}
		if hasDate {
			if date, err = eventDate(body); err != nil {
				return nil, err
			}
		}
		if err := a.store.Update(slug, name, date); err != nil {
			return nil, err
		}
	}
	if st, ok := body["status"]; ok {
		s, _ := st.(string)
		if !contains(Statuses, s) {
			return nil, httpErr(422, "invalid", "status must be one of %s", strings.Join(Statuses, ", "))
		}
		if _, err := a.store.SetStatus(slug, s); err != nil {
			return nil, err
		}
	}
	a.cfg.Log.Printf("INFO [%s] admin updated event %v", slug, body)
	list, err := a.store.ListAll()
	if err != nil {
		return nil, err
	}
	for _, row := range list {
		if row.Slug == slug {
			return jsonRes(200, row), nil
		}
	}
	return nil, httpErr(404, "not_found", "Unknown event")
}

func jsonBody(r *http.Request) (map[string]any, error) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		return nil, httpErr(400, "bad_body", "Could not read the body")
	}
	if len(raw) == 0 {
		return map[string]any{}, nil
	}
	v, err := decodeJSON(raw)
	if err != nil {
		return nil, httpErr(400, "bad_json", "%s", err.Error())
	}
	o, ok := v.(map[string]any)
	if !ok {
		return nil, httpErr(400, "bad_json", "Expected a JSON object")
	}
	return o, nil
}

func eventName(body map[string]any) (string, error) {
	name, _ := body["name"].(string)
	name = strings.Trim(name, " \t\n\r\x00\x0B")
	if name == "" || utf8.RuneCountInString(name) > 120 {
		return "", httpErr(422, "invalid", "name: 1 to 120 characters")
	}
	return name, nil
}

func eventDate(body map[string]any) (*string, error) {
	v := body["date"]
	if v == nil || v == "" {
		return nil, nil
	}
	s, ok := v.(string)
	if ok && isoDate.MatchString(s) {
		if _, err := time.Parse("2006-01-02", s); err == nil {
			return &s, nil
		}
	}
	return nil, httpErr(422, "invalid", "date: YYYY-MM-DD")
}

func (a *App) requireEvent(slug string) (*Event, error) {
	e, err := a.store.FindBySlug(slug)
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, httpErr(404, "not_found", "Unknown event")
	}
	return e, nil
}
