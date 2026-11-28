# GFPV Link protocol v2

This file is the contract between the RotorHazard plugin, the server API and the web app.
When it changes, bump `protocol` in `/api/v2/health` if the change is breaking.

Conventions:

- JSON, UTF-8. Every id (`id`, `class_id`, `pilot_id`, …) is the **RotorHazard database id**, scoped to the event.
- Durations are integer **milliseconds**. Timestamps are integer **Unix milliseconds**.
- Fields marked `?` may be `null` or omitted.

## Endpoints

| Method | Path | Auth | Purpose |
|---|---|---|---|
| GET | `/api/v2/health` | – | `{"protocol": 2, "server": "2.0.0"}` |
| GET | `/api/v2/events` | – | Events that aren't archived, live ones first |
| GET | `/api/v2/events/{slug}` | – | The full public state of one event (see [Public event](#public-event)). Supports `ETag` / `If-None-Match` |
| PUT | `/api/v2/events/{slug}/snapshot` | push token | Replaces the whole event state |
| POST | `/api/v2/events/{slug}/delta` | push token | Applies a partial change |

**Push token:** `Authorization: Bearer <token>`. `X-GFPV-Token: <token>` is accepted for hosts that strip the `Authorization` header.
The token is shown once, when the event is created (in the admin, or `gfpvlink event create`).

**Errors:** `{"error": "<code>", "message": "<human text>"}`.

| HTTP | Code | Meaning |
|---|---|---|
| 400 | `bad_json` | The body isn't valid JSON |
| 401 | `bad_token` | The token is missing or wrong |
| 404 | `not_found` | The event doesn't exist |
| 413 | `too_large` | The body is over 4 MB |
| 422 | `invalid` | The payload doesn't match this document. `message` says where |
| 423 | `locked` | The event is locked or archived and refuses pushes |

A successful push returns `200 {"ok": true, "revision": <int>}`.

## Push payloads

### Snapshot (`PUT …/snapshot`)

A snapshot contains every key below. Anything the server already holds for the event that is missing from the snapshot is deleted.

```jsonc
{
  "protocol": 2,
  "plugin_version": "2.0.0",
  "classes": [Class],
  "pilots":  [Pilot],
  "heats":   [Heat],
  "races":   [Race],
  "live":    Live
}
```

### Delta (`POST …/delta`)

Every key is optional. Listed objects are **upserted**: an object replaces the stored object with the same id, including its child lists. A heat's `slots` replace its stored slots, and a race's `results` replace its stored results.

```jsonc
{
  "protocol": 2,
  "plugin_version": "2.0.0",
  "classes": [Class],          // the class's ranking is replaced only if the "ranking" key is present
  "pilots":  [Pilot],
  "heats":   [Heat],
  "races":   [Race],
  "deleted": { "classes": [id], "heats": [id], "races": [id], "pilots": [id] },
  "live":    Live
}
```

Deleting cascades. Deleting a class removes its ranking, its heats and their races. Deleting a heat removes its slots, races and results. Deleting a race removes its results.

### Objects

```jsonc
Class = {
  "id": 3,
  "name": "Double elim",
  "kind": "qualifier" | "bracket" | "other",
  "format": "fai16de" | "fai32de" | "fai64de" | "fai16se" | "fai32se" | "fai64se" | "multigp16de" | null,
  "order": 2,                                    // display order
  "ranking_label": "Best 3 laps" | null,
  "ranking": [ { "pilot_id": 12, "position": 1, "metric": "0:58.214" } ]   // metric is display text
}

Pilot = { "id": 12, "callsign": "Drift", "name": "Jane Doe" | null, "color": "#ff5500" | null }

Heat = {
  "id": 9,
  "class_id": 3 | null,
  "name": "Race 9",
  "order": 9,                                    // position in RH's heat list
  "status": "planned" | "projected" | "confirmed",
  "slots": [ Slot ]
}

Slot = {
  "node": 0,                                     // node index, 0-based
  "pilot_id": 12 | null,                         // null = not assigned yet
  "freq": { "label": "R1", "mhz": 5658 } | null,
  "seed": { "type": "heat" | "class", "id": 6, "rank": 2 } | null
}
// seed: where this slot's pilot comes from. type "heat" = Nth place of heat `id`
// (RH ProgramMethod.HEAT_RESULT); type "class" = Nth of class `id`'s ranking (CLASS_RESULT).
// The web uses seeds to draw brackets.

Race = {
  "id": 41,
  "heat_id": 9,
  "class_id": 3 | null,
  "round": 1,
  "started_at": 1764252000000 | null,
  "results": [ Result ]
}

Result = {
  "pilot_id": 12,
  "position": 2 | null,                          // null = no finishing position (DNF / not ranked)
  "laps": [19842, 19511, 19703],                 // counted laps, holeshot already removed
  "total_ms": 81004 | null,
  "best_lap_ms": 19511 | null
}

Live = {
  "current_heat_id": 7 | null,
  "state": "idle" | "staging" | "racing" | "done",
  "updated_at": 1764252000000
}
```

Limits: 500 classes, 2000 pilots, 5000 heats, 16 slots per heat, 10000 races, 16 results per race, 500 laps per result. Strings are at most 120 characters.

## Public event

`GET /api/v2/events/{slug}` returns:

```jsonc
{
  "revision": 57,                                // bumps on every accepted push
  "event": { "slug": "gfpv-cup-r3-7k2x", "name": "GFPV Cup R3", "date": "2026-11-27" | null, "status": "live" },
  "live":  Live,
  "classes": [Class], "pilots": [Pilot], "heats": [Heat], "races": [Race]
}
```

The response carries `ETag: W/"<slug>-<revision>"` and `Cache-Control: no-cache`. Clients send `If-None-Match` and get `304` when nothing changed.

`GET /api/v2/events` returns:

```jsonc
{ "events": [ { "slug", "name", "date", "status", "updated_at" } ] }
```

## Event status

| Status | Visible in the list | Accepts pushes |
|---|---|---|
| `live` | yes | yes |
| `locked` | yes | no (423) |
| `archived` | no (still readable by slug) | no (423) |
