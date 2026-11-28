package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Every test gets a fresh in-memory database with one event, like a race day just created.
type env struct {
	t     *testing.T
	app   *App
	store *Store
	slug  string
	token string
}

func setup(t *testing.T, cfg Config) *env {
	t.Helper()
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	date := "2026-11-27"
	c, err := store.Create("GFPV Cup — Round 3", &date)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, app: New(store, cfg), store: store, slug: c.Slug, token: c.Token}
}

type res struct {
	status int
	header http.Header
	raw    []byte
}

func (r res) body() map[string]any {
	var m map[string]any
	json.Unmarshal(r.raw, &m)
	return m
}

func (e *env) req(method, path string, body any, headers ...string) res {
	e.t.Helper()
	var raw []byte
	switch b := body.(type) {
	case nil:
	case string:
		raw = []byte(b)
	default:
		var err error
		if raw, err = json.Marshal(b); err != nil {
			e.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.app.ServeHTTP(w, r)
	return res{status: w.Code, header: w.Header(), raw: w.Body.Bytes()}
}

func (e *env) bearer() []string { return []string{"Authorization", "Bearer " + e.token} }

func (e *env) get() map[string]any {
	e.t.Helper()
	r := e.req("GET", "/api/v2/events/"+e.slug, nil)
	if r.status != 200 {
		e.t.Fatalf("GET event: %d %s", r.status, r.raw)
	}
	return r.body()
}

func fixture(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// clone deep-copies a decoded fixture so tests can change it.
func clone(v map[string]any) map[string]any {
	raw, _ := json.Marshal(v)
	var out map[string]any
	json.Unmarshal(raw, &out)
	return out
}

func list(v any) []any { l, _ := v.([]any); return l }
func obj(v any) map[string]any {
	o, _ := v.(map[string]any)
	return o
}

// byID sorts a list of objects by id so order doesn't matter in comparisons.
func byID(v any) []any {
	l := append([]any{}, list(v)...)
	sort.Slice(l, func(i, j int) bool { return obj(l[i])["id"].(float64) < obj(l[j])["id"].(float64) })
	return l
}

func find(v any, id float64) map[string]any {
	for _, it := range list(v) {
		if obj(it)["id"] == id {
			return obj(it)
		}
	}
	return nil
}

func check(t *testing.T, cond bool, format string, args ...any) {
	t.Helper()
	if !cond {
		t.Errorf(format, args...)
	}
}

func TestHealth(t *testing.T) {
	e := setup(t, Config{})
	r := e.req("GET", "/api/v2/health", nil)
	check(t, r.status == 200 && r.body()["protocol"] == float64(2), "health returns protocol 2: %s", r.raw)
}

func TestUnknownRoutesAndEvents(t *testing.T) {
	e := setup(t, Config{})
	check(t, e.req("GET", "/api/v2/nope", nil).status == 404, "404 on unknown path")
	check(t, e.req("GET", "/api/v2/events/does-not-exist", nil).status == 404, "404 on unknown event")
	check(t, e.req("DELETE", "/api/v2/events/"+e.slug, nil).status == 405, "405 on wrong method")
	r := e.req("OPTIONS", "/api/v2/events/"+e.slug, nil)
	check(t, r.status == 204 && r.header.Get("Access-Control-Allow-Origin") == "*", "CORS preflight")
}

func TestEmptyEventAndETag(t *testing.T) {
	e := setup(t, Config{})
	r := e.req("GET", "/api/v2/events/"+e.slug, nil)
	b := r.body()
	check(t, r.status == 200, "GET 200")
	check(t, b["revision"] == float64(0) && len(list(b["heats"])) == 0 && b["heats"] != nil && obj(b["live"])["state"] == "idle", "empty state: %s", r.raw)
	check(t, obj(b["event"])["name"] == "GFPV Cup — Round 3", "unicode name round-trips")
	etag := r.header.Get("ETag")
	check(t, etag == fmt.Sprintf(`W/"%s-0"`, e.slug), "etag format: %s", etag)
	path := "/api/v2/events/" + e.slug
	check(t, e.req("GET", path, nil, "If-None-Match", etag).status == 304, "304 on matching etag")
	check(t, e.req("GET", path, nil, "If-None-Match", fmt.Sprintf(`W/"%s-0-gzip"`, e.slug)).status == 304, "304 on etag rewritten by a compressing proxy")
	check(t, e.req("GET", path, nil, "If-None-Match", `W/"x-1", `+etag).status == 304, "304 on etag list")
	check(t, e.req("GET", path, nil, "If-None-Match", fmt.Sprintf(`W/"%s-1"`, e.slug)).status == 200, "200 on stale etag")
}

func TestAuth(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	path := "/api/v2/events/" + e.slug + "/snapshot"
	check(t, e.req("PUT", path, snap).status == 401, "no token -> 401")
	check(t, e.req("PUT", path, snap, "Authorization", "Bearer nope").status == 401, "bad token -> 401")
	check(t, e.req("PUT", path, snap, "X-GFPV-Token", e.token).status == 200, "X-GFPV-Token accepted")
	check(t, e.req("PUT", path, snap, e.bearer()...).status == 200, "Bearer accepted")
}

func TestSnapshotRoundTrip(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	r := e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", snap, e.bearer()...)
	check(t, r.status == 200 && r.body()["revision"] == float64(1), "snapshot accepted, revision 1: %s", r.raw)

	b := e.get()
	check(t, b["revision"] == float64(1), "GET revision 1")
	for _, k := range []string{"classes", "pilots", "heats", "races"} {
		check(t, reflect.DeepEqual(byID(b[k]), byID(snap[k])), "%s identical after round-trip", k)
	}
	check(t, reflect.DeepEqual(b["live"], snap["live"]), "live identical")
	seed := obj(obj(list(find(b["heats"], 201)["slots"])[0])["seed"])
	check(t, reflect.DeepEqual(seed, map[string]any{"type": "class", "id": float64(1), "rank": float64(1)}), "class seed kept")
	slot := obj(list(find(b["heats"], 209)["slots"])[0])
	check(t, slot["pilot_id"] == nil && obj(slot["seed"])["type"] == "heat", "unresolved seeded slot kept")
	first := obj(list(obj(list(b["races"])[0])["results"])[0])
	check(t, first["position"] == float64(1) && len(list(first["laps"])) > 0, "results ordered by position with laps")
}

func TestRecordedRotorHazardSnapshot(t *testing.T) {
	e := setup(t, Config{})
	real := fixture(t, "snapshot_rh452_recorded.json")
	r := e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", real, e.bearer()...)
	check(t, r.status == 200, "real plugin output accepted: %s", r.raw)
	check(t, reflect.DeepEqual(byID(e.get()["heats"]), byID(real["heats"])), "real heats round-trip")
}

func TestDeltaBumpsETag(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	delta := fixture(t, "delta_race7_done.json")
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", snap, e.bearer()...)
	etag1 := e.req("GET", "/api/v2/events/"+e.slug, nil).header.Get("ETag")

	r := e.req("POST", "/api/v2/events/"+e.slug+"/delta", delta, e.bearer()...)
	check(t, r.status == 200 && r.body()["revision"] == float64(2), "delta accepted, revision 2: %s", r.raw)
	g := e.req("GET", "/api/v2/events/"+e.slug, nil, "If-None-Match", etag1)
	check(t, g.status == 200, "old etag no longer matches")
	b := g.body()
	check(t, len(list(b["races"])) == len(list(snap["races"]))+1, "race added")
	live := obj(b["live"])
	check(t, live["current_heat_id"] == float64(208) && live["state"] == "idle", "live updated: %v", live)
	check(t, obj(list(find(b["heats"], 212)["slots"])[0])["pilot_id"] != nil, "race 12 got race 7 finisher")
	check(t, len(list(b["heats"])) == len(list(snap["heats"])), "heat count unchanged")
	check(t, len(list(obj(list(b["classes"])[0])["ranking"])) == 16, "ranking untouched by delta without classes")
}

func TestDeltaLiveOnly(t *testing.T) {
	e := setup(t, Config{})
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", fixture(t, "snapshot_raceday.json"), e.bearer()...)
	r := e.req("POST", "/api/v2/events/"+e.slug+"/delta",
		map[string]any{"protocol": 2, "live": map[string]any{"current_heat_id": 207, "state": "staging", "updated_at": 1}}, e.bearer()...)
	check(t, r.body()["revision"] == float64(2), "revision bumped")
	check(t, obj(e.get()["live"])["state"] == "staging", "state staging")
}

func TestDeltaDeletionsCascade(t *testing.T) {
	e := setup(t, Config{})
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", fixture(t, "snapshot_raceday.json"), e.bearer()...)
	delta := "/api/v2/events/" + e.slug + "/delta"

	e.req("POST", delta, map[string]any{"protocol": 2, "deleted": map[string]any{"heats": []int{201}}}, e.bearer()...)
	b := e.get()
	check(t, find(b["heats"], 201) == nil, "heat 201 gone")
	for _, r := range list(b["races"]) {
		check(t, obj(r)["heat_id"] != float64(201), "its races gone")
	}
	var orphans int
	e.store.DB().QueryRow(`SELECT COUNT(*) FROM results WHERE race_rh_id NOT IN (SELECT rh_id FROM races)`).Scan(&orphans)
	check(t, orphans == 0, "no orphan results")

	e.req("POST", delta, map[string]any{"protocol": 2, "deleted": map[string]any{"classes": []int{1}}}, e.bearer()...)
	b = e.get()
	check(t, len(list(b["classes"])) == 1, "class 1 gone")
	for _, h := range list(b["heats"]) {
		check(t, obj(h)["class_id"] != float64(1), "class 1 heats gone")
	}
	var left int
	e.store.DB().QueryRow(`SELECT COUNT(*) FROM rankings`).Scan(&left)
	check(t, left == 0, "class 1 ranking gone")
}

func TestSnapshotReplacesEverything(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", snap, e.bearer()...)
	small := clone(snap)
	small["heats"] = list(snap["heats"])[:2]
	small["races"] = []any{}
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", small, e.bearer()...)
	b := e.get()
	check(t, len(list(b["heats"])) == 2 && len(list(b["races"])) == 0, "old heats and races removed")
}

func TestValidation(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	put := func(body any) res { return e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", body, e.bearer()...) }
	msg := func(r res) string { s, _ := r.body()["message"].(string); return s }

	check(t, put("{nope").status == 400, "bad json -> 400")
	check(t, put(`{"protocol": 2} []`).status == 400, "trailing data -> 400")
	r := put(map[string]any{"classes": []any{}})
	check(t, r.status == 422 && strings.Contains(msg(r), "protocol"), "missing protocol -> 422: %s", r.raw)
	check(t, put(`{"protocol": 2.0, "classes": [], "pilots": [], "heats": [], "races": [], "live": {}}`).status == 422, "float protocol -> 422")
	s := clone(snap)
	delete(s, "live")
	check(t, put(s).status == 422, "snapshot without live -> 422")
	s = clone(snap)
	obj(list(s["classes"])[1])["kind"] = "elimination"
	r = put(s)
	check(t, r.status == 422 && strings.Contains(msg(r), "classes[1].kind"), "bad enum reports path: %s", r.raw)
	s = clone(snap)
	s["heats"] = append(list(s["heats"]), list(s["heats"])[0])
	check(t, put(s).status == 422, "duplicate heat id -> 422")
	s = clone(snap)
	list(obj(list(obj(list(s["races"])[0])["results"])[0])["laps"])[0] = "19.5"
	check(t, put(s).status == 422, "string lap -> 422")
	s = clone(snap)
	list(obj(list(obj(list(s["races"])[0])["results"])[0])["laps"])[0] = 19.5
	check(t, put(s).status == 422, "float lap -> 422")
	s = clone(snap)
	obj(list(s["pilots"])[0])["callsign"] = strings.Repeat("x", 121)
	check(t, put(s).status == 422, "too long callsign -> 422")
	s = clone(snap)
	obj(list(s["pilots"])[0])["callsign"] = strings.Repeat("é", 120)
	check(t, put(s).status == 200, "120 accented characters fit")
	s = clone(snap)
	obj(list(s["pilots"])[0])["color"] = "red;background:url(x)"
	check(t, put(s).status == 422, "non-hex color -> 422")
	s = clone(snap)
	s["deleted"] = map[string]any{}
	check(t, put(s).status == 422, "deleted in a snapshot -> 422")
	r = e.req("POST", "/api/v2/events/"+e.slug+"/delta", map[string]any{"protocol": 2, "deleted": map[string]any{"heats": []string{"1"}}}, e.bearer()...)
	check(t, r.status == 422, "string delete id -> 422")
	// Only the one valid push above was written.
	check(t, e.get()["revision"] == float64(1), "rejected pushes write nothing")
}

func TestHTMLStoredAsText(t *testing.T) {
	e := setup(t, Config{})
	s := fixture(t, "snapshot_raceday.json")
	obj(list(s["pilots"])[0])["callsign"] = "<img src=x onerror=alert(1)>"
	e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", s, e.bearer()...)
	found := false
	for _, p := range list(e.get()["pilots"]) {
		found = found || obj(p)["callsign"] == "<img src=x onerror=alert(1)>"
	}
	check(t, found, "callsign kept verbatim (escaping is the UI job)")
}

func TestBodyLimit(t *testing.T) {
	e := setup(t, Config{MaxBody: 100})
	r := e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", fixture(t, "snapshot_raceday.json"), e.bearer()...)
	check(t, r.status == 413, "too large -> 413, got %d", r.status)
}

func TestLockedAndArchived(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	e.store.SetStatus(e.slug, "locked")
	check(t, e.req("PUT", "/api/v2/events/"+e.slug+"/snapshot", snap, e.bearer()...).status == 423, "locked -> 423")
	check(t, len(list(e.req("GET", "/api/v2/events", nil).body()["events"])) == 1, "locked still listed")
	e.store.SetStatus(e.slug, "archived")
	r := e.req("GET", "/api/v2/events", nil)
	check(t, r.body()["events"] != nil && len(list(r.body()["events"])) == 0, "archived not listed: %s", r.raw)
	check(t, e.req("GET", "/api/v2/events/"+e.slug, nil).status == 200, "archived readable by slug")
}

func TestTokenRotation(t *testing.T) {
	e := setup(t, Config{})
	snap := fixture(t, "snapshot_raceday.json")
	newToken, _ := e.store.RotateToken(e.slug)
	path := "/api/v2/events/" + e.slug + "/snapshot"
	check(t, e.req("PUT", path, snap, e.bearer()...).status == 401, "old token rejected")
	check(t, e.req("PUT", path, snap, "Authorization", "Bearer "+newToken).status == 200, "new token accepted")
}

func basicAuth(pw string) []string {
	return []string{"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte("admin:"+pw))}
}

func TestAdminAuth(t *testing.T) {
	off := setup(t, Config{})
	check(t, off.req("GET", "/api/v2/admin/events", nil).status == 403, "admin off without a password")

	hash, _ := bcrypt.GenerateFromPassword([]byte("correct horse"), bcrypt.MinCost)
	for name, cfg := range map[string]Config{
		"hash":  {AdminPasswordHash: string(hash)},
		"plain": {AdminPassword: "correct horse"},
	} {
		e := setup(t, cfg)
		r := e.req("GET", "/api/v2/admin/events", nil)
		check(t, r.status == 401 && r.header.Get("WWW-Authenticate") == "", "%s: no password -> 401 without browser dialog", name)
		check(t, e.req("GET", "/api/v2/admin/events", nil, basicAuth("wrong")...).status == 401, "%s: wrong password -> 401", name)
		r = e.req("GET", "/api/v2/admin/events", nil, basicAuth("correct horse")...)
		check(t, r.status == 200 && len(list(r.body()["events"])) == 1, "%s: right password lists events", name)
		check(t, r.header.Get("Cache-Control") == "no-store", "%s: admin answers are not cached", name)
		check(t, e.req("GET", "/api/v2/events/x/snapshot", nil, basicAuth("correct horse")...).status == 405, "%s: admin password does not open push", name)
	}
	// A hash made by PHP's password_hash() (old config.php) still works.
	php := setup(t, Config{AdminPasswordHash: strings.Replace(string(hash), "$2a$", "$2y$", 1)})
	check(t, php.req("GET", "/api/v2/admin/events", nil, basicAuth("correct horse")...).status == 200, "$2y$ hash accepted")
}

func TestAdminManagesEvents(t *testing.T) {
	e := setup(t, Config{AdminPassword: "correct horse"})
	snap := fixture(t, "snapshot_raceday.json")
	auth := basicAuth("correct horse")

	check(t, e.req("POST", "/api/v2/admin/events", map[string]any{"name": ""}, auth...).status == 422, "empty name refused")
	check(t, e.req("POST", "/api/v2/admin/events", map[string]any{"name": "X", "date": "2026-02-30"}, auth...).status == 422, "impossible date refused")
	r := e.req("POST", "/api/v2/admin/events", map[string]any{"name": "Coupe de Noël", "date": "2026-12-20"}, auth...)
	made := r.body()
	slug, _ := made["slug"].(string)
	token, _ := made["token"].(string)
	check(t, r.status == 201 && strings.HasPrefix(slug, "coupe-de-noel-") && len(token) >= 32, "create returns slug and token: %s", r.raw)
	check(t, e.req("PUT", "/api/v2/events/"+slug+"/snapshot", snap, "Authorization", "Bearer "+token).status == 200, "new token pushes")

	row := obj(list(e.req("GET", "/api/v2/admin/events", nil, auth...).body()["events"])[0])
	check(t, row["slug"] == slug && obj(row["counts"])["pilots"] == float64(len(list(snap["pilots"]))) && row["plugin_version"] != nil,
		"list shows counts and plugin version: %v", row)

	pub := func() map[string]any { return e.req("GET", "/api/v2/events/"+slug, nil).body() }
	before := pub()["revision"].(float64)
	r = e.req("PATCH", "/api/v2/admin/events/"+slug, map[string]any{"name": "Coupe de Noël 2026", "status": "locked"}, auth...)
	check(t, r.status == 200 && r.body()["name"] == "Coupe de Noël 2026" && r.body()["status"] == "locked", "rename and lock: %s", r.raw)
	after := pub()
	check(t, after["revision"].(float64) > before && obj(after["event"])["status"] == "locked", "phones see the change (revision bumped)")
	check(t, obj(after["event"])["date"] == "2026-12-20", "date kept when only the name changes")
	check(t, e.req("PUT", "/api/v2/events/"+slug+"/snapshot", snap, "Authorization", "Bearer "+token).status == 423, "locked event refuses pushes")
	check(t, e.req("PATCH", "/api/v2/admin/events/"+slug, map[string]any{"status": "gone"}, auth...).status == 422, "unknown status refused")
	r = e.req("PATCH", "/api/v2/admin/events/"+slug, map[string]any{"date": nil}, auth...)
	check(t, r.status == 200 && r.body()["date"] == nil, "date cleared")

	newToken, _ := e.req("POST", "/api/v2/admin/events/"+slug+"/token", nil, auth...).body()["token"].(string)
	e.req("PATCH", "/api/v2/admin/events/"+slug, map[string]any{"status": "live"}, auth...)
	check(t, e.req("PUT", "/api/v2/events/"+slug+"/snapshot", snap, "Authorization", "Bearer "+token).status == 401, "old token dead after rotation")
	check(t, e.req("PUT", "/api/v2/events/"+slug+"/snapshot", snap, "Authorization", "Bearer "+newToken).status == 200, "rotated token pushes")
	check(t, e.req("PATCH", "/api/v2/admin/events/nope", map[string]any{"status": "live"}, auth...).status == 404, "unknown event 404")
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Coupe de Noël":  "coupe-de-noel-",
		"GFPV Cup — R3":  "gfpv-cup-r3-",
		"  ***  ":        "event-",
		"Évry Été 2026!": "evry-ete-2026-",
	} {
		got := makeSlug(in)
		check(t, strings.HasPrefix(got, want) && len(got) == len(want)+4, "makeSlug(%q) = %q", in, got)
	}
}
