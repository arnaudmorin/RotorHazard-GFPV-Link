package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Types shared by push payloads (input) and the public event (output), see docs/protocol.md.

type Class struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	Format       *string `json:"format"`
	Order        int64   `json:"order"`
	RankingLabel *string `json:"ranking_label"`
	Ranking      []Rank  `json:"ranking"` // input: nil = not sent, keep the stored ranking
}

type Rank struct {
	PilotID  int64   `json:"pilot_id"`
	Position int64   `json:"position"`
	Metric   *string `json:"metric"`
}

type Pilot struct {
	ID       int64   `json:"id"`
	Callsign string  `json:"callsign"`
	Name     *string `json:"name"`
	Color    *string `json:"color"`
}

type Heat struct {
	ID      int64  `json:"id"`
	ClassID *int64 `json:"class_id"`
	Name    string `json:"name"`
	Order   int64  `json:"order"`
	Status  string `json:"status"`
	Slots   []Slot `json:"slots"`
}

type Slot struct {
	Node    int64  `json:"node"`
	PilotID *int64 `json:"pilot_id"`
	Freq    *Freq  `json:"freq"`
	Seed    *Seed  `json:"seed"`
}

type Freq struct {
	Label *string `json:"label"`
	MHz   *int64  `json:"mhz"`
}

type Seed struct {
	Type string `json:"type"`
	ID   int64  `json:"id"`
	Rank int64  `json:"rank"`
}

type Race struct {
	ID        int64    `json:"id"`
	HeatID    int64    `json:"heat_id"`
	ClassID   *int64   `json:"class_id"`
	Round     int64    `json:"round"`
	StartedAt *int64   `json:"started_at"`
	Results   []Result `json:"results"`
}

type Result struct {
	PilotID   int64   `json:"pilot_id"`
	Position  *int64  `json:"position"`
	Laps      []int64 `json:"laps"`
	TotalMs   *int64  `json:"total_ms"`
	BestLapMs *int64  `json:"best_lap_ms"`
}

type Live struct {
	CurrentHeatID *int64 `json:"current_heat_id"`
	State         string `json:"state"`
	UpdatedAt     *int64 `json:"updated_at"`
}

// Payload is a validated push. A nil list means "not sent"; a sent list is never nil.
type Payload struct {
	PluginVersion *string
	Classes       []Class
	Pilots        []Pilot
	Heats         []Heat
	Races         []Race
	Live          *Live
	Deleted       struct{ Classes, Heats, Races, Pilots []int64 }
}

const maxStr = 120

var limits = map[string]int{
	"classes": 500, "pilots": 2000, "heats": 5000, "races": 10000,
	"slots": 16, "results": 16, "laps": 500, "ranking": 2000, "deleted": 10000,
}

var (
	kinds        = []string{"qualifier", "bracket", "other"}
	heatStatuses = []string{"planned", "projected", "confirmed"}
	liveStates   = []string{"idle", "staging", "racing", "done"}
	seedTypes    = []string{"heat", "class"}
	hexColor     = regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`)
)

// decodeJSON parses a whole body into generic values, keeping numbers exact.
func decodeJSON(body []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after the JSON value")
	}
	return v, nil
}

// validator turns the first problem into a 422 that names the field path.
type validator struct{}

func (validator) fail(path, why string) {
	if path != "" {
		why = path + ": " + why
	}
	panic(&HTTPError{Status: 422, Code: "invalid", Message: why})
}

// ValidatePayload checks a decoded push body. Snapshots need every section and no deletions.
func ValidatePayload(raw any, snapshot bool) (p *Payload, err error) {
	defer func() {
		if r := recover(); r != nil {
			he, ok := r.(*HTTPError)
			if !ok {
				panic(r)
			}
			p, err = nil, he
		}
	}()
	v := validator{}
	o, isObj := raw.(map[string]any)
	if !isObj {
		v.fail("", "payload must be an object")
	}
	if n, ok := o["protocol"].(json.Number); !ok || n.String() != "2" {
		v.fail("protocol", "must be 2")
	}
	p = &Payload{PluginVersion: v.optStr(o, "plugin_version", "plugin_version", 32)}

	for _, key := range []string{"classes", "pilots", "heats", "races", "live"} {
		if _, ok := o[key]; snapshot && !ok {
			v.fail(key, "required in a snapshot")
		}
	}
	if x, ok := o["classes"]; ok {
		items := v.list(x, "classes", "")
		p.Classes = make([]Class, len(items))
		for i, it := range items {
			p.Classes[i] = v.class(it, fmt.Sprintf("classes[%d]", i))
		}
		v.unique("classes", len(p.Classes), func(i int) int64 { return p.Classes[i].ID }, "id")
	}
	if x, ok := o["pilots"]; ok {
		items := v.list(x, "pilots", "")
		p.Pilots = make([]Pilot, len(items))
		for i, it := range items {
			p.Pilots[i] = v.pilot(it, fmt.Sprintf("pilots[%d]", i))
		}
		v.unique("pilots", len(p.Pilots), func(i int) int64 { return p.Pilots[i].ID }, "id")
	}
	if x, ok := o["heats"]; ok {
		items := v.list(x, "heats", "")
		p.Heats = make([]Heat, len(items))
		for i, it := range items {
			p.Heats[i] = v.heat(it, fmt.Sprintf("heats[%d]", i))
		}
		v.unique("heats", len(p.Heats), func(i int) int64 { return p.Heats[i].ID }, "id")
	}
	if x, ok := o["races"]; ok {
		items := v.list(x, "races", "")
		p.Races = make([]Race, len(items))
		for i, it := range items {
			p.Races[i] = v.race(it, fmt.Sprintf("races[%d]", i))
		}
		v.unique("races", len(p.Races), func(i int) int64 { return p.Races[i].ID }, "id")
	}
	if x, ok := o["live"]; ok {
		lo := v.obj(x, "live")
		p.Live = &Live{
			CurrentHeatID: v.optInt(lo, "current_heat_id", "live.current_heat_id"),
			State:         v.enum(orDefault(lo, "state", "idle"), "live.state", liveStates),
			UpdatedAt:     v.optInt(lo, "updated_at", "live.updated_at"),
		}
	}
	if x, ok := o["deleted"]; ok {
		if snapshot {
			v.fail("deleted", "not allowed in a snapshot")
		}
		d := v.obj(x, "deleted")
		p.Deleted.Classes = v.ids(d, "classes")
		p.Deleted.Heats = v.ids(d, "heats")
		p.Deleted.Races = v.ids(d, "races")
		p.Deleted.Pilots = v.ids(d, "pilots")
	}
	return p, nil
}

func (v validator) class(x any, p string) Class {
	o := v.obj(x, p)
	c := Class{
		ID:           v.int(o["id"], p+".id"),
		Name:         v.str(o["name"], p+".name", maxStr),
		Kind:         v.enum(o["kind"], p+".kind", kinds),
		Format:       v.optStr(o, "format", p+".format", 32),
		Order:        deref(v.optInt(o, "order", p+".order")),
		RankingLabel: v.optStr(o, "ranking_label", p+".ranking_label", maxStr),
	}
	if r, ok := o["ranking"]; ok && r != nil {
		items := v.list(r, p+".ranking", "ranking")
		c.Ranking = make([]Rank, len(items))
		for i, it := range items {
			rp := fmt.Sprintf("%s.ranking[%d]", p, i)
			ro := v.obj(it, rp)
			c.Ranking[i] = Rank{
				PilotID:  v.int(ro["pilot_id"], rp+".pilot_id"),
				Position: v.int(ro["position"], rp+".position"),
				Metric:   v.optStr(ro, "metric", rp+".metric", maxStr),
			}
		}
		v.unique(p+".ranking", len(c.Ranking), func(i int) int64 { return c.Ranking[i].PilotID }, "pilot_id")
	}
	return c
}

func (v validator) pilot(x any, p string) Pilot {
	o := v.obj(x, p)
	color := v.optStr(o, "color", p+".color", 16)
	if color != nil && !hexColor.MatchString(*color) {
		v.fail(p+".color", "must be a #hex color")
	}
	return Pilot{
		ID:       v.int(o["id"], p+".id"),
		Callsign: v.str(o["callsign"], p+".callsign", maxStr),
		Name:     v.optStr(o, "name", p+".name", maxStr),
		Color:    color,
	}
}

func (v validator) heat(x any, p string) Heat {
	o := v.obj(x, p)
	items := v.list(orDefault(o, "slots", []any{}), p+".slots", "slots")
	slots := make([]Slot, len(items))
	for i, it := range items {
		sp := fmt.Sprintf("%s.slots[%d]", p, i)
		so := v.obj(it, sp)
		s := Slot{Node: v.int(so["node"], sp+".node"), PilotID: v.optInt(so, "pilot_id", sp+".pilot_id")}
		if f := so["freq"]; f != nil {
			fo := v.obj(f, sp+".freq")
			s.Freq = &Freq{Label: v.optStr(fo, "label", sp+".freq.label", 8), MHz: v.optInt(fo, "mhz", sp+".freq.mhz")}
		}
		if sd := so["seed"]; sd != nil {
			do := v.obj(sd, sp+".seed")
			s.Seed = &Seed{
				Type: v.enum(do["type"], sp+".seed.type", seedTypes),
				ID:   v.int(do["id"], sp+".seed.id"),
				Rank: v.int(do["rank"], sp+".seed.rank"),
			}
		}
		slots[i] = s
	}
	v.unique(p+".slots", len(slots), func(i int) int64 { return slots[i].Node }, "node")
	return Heat{
		ID:      v.int(o["id"], p+".id"),
		ClassID: v.optInt(o, "class_id", p+".class_id"),
		Name:    v.str(o["name"], p+".name", maxStr),
		Order:   deref(v.optInt(o, "order", p+".order")),
		Status:  v.enum(orDefault(o, "status", "planned"), p+".status", heatStatuses),
		Slots:   slots,
	}
}

func (v validator) race(x any, p string) Race {
	o := v.obj(x, p)
	items := v.list(orDefault(o, "results", []any{}), p+".results", "results")
	results := make([]Result, len(items))
	for i, it := range items {
		rp := fmt.Sprintf("%s.results[%d]", p, i)
		ro := v.obj(it, rp)
		lapItems := v.list(orDefault(ro, "laps", []any{}), rp+".laps", "laps")
		laps := make([]int64, len(lapItems))
		for j, l := range lapItems {
			laps[j] = v.int(l, fmt.Sprintf("%s.laps[%d]", rp, j))
		}
		results[i] = Result{
			PilotID:   v.int(ro["pilot_id"], rp+".pilot_id"),
			Position:  v.optInt(ro, "position", rp+".position"),
			Laps:      laps,
			TotalMs:   v.optInt(ro, "total_ms", rp+".total_ms"),
			BestLapMs: v.optInt(ro, "best_lap_ms", rp+".best_lap_ms"),
		}
	}
	v.unique(p+".results", len(results), func(i int) int64 { return results[i].PilotID }, "pilot_id")
	return Race{
		ID:        v.int(o["id"], p+".id"),
		HeatID:    v.int(o["heat_id"], p+".heat_id"),
		ClassID:   v.optInt(o, "class_id", p+".class_id"),
		Round:     deref(v.optInt(o, "round", p+".round")),
		StartedAt: v.optInt(o, "started_at", p+".started_at"),
		Results:   results,
	}
}

func (v validator) ids(d map[string]any, key string) []int64 {
	x, ok := d[key]
	if !ok {
		return nil
	}
	p := "deleted." + key
	items := v.list(x, p, "deleted")
	out := make([]int64, len(items))
	for i, it := range items {
		out[i] = v.int(it, fmt.Sprintf("%s[%d]", p, i))
	}
	return out
}

// --- primitives ---------------------------------------------------------

func (v validator) list(x any, p, limitKey string) []any {
	var items []any
	switch t := x.(type) {
	case []any:
		items = t
	case map[string]any:
		if len(t) != 0 {
			v.fail(p, "must be an array")
		}
		items = []any{} // {} is accepted as an empty list
	default:
		v.fail(p, "must be an array")
	}
	if limitKey == "" {
		limitKey = p
	}
	limit, ok := limits[limitKey]
	if !ok {
		limit = 1000
	}
	if len(items) > limit {
		v.fail(p, fmt.Sprintf("too many items (max %d)", limit))
	}
	return items
}

func (v validator) obj(x any, p string) map[string]any {
	switch t := x.(type) {
	case map[string]any:
		return t
	case []any:
		if len(t) == 0 {
			return map[string]any{} // [] is accepted as an empty object
		}
	}
	v.fail(p, "must be an object")
	return nil
}

func (v validator) int(x any, p string) int64 {
	n, ok := x.(json.Number)
	if ok && !strings.ContainsAny(n.String(), ".eE") {
		if i, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return i
		}
	}
	v.fail(p, "must be an integer")
	return 0
}

func (v validator) optInt(o map[string]any, key, p string) *int64 {
	x := o[key]
	if x == nil {
		return nil
	}
	i := v.int(x, p)
	return &i
}

func (v validator) str(x any, p string, max int) string {
	s, ok := x.(string)
	if !ok {
		v.fail(p, "must be a string")
	}
	s = strings.Trim(s, " \t\n\r\x00\x0B")
	if s == "" {
		v.fail(p, "must not be empty")
	}
	if utf8.RuneCountInString(s) > max {
		v.fail(p, fmt.Sprintf("too long (max %d)", max))
	}
	return s
}

func (v validator) optStr(o map[string]any, key, p string, max int) *string {
	x := o[key]
	if x == nil || x == "" {
		return nil
	}
	s := v.str(x, p, max)
	return &s
}

func (v validator) enum(x any, p string, allowed []string) string {
	s, ok := x.(string)
	if !ok || !contains(allowed, s) {
		v.fail(p, "must be one of "+strings.Join(allowed, ", "))
	}
	return s
}

func (v validator) unique(p string, n int, id func(int) int64, key string) {
	seen := make(map[int64]bool, n)
	for i := 0; i < n; i++ {
		k := id(i)
		if seen[k] {
			v.fail(fmt.Sprintf("%s[%d].%s", p, i, key), fmt.Sprintf("duplicate %s %d", key, k))
		}
		seen[k] = true
	}
}

// orDefault: a missing or null value gives the default.
func orDefault(o map[string]any, key string, def any) any {
	if x := o[key]; x != nil {
		return x
	}
	return def
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}
