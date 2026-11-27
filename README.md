# RotorHazard-GFPV-Link

RotorHazard GFPV Link is made by the GFPV team: [https://www.gfpv.fr](https://www.gfpv.fr)

It publishes a RotorHazard race day live on [https://link.gfpv.fr](https://link.gfpv.fr). Pilots follow the current race, their next heat and frequency, rankings and brackets on their phone.

| Folder | What |
|---|---|
| `plugin/gfpvlink/` | RotorHazard plugin (RH 4.5+) |
| `server/` | PHP 8 + MySQL API (`/api/v2`) |
| `web/` | Pilot web app (Svelte + Vite), built into `server/public/app/` |
| `docs/protocol.md` | The JSON contract between all three |

## Plugin

1. Copy `plugin/gfpvlink/` to `src/server/plugins/gfpvlink/` in your RotorHazard install (or into `<data dir>/plugins/`), then restart RotorHazard.
2. Create the event on the server (see below) to get an **Event ID** and a **push token**.
3. In RotorHazard, open **Settings › GFPV Link**: tick *Enable*, then paste the Event ID and the token.

Every class is published. Its type is detected automatically: a class whose heats are seeded from other heats is a bracket, anything else is a qualifier. To change it, edit the class and set the **GFPV Link** field to Qualifier, Bracket or Hidden. Brackets made with *Regulation bracket* get their format (e.g. `fai16de`) recorded automatically.

Tests: `cd plugin && python3 -m unittest discover -s tests`. To check against a real RotorHazard, see `plugin/dev/README.md`.

## Server

```sh
cd server
cp config.sample.php config.php        # set the DB credentials
php bin/migrate.php                     # create tables
php bin/event.php create "GFPV Cup R3" 2026-11-27   # prints Event ID + push token
```

Point the vhost's DocumentRoot at `server/public` (`.htaccess` routes `/api/*` to PHP).
Other commands: `php bin/event.php list | rotate-token <slug> | status <slug> live|locked|archived`.

Tests (SQLite, no MySQL needed): `php tests/run.php`.

## Web app

Mobile-first pages for pilots: **Live** (now racing, next up, on deck), **Me** (your next heat, frequency, how many heats before you, your results), **Results** (rankings and every race), and per-pilot pages. URLs look like `https://link.gfpv.fr/e/<event-id>`.

```sh
cd web
npm install
npm run dev      # http://localhost:5173, proxies /api to VITE_API_PROXY (default http://127.0.0.1:8098)
npm test         # model tests (bracket inference, running order, seeds)
npm run build    # writes server/public/app/, served by Apache through .htaccess
```
