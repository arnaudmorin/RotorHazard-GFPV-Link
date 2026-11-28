# RotorHazard-GFPV-Link

RotorHazard GFPV Link is made by the GFPV team: [https://www.gfpv.fr](https://www.gfpv.fr)

It publishes a RotorHazard race day live on [https://link.gfpv.fr](https://link.gfpv.fr). Pilots follow the current race, their next heat and frequency, rankings and brackets on their phone.

| Folder | What |
|---|---|
| `plugin/gfpvlink/` | RotorHazard plugin (RH 4.5+) |
| `server/` | Go server: API (`/api/v2`), SQLite, and the web app embedded in one binary |
| `web/` | Pilot web app (Svelte + Vite), built into the server |
| `docs/protocol.md` | The JSON contract between all three |

## Plugin

1. Copy `plugin/gfpvlink/` to `src/server/plugins/gfpvlink/` in your RotorHazard install (or into `<data dir>/plugins/`), then restart RotorHazard.
2. Create the race day in the admin (`https://link.gfpv.fr/admin`) to get an **Event ID** and a **push token**.
3. In RotorHazard, open **Settings › GFPV Link**: tick *Enable*, then paste the Event ID and the token.

Every class is published. Its type is detected automatically: a class whose heats are seeded from other heats is a bracket, anything else is a qualifier. To change it, edit the class and set the **GFPV Link** field to Qualifier, Bracket or Hidden. Brackets made with *Regulation bracket* get their format (e.g. `fai16de`) recorded automatically.

Tests: `cd plugin && python3 -m unittest discover -s tests`. To check against a real RotorHazard, see `plugin/dev/README.md`.

## Server

Runs with Docker Compose: one container, one static Go binary, the SQLite database in the `gfpvlink-data` volume.

```sh
cp .env.example .env          # set GFPV_ADMIN_PASSWORD (and GFPV_PORT if 8080 is taken)
docker compose up -d --build  # http://<host>:8080
```

Put it behind your HTTPS reverse proxy (Caddy, nginx, Traefik) for `link.gfpv.fr`. The server compresses its answers itself; plain HTTP is fine between the proxy and the container.

**Admin** (`/admin`): create race days and get the Event ID and push token for RotorHazard, rename them, set them live / locked / archived, rotate tokens, and show the pilot link as a QR code. Sign in with `GFPV_ADMIN_PASSWORD`. To keep the clear password out of `.env`, put a bcrypt hash in `GFPV_ADMIN_PASSWORD_HASH` instead (`docker compose run --rm -T gfpvlink admin-password`).

The same actions exist on the command line:

```sh
docker compose exec gfpvlink gfpvlink event create "GFPV Cup R3" 2026-11-27
docker compose exec gfpvlink gfpvlink event list
docker compose exec gfpvlink gfpvlink event rotate-token <slug>
docker compose exec gfpvlink gfpvlink event status <slug> live|locked|archived
```

**Backup:** the whole state is one SQLite file. `docker compose cp gfpvlink:/data/gfpvlink.sqlite backup.sqlite` (stop the container first for a consistent copy, or use `sqlite3 .backup`).

**Upgrading from v1:** nothing is migrated from the v1 MySQL database. The old pages (`view-*.php`, `register/`) are gone; their URLs redirect to the event list and `/admin`.

**Release:** `./scripts/release.sh` runs the tests, builds the image `gfpvlink:<version>` and writes `dist/gfpvlink-plugin-<version>.zip` for RotorHazard.

**Tests:** `docker build --target test .` (Go server and web app). With Go 1.26 installed: `cd server && go test ./...`.

**Without Docker:** build the web app (below), then `cd server && go build && GFPV_ADMIN_PASSWORD=… ./gfpvlink`. Settings: `GFPV_LISTEN` (default `:8080`), `GFPV_DB` (default `gfpvlink.sqlite`). `./gfpvlink help` lists the commands.

## Web app

Mobile-first pages for pilots: **Live** (now racing, next up, on deck), **Me** (your next heat, frequency, how many heats before you, your results), **Results** (rankings and every race), and per-pilot pages. URLs look like `https://link.gfpv.fr/e/<event-id>`.

```sh
cd web
npm install
npm run dev      # http://localhost:5173, proxies /api to VITE_API_PROXY (default http://127.0.0.1:8080)
npm test         # model tests (bracket inference, running order, seeds)
npm run build    # writes server/internal/site/dist/app/, embedded by the next Go build
```

`scripts/demo.py <server> <event-id> <token> [--qualifier] [--fast]` plays a race day against a server, like a timer would.
