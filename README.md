# go-stash-vr

A standalone Go companion service that exposes a [Stash](https://stashapp.cc/) library to DeoVR and a responsive web browser.

It is a clean rewrite of the older `stash-vr-companion` Python service, focused on:

- the DeoVR metadata endpoints (`/deovr`, `/deovr/<id>`, `/deovr/<id>.json`);
- a dark, responsive web library (`/`, `/filter/<name>`, `/scene/<id>`);
- live filter configuration (`/config`);
- pass-through thumbnails, screenshots, funscripts, and heatmaps (no image cache);
- an in-memory snapshot of Stash queries with live per-request scene detail.

It is **not** a Stash plugin: Stash plugins cannot register custom HTTP routes or host the `/deovr*` endpoints DeoVR needs. See [ADR 0001](docs/adr/0001-standalone-service-not-stash-plugin.md).

## Configuration

Environment variables (a `.env` file in the working directory is loaded automatically; real environment variables win):

| Variable | Default | Purpose |
|---|---|---|
| `API_URL` | `http://localhost:9999/graphql` | Stash GraphQL endpoint |
| `API_KEY` | empty | Stash API key. When empty, authentication is disabled and Stash is assumed unauthenticated |
| `REFRESH_MINUTES` | `5` | How often the in-memory scene snapshot refreshes |
| `DISABLE_CERT_VERIFICATION` | false | Truthy values (`1`, `true`, `yes`, `on`) skip TLS verification for Stash |
| `SESSION_SECRET` | derived from `API_KEY` | Optional signing key for browser/DeoVR session cookies |

Legacy `CACHE_DIR`, `HSP_DIR`, and `FILES_REFACTOR` are accepted and ignored with a startup warning. There is no on-disk image cache, so no persistent volume is required.

## Stash setup

The tag and config conventions are compatible with the old companion:

- Scenes must carry `export_deovr`.
- VR metadata comes from tags such as `DOME`, `SPHERE`, `MKX200`, `MKX220`, `VRCA220`, `RF52`, `FISHEYE`, `MONO`, `FLAT`, `SBS`, `TB`, and from legacy filename markers.
- Pinned studios: put `EXPORT_DEOVR` in the studio description.
- Pinned performers: tag the performer `export_deovr`.
- Pinned tags: make child tags under `export_deovr`.
- Configuration lives in the details JSON of a studio named `vr-companion-config`; the `/config` page reads and writes that same JSON shape (preserving unknown fields and `config_studio`).
- Missing built-in Stash tags are created on refresh, matching the legacy setup.

Built-in filters: Recent, VR, 2D, 5star, Random (max 30 scenes), Interactive, Markers (disabled by default). Disabled filters are hidden from navigation and DeoVR and can be toggled in `/config`.

## Routes

Web:

- `GET /` redirects to the first enabled filter.
- `GET /filter/<name>` renders the scene grid for a filter.
- `GET /scene/<id>` renders a read-only scene detail page; performers, studio, and tags link to Stash's web UI.
- `GET/POST /login`, `GET/POST /logout` — session login against Stash's configured credentials when `API_KEY` is set.
- `GET/POST /config` — toggle filters, reorder them, and set `title_as_filename`; saves immediately to Stash.

DeoVR:

- `GET/POST /deovr` — category list (`authorized` / `scenes` JSON).
- `GET/POST /deovr/<id>` and `GET/POST /deovr/<id>.json` — scene JSON with the `stream` encoding, markers, actors, and interactive funscript metadata.

Proxies:

- `GET /thumb/<id>`, `GET /image/<id>` — no-cache pass-through of Stash screenshots; missing images redirect to a bundled placeholder.
- `GET /script_proxy/<id>`, `GET /heatmap_proxy/<id>` — pass-throughs of funscripts and interactive heatmaps.

Health:

- `GET /healthz` — returns `{"status":"ok"}`.

The old HTTP/HereSphere, GizmoVR, performer page, job page, info, clear-cache, event server, and image cache endpoints are intentionally gone. DeoVR launch buttons are not shown in the web UI.

## Run locally

With Go 1.26+:

```sh
go run .
```

With Docker:

```sh
docker build -t go-stash-vr:dev .
docker run --rm -p 5000:5000 --env-file .env go-stash-vr:dev
```

The server listens on `0.0.0.0:5000`.

## Hosts and deployment

- Production: `https://xvr.xena.toptee.win` — Argo app `go-stash-vr` in namespace `stash` (luna3), image `ghcr.io/reapier/go-stash-vr`.
- Dev/testing: `https://xvr.toptee.win` — routed to the dev1 host port 5000 through `argo-home-lab`'s `externv2/dev1-svr` external service.

The old `stash-vr-companion` deployment and `vr.xena.toptee.win` stay untouched. The old image tags remain available for rollback.

Point a DeoVR browser meta-store URL at:

```text
https://xvr.xena.toptee.win/deovr
```

Use the Stash username and password when prompted. If Stash is not password protected, leave `API_KEY` empty.

## Development

```sh
gofmt -l .
go vet ./...
go test ./...
docker build -t go-stash-vr:dev .
```

GitHub Actions runs the tests on pushes and pull requests, and builds/pushes the multi-arch image (`linux/amd64`, `linux/arm64`, `linux/arm/v7`) for `v*` tags. The image is a static binary in a scratch container running as non-root; it relies on `golang.org/x/crypto/bcrypt` for Stash password hash verification (the only external Go module).

See [GLOSSARY.md](GLOSSARY.md) for vocabulary and [docs/adr/](docs/adr/) for the key decisions:

- [0001 — standalone service instead of a Stash plugin](docs/adr/0001-standalone-service-not-stash-plugin.md)
- [0002 — no image cache; pass-through resource proxies](docs/adr/0002-no-image-cache-pass-through-proxies.md)
- [0003 — in-memory snapshot with live scene detail](docs/adr/0003-in-memory-snapshot-with-live-scene-detail.md)
- [0004 — config in Stash studio JSON, edited live from `/config`](docs/adr/0004-config-in-stash-studio-with-web-config-page.md)
