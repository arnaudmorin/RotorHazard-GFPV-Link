package api

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Writing pushes. Every apply runs in one transaction and bumps the event revision.

var eventTables = []string{"rankings", "results", "races", "slots", "heats", "pilots", "classes"}

// ApplySnapshot replaces the whole event state. Returns the new revision.
func (s *Store) ApplySnapshot(eventID int64, p *Payload) (rev int64, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		w := newWriter(tx)
		defer w.close()
		for _, t := range eventTables {
			if err := w.exec("DELETE FROM "+t+" WHERE event_id = ?", eventID); err != nil {
				return err
			}
		}
		if err := w.upsertAll(eventID, p); err != nil {
			return err
		}
		rev, err = w.touch(eventID, p.PluginVersion)
		return err
	})
	return rev, err
}

// ApplyDelta applies deletions, then upserts. Returns the new revision.
func (s *Store) ApplyDelta(eventID int64, p *Payload) (rev int64, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		w := newWriter(tx)
		defer w.close()
		for _, id := range p.Deleted.Classes {
			if err := w.deleteClass(eventID, id); err != nil {
				return err
			}
		}
		for _, id := range p.Deleted.Heats {
			if err := w.deleteHeat(eventID, id); err != nil {
				return err
			}
		}
		for _, id := range p.Deleted.Races {
			if err := w.deleteRace(eventID, id); err != nil {
				return err
			}
		}
		for _, id := range p.Deleted.Pilots {
			if err := w.exec("DELETE FROM pilots WHERE event_id = ? AND rh_id = ?", eventID, id); err != nil {
				return err
			}
		}
		if err := w.upsertAll(eventID, p); err != nil {
			return err
		}
		rev, err = w.touch(eventID, p.PluginVersion)
		return err
	})
	return rev, err
}

// writer caches prepared statements for the duration of one transaction.
type writer struct {
	tx    *sql.Tx
	stmts map[string]*sql.Stmt
}

func newWriter(tx *sql.Tx) *writer { return &writer{tx: tx, stmts: map[string]*sql.Stmt{}} }

func (w *writer) close() {
	for _, st := range w.stmts {
		st.Close()
	}
}

func (w *writer) exec(query string, args ...any) error {
	st, ok := w.stmts[query]
	if !ok {
		var err error
		if st, err = w.tx.Prepare(query); err != nil {
			return err
		}
		w.stmts[query] = st
	}
	_, err := st.Exec(args...)
	return err
}

func (w *writer) upsertAll(eventID int64, p *Payload) error {
	for _, c := range p.Classes {
		if err := w.upsertClass(eventID, c); err != nil {
			return err
		}
	}
	for _, pl := range p.Pilots {
		if err := w.exec("DELETE FROM pilots WHERE event_id = ? AND rh_id = ?", eventID, pl.ID); err != nil {
			return err
		}
		if err := w.exec("INSERT INTO pilots (event_id, rh_id, callsign, name, color) VALUES (?, ?, ?, ?, ?)",
			eventID, pl.ID, pl.Callsign, pl.Name, pl.Color); err != nil {
			return err
		}
	}
	for _, h := range p.Heats {
		if err := w.upsertHeat(eventID, h); err != nil {
			return err
		}
	}
	for _, r := range p.Races {
		if err := w.upsertRace(eventID, r); err != nil {
			return err
		}
	}
	if l := p.Live; l != nil {
		return w.exec("UPDATE events SET current_heat_id = ?, live_state = ?, live_updated_at = ? WHERE id = ?",
			l.CurrentHeatID, l.State, l.UpdatedAt, eventID)
	}
	return nil
}

func (w *writer) upsertClass(eventID int64, c Class) error {
	if err := w.exec("DELETE FROM classes WHERE event_id = ? AND rh_id = ?", eventID, c.ID); err != nil {
		return err
	}
	if err := w.exec("INSERT INTO classes (event_id, rh_id, name, kind, format, sort_order, ranking_label) VALUES (?, ?, ?, ?, ?, ?, ?)",
		eventID, c.ID, c.Name, c.Kind, c.Format, c.Order, c.RankingLabel); err != nil {
		return err
	}
	if c.Ranking == nil {
		return nil // not sent: keep the stored ranking
	}
	if err := w.exec("DELETE FROM rankings WHERE event_id = ? AND class_rh_id = ?", eventID, c.ID); err != nil {
		return err
	}
	for _, r := range c.Ranking {
		if err := w.exec("INSERT INTO rankings (event_id, class_rh_id, pilot_rh_id, position, metric) VALUES (?, ?, ?, ?, ?)",
			eventID, c.ID, r.PilotID, r.Position, r.Metric); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) upsertHeat(eventID int64, h Heat) error {
	if err := w.exec("DELETE FROM heats WHERE event_id = ? AND rh_id = ?", eventID, h.ID); err != nil {
		return err
	}
	if err := w.exec("DELETE FROM slots WHERE event_id = ? AND heat_rh_id = ?", eventID, h.ID); err != nil {
		return err
	}
	if err := w.exec("INSERT INTO heats (event_id, rh_id, class_rh_id, name, sort_order, status) VALUES (?, ?, ?, ?, ?, ?)",
		eventID, h.ID, h.ClassID, h.Name, h.Order, h.Status); err != nil {
		return err
	}
	for _, s := range h.Slots {
		var label *string
		var mhz *int64
		if s.Freq != nil {
			label, mhz = s.Freq.Label, s.Freq.MHz
		}
		var seedType *string
		var seedID, seedRank *int64
		if s.Seed != nil {
			seedType, seedID, seedRank = &s.Seed.Type, &s.Seed.ID, &s.Seed.Rank
		}
		if err := w.exec(`INSERT INTO slots (event_id, heat_rh_id, node_index, pilot_rh_id, freq_label, freq_mhz, seed_type, seed_rh_id, seed_rank)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			eventID, h.ID, s.Node, s.PilotID, label, mhz, seedType, seedID, seedRank); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) upsertRace(eventID int64, r Race) error {
	if err := w.deleteRace(eventID, r.ID); err != nil {
		return err
	}
	if err := w.exec("INSERT INTO races (event_id, rh_id, heat_rh_id, class_rh_id, round_no, started_at) VALUES (?, ?, ?, ?, ?, ?)",
		eventID, r.ID, r.HeatID, r.ClassID, r.Round, r.StartedAt); err != nil {
		return err
	}
	for _, res := range r.Results {
		laps, _ := json.Marshal(res.Laps)
		if err := w.exec("INSERT INTO results (event_id, race_rh_id, pilot_rh_id, position, laps_json, total_ms, best_lap_ms) VALUES (?, ?, ?, ?, ?, ?, ?)",
			eventID, r.ID, res.PilotID, res.Position, string(laps), res.TotalMs, res.BestLapMs); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) deleteClass(eventID, classID int64) error {
	rows, err := w.tx.Query("SELECT rh_id FROM heats WHERE event_id = ? AND class_rh_id = ?", eventID, classID)
	if err != nil {
		return err
	}
	var heats []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		heats = append(heats, id)
	}
	rows.Close()
	for _, id := range heats {
		if err := w.deleteHeat(eventID, id); err != nil {
			return err
		}
	}
	if err := w.exec("DELETE FROM rankings WHERE event_id = ? AND class_rh_id = ?", eventID, classID); err != nil {
		return err
	}
	return w.exec("DELETE FROM classes WHERE event_id = ? AND rh_id = ?", eventID, classID)
}

func (w *writer) deleteHeat(eventID, heatID int64) error {
	if err := w.exec("DELETE FROM results WHERE event_id = ? AND race_rh_id IN (SELECT rh_id FROM races WHERE event_id = ? AND heat_rh_id = ?)",
		eventID, eventID, heatID); err != nil {
		return err
	}
	for _, q := range []string{
		"DELETE FROM races WHERE event_id = ? AND heat_rh_id = ?",
		"DELETE FROM slots WHERE event_id = ? AND heat_rh_id = ?",
		"DELETE FROM heats WHERE event_id = ? AND rh_id = ?",
	} {
		if err := w.exec(q, eventID, heatID); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) deleteRace(eventID, raceID int64) error {
	if err := w.exec("DELETE FROM results WHERE event_id = ? AND race_rh_id = ?", eventID, raceID); err != nil {
		return err
	}
	return w.exec("DELETE FROM races WHERE event_id = ? AND rh_id = ?", eventID, raceID)
}

// touch bumps the revision (the ETag source) and records the plugin version.
func (w *writer) touch(eventID int64, pluginVersion *string) (int64, error) {
	if err := w.exec("UPDATE events SET revision = revision + 1, updated_at = ?, plugin_version = COALESCE(?, plugin_version) WHERE id = ?",
		now(), pluginVersion, eventID); err != nil {
		return 0, err
	}
	var rev int64
	err := w.tx.QueryRow("SELECT revision FROM events WHERE id = ?", eventID).Scan(&rev)
	return rev, err
}

// --- reading -------------------------------------------------------------

// PublicEvent is GET /api/v2/events/{slug} (docs/protocol.md, "Public event").
type PublicEvent struct {
	Revision int64 `json:"revision"`
	Event    struct {
		Slug   string  `json:"slug"`
		Name   string  `json:"name"`
		Date   *string `json:"date"`
		Status string  `json:"status"`
	} `json:"event"`
	Live    Live    `json:"live"`
	Classes []Class `json:"classes"`
	Pilots  []Pilot `json:"pilots"`
	Heats   []Heat  `json:"heats"`
	Races   []Race  `json:"races"`
}

// ReadEvent builds the public event with one query per table, in one read transaction
// so a push landing in the middle can't mix two revisions. The transaction is opened by
// hand: BeginTx would take the write lock (_txlock=immediate) and block other readers.
func (s *Store) ReadEvent(e *Event) (*PublicEvent, error) {
	ctx := context.Background()
	tx, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Close()
	if _, err := tx.ExecContext(ctx, "BEGIN DEFERRED"); err != nil {
		return nil, err
	}
	defer tx.ExecContext(ctx, "ROLLBACK")

	out := &PublicEvent{Classes: []Class{}, Pilots: []Pilot{}, Heats: []Heat{}, Races: []Race{}}
	if err := tx.QueryRowContext(ctx, `SELECT slug, name, event_date, status, revision, current_heat_id, live_state, live_updated_at
		FROM events WHERE id = ?`, e.ID).Scan(&out.Event.Slug, &out.Event.Name, &out.Event.Date, &out.Event.Status,
		&out.Revision, &out.Live.CurrentHeatID, &out.Live.State, &out.Live.UpdatedAt); err != nil {
		return nil, err
	}
	id := e.ID

	rankings := map[int64][]Rank{}
	err = each(tx, `SELECT class_rh_id, pilot_rh_id, position, metric FROM rankings WHERE event_id = ? ORDER BY class_rh_id, position`, id,
		func(sc scanner) error {
			var cid int64
			var r Rank
			if err := sc.Scan(&cid, &r.PilotID, &r.Position, &r.Metric); err != nil {
				return err
			}
			rankings[cid] = append(rankings[cid], r)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = each(tx, `SELECT rh_id, name, kind, format, sort_order, ranking_label FROM classes WHERE event_id = ? ORDER BY sort_order, rh_id`, id,
		func(sc scanner) error {
			var c Class
			if err := sc.Scan(&c.ID, &c.Name, &c.Kind, &c.Format, &c.Order, &c.RankingLabel); err != nil {
				return err
			}
			c.Ranking = rankings[c.ID]
			if c.Ranking == nil {
				c.Ranking = []Rank{}
			}
			out.Classes = append(out.Classes, c)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = each(tx, `SELECT rh_id, callsign, name, color FROM pilots WHERE event_id = ? ORDER BY callsign`, id,
		func(sc scanner) error {
			var p Pilot
			if err := sc.Scan(&p.ID, &p.Callsign, &p.Name, &p.Color); err != nil {
				return err
			}
			out.Pilots = append(out.Pilots, p)
			return nil
		})
	if err != nil {
		return nil, err
	}

	slots := map[int64][]Slot{}
	err = each(tx, `SELECT heat_rh_id, node_index, pilot_rh_id, freq_label, freq_mhz, seed_type, seed_rh_id, seed_rank
		FROM slots WHERE event_id = ? ORDER BY heat_rh_id, node_index`, id,
		func(sc scanner) error {
			var hid int64
			var s Slot
			var label, seedType *string
			var mhz, seedID, seedRank *int64
			if err := sc.Scan(&hid, &s.Node, &s.PilotID, &label, &mhz, &seedType, &seedID, &seedRank); err != nil {
				return err
			}
			if label != nil || mhz != nil {
				s.Freq = &Freq{Label: label, MHz: mhz}
			}
			if seedType != nil {
				s.Seed = &Seed{Type: *seedType, ID: deref(seedID), Rank: deref(seedRank)}
			}
			slots[hid] = append(slots[hid], s)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = each(tx, `SELECT rh_id, class_rh_id, name, sort_order, status FROM heats WHERE event_id = ? ORDER BY sort_order, rh_id`, id,
		func(sc scanner) error {
			var h Heat
			if err := sc.Scan(&h.ID, &h.ClassID, &h.Name, &h.Order, &h.Status); err != nil {
				return err
			}
			h.Slots = slots[h.ID]
			if h.Slots == nil {
				h.Slots = []Slot{}
			}
			out.Heats = append(out.Heats, h)
			return nil
		})
	if err != nil {
		return nil, err
	}

	results := map[int64][]Result{}
	err = each(tx, `SELECT race_rh_id, pilot_rh_id, position, laps_json, total_ms, best_lap_ms FROM results
		WHERE event_id = ? ORDER BY race_rh_id, position IS NULL, position, pilot_rh_id`, id,
		func(sc scanner) error {
			var rid int64
			var r Result
			var laps string
			if err := sc.Scan(&rid, &r.PilotID, &r.Position, &laps, &r.TotalMs, &r.BestLapMs); err != nil {
				return err
			}
			if json.Unmarshal([]byte(laps), &r.Laps) != nil || r.Laps == nil {
				r.Laps = []int64{}
			}
			results[rid] = append(results[rid], r)
			return nil
		})
	if err != nil {
		return nil, err
	}

	err = each(tx, `SELECT rh_id, heat_rh_id, class_rh_id, round_no, started_at FROM races WHERE event_id = ? ORDER BY rh_id`, id,
		func(sc scanner) error {
			var r Race
			if err := sc.Scan(&r.ID, &r.HeatID, &r.ClassID, &r.Round, &r.StartedAt); err != nil {
				return err
			}
			r.Results = results[r.ID]
			if r.Results == nil {
				r.Results = []Result{}
			}
			out.Races = append(out.Races, r)
			return nil
		})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type scanner interface{ Scan(dest ...any) error }

func each(conn *sql.Conn, query string, eventID int64, fn func(scanner) error) error {
	rows, err := conn.QueryContext(context.Background(), query, eventID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
