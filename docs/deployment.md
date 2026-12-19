# Deployment

Owns: production images, migration execution strategy, runtime topology,
environment/secrets policy, health probe mapping.

Open decision: concrete deployment target (managed container platform,
Kubernetes, or VPS). Everything below is platform-agnostic; the reference
topology in [`docker-compose.prod.yml`](../docker-compose.prod.yml) shows how
the pieces fit on any single host.

The repository also includes a homelab-specific Traefik overlay in
[`docker-compose.homelab.yml`](../docker-compose.homelab.yml). It configures
application routing only; it does not provision DNS, Cloudflare Tunnel,
Traefik, the Docker network, or PostgreSQL.

## Images

A `vX.Y.Z` tag push publishes both images to GHCR (see
`.github/workflows/api-release.yml` and `web-release.yml`):

| Image | Base | Contents |
|-------|------|----------|
| `ghcr.io/OWNER/REPO/api` | `gcr.io/distroless/static-debian12:nonroot` | Single static Go binary; serves on 8080 |
| `ghcr.io/OWNER/REPO/web` | `nginxinc/nginx-unprivileged:1.30-alpine` | Static Vite bundle behind nginx; listens on 8080 |

Both run as non-root. Tags: the semver version (`X.Y.Z`) plus `sha-<commit>`
and a moving `latest`. Deploy by version tag — `latest` is for convenience,
not for pinning.

To cut a release, tag a master commit that API CI and Web CI have already
passed and push the tag:

```bash
git tag v1.2.3 && git push origin v1.2.3
```

Each release workflow re-runs its CI lint and test jobs and only builds when
they pass; e2e and swagger drift are not re-run, so still tag only green
master commits. One tag releases both images together. Prerelease tags
(`v1.2.3-rc1`) do not match the trigger filter and never build.

Build the same images locally:

```bash
make build                 # both images: teka-api:local, teka-web:local
make build-image-api       # GIT_SHA is stamped automatically from git
make build-image-web VITE_API_URL=https://api.example.com/api/v1 \
  VITE_PUBLIC_ORIGIN=https://app.example.com
```

### API image specifics

- The OpenAPI spec is regenerated inside the Docker build (`swag init`), so
  the image can never ship a stale spec regardless of what is in git.
- The binary is built with `-ldflags "-X main.version=<git sha>"`; verify what
  is running with `docker run --rm <image> --version`.
- Distroless: no shell, no package manager. Debug with `docker debug` or an
  ephemeral sidecar, not `docker exec sh`.

### Web image specifics

- `VITE_API_URL` is a **build argument**, baked into the bundle. The default
  `/api/v1` assumes same-origin serving (a reverse proxy routing `/api/*` to
  the API and everything else to the web container). For a
  split-origin topology, rebuild with the real API origin and add that web
  origin to the API's `API_CORS_ORIGINS`.
- `VITE_PUBLIC_ORIGIN` is a required **build argument**: the web app's own
  origin (no trailing slash). `index.html` uses it for the absolute `og:image`
  URL that Zalo and Facebook link previews fetch (`/og-image.png`, rendered
  from `public/og-image.svg` by `apps/web/scripts/render-og-image.mjs`). The
  Docker build fails when it is missing, because Vite would otherwise ship the
  `%VITE_PUBLIC_ORIGIN%` placeholder verbatim. CI release builds read the
  repository variable `VITE_PUBLIC_ORIGIN`.
- nginx serves the SPA with history-API fallback (deep links resolve to
  `index.html`), immutable caching for hashed `/assets/*`, `no-cache` for
  `index.html`, and baseline security headers. The header set lives in one
  snippet (`apps/web/nginx-security-headers.conf`, installed to
  `/etc/nginx/snippets/`) that every location includes.
- The app is private and never indexed: every response carries
  `X-Robots-Tag: noindex, nofollow`, `robots.txt` is `text/plain` with
  `Disallow: /`, `index.html` has a `robots` meta, and `/sitemap.xml`,
  `/llms.txt`, `/llms-full.txt` return 404 instead of the SPA shell.

## Migrations

Migrations are embedded in the API binary (`go:embed`) and applied by the same
image that serves traffic, with the command overridden:

```bash
docker run --rm \
  -e API_ENV=production \
  -e API_DATABASE_URL="$API_DATABASE_URL" \
  -e API_JWT_SECRET="$API_JWT_SECRET" \
  -e API_ZALO_CRED_KEY="$API_ZALO_CRED_KEY" \
  ghcr.io/OWNER/REPO/api:X.Y.Z migrate up
```

Run this as a pre-deploy step (compose `migrate` service, Kubernetes Job or
init container, or a release-phase command on a PaaS) **before** the new API
version starts. Migrations are idempotent and forward-only in normal
operation; `migrate down` exists for local development and emergencies.

**Upgrading across a multi-migration release**: check `api migrate status`
before running `migrate up`, and again after, so a partially-applied batch is
never mistaken for a clean one. Back up the production database before
`migrate up` runs — a batch spanning several migrations gives a bad row in any
one of them more surface to fail on than a single-migration release does. Once
a migration has shipped to production and carries real data, roll back with a
new **forward** migration, never `migrate down`: a down migration only stays
a safe rollback path before the schema it touches holds production data (see
[`adding-permissions.md`](./adding-permissions.md#4-choose-the-database-rollout-policy)
for the same rule applied to a permission backfill).

**Statement token invalidation (`000038_invalidate_statement_tokens`)**: the
release that removes the public statement page overwrites every
`statements.token_hash` with a random value.

- Stop the API before this migration runs and start the new image only
  afterwards. An older binary still running after the `UPDATE` would keep
  minting deterministic, guessable tokens for the statements it creates.
- The API no longer reads the statement token key or the shared bank
  variables. Remove those lines from the production env file (the exact names
  are in the 2026-12-02 entry of [`adr.md`](../adr.md)); leaving them in place
  is harmless but misleading.
- Rollback: with the **new** image, run `migrate down 1` first (a no-op that
  only steps the recorded version back to 37, so the old hashes stay
  overwritten), then deploy the old image.

**Public class schedule links (`000049_class_schedule_links`)**: additive, one
new table, no backfill and no ordering constraint between API and migration
beyond the usual migrate-first. The links the API hands out are
`<API_STATEMENTS_PUBLIC_BASE_URL>/lich/<token>`, so that variable must be the
public web origin. The token is part of the web path and therefore appears in
the web server's and the tunnel's access logs. `migrate down` drops the table
and with it every live link.

**Per-period invoice totals (`000039_invoice_total_excludes_opening_balance`)**:
an invoice now carries only its own period's debt
(`total_due = current_charge + adjustment_total`); an earlier period's unpaid
balance stays on that period's invoice instead of being copied into the next
one's `opening_balance`. The migration recomputes `total_due` and `status` for
every invoice whose `opening_balance` is non-zero, brings the status of every
other issued, partially paid or paid invoice in line with the same rule (an
invoice with nothing due is never `paid`), and keeps the column's values, which the payment allocation rebuild shipped in the same release uses
to find affected contacts: those with an issued, partially paid or paid
invoice whose `opening_balance` is non-zero. A balance carried only on a
draft or a void moved no money, so its contact is left alone.

- Stop the API before this migration runs and keep it stopped until the
  allocation rebuild has been applied, so nobody sees an invoice whose
  existing allocations still follow the old totals.
- Back up the database right before `migrate up`.
- Rollback before the rebuild is applied: `migrate down 1`, then deploy the
  old image.
- Rollback after the rebuild is applied: restore that backup (see
  [Restore the pre-migration backup](#restore-the-pre-migration-backup)).
  Never run `migrate down` at this point — the down migration adds
  `opening_balance` back into `total_due` while the allocations already
  follow the new model, so every affected total would be wrong.

The release runs in this order. Leave `API_IMAGE` on the **previous** image
until step 3 switches it: the `api` service waits for the `migrate` service,
which runs `migrate up` from `API_IMAGE`, so any `$COMPOSE up` while the new
image is set applies 000039. Before step 3 that would migrate without a
confirmed backup; after a rollback it would migrate again. `$COMPOSE` stands
for the full
`docker compose --env-file .env.production -f docker-compose.prod.yml -f docker-compose.homelab.yml`
prefix from [Validate and start](#validate-and-start). `teka-db` publishes no
host port (see [Operator-run PostgreSQL](#operator-run-postgresql)), so every
database command below runs inside that container with `docker exec`; the
connection string in `.env.production` is not used on the host.

1. Stop the API: `$COMPOSE stop api`.
2. Back up the database into a private directory outside any git checkout.
   The dump holds every family's names, phone numbers and payments, so it
   must never land in the repository: `*.dump` is git-ignored as a last
   guard, but the path below is what keeps it out. Set `BACKUP` once and
   reuse it in this shell, including for a restore:

   ```bash
   set -o pipefail
   install -d -m 0700 "$HOME/teka-backups"
   BACKUP="$HOME/teka-backups/teka-pre-000039-$(date +%y%m%d-%H%M).dump"
   # No -t: a TTY would corrupt the binary dump. umask 077 makes the file 0600.
   (umask 077 && docker exec teka-db pg_dump -U teka -Fc -d teka > "$BACKUP")
   chmod 600 "$BACKUP"
   ls -l "$BACKUP"   # owner-only (-rw-------), size above zero
   # The archive must read back and list the tables' data.
   docker exec -i teka-db pg_restore --list < "$BACKUP" | grep -c 'TABLE DATA public'
   ```

   Go on only if `pg_dump` exited 0, the file is non-empty and 0600, and the
   last command prints a count above zero. Otherwise start the API again
   with `$COMPOSE up -d api` and investigate: `API_IMAGE` is still the
   previous image, so its `migrate` step has nothing to apply and nothing has
   changed.
3. Note the current version with
   `$COMPOSE run --rm --no-deps migrate migrate status` (a restore brings it
   back). Only now set `API_IMAGE` in `.env.production` to the new image,
   then migrate: `$COMPOSE run --rm --no-deps migrate`, after which
   `migrate status` must report version 39. From here on, every rollback
   branch below sets `API_IMAGE` back to the previous image before any
   `$COMPOSE up`.
4. Rebuild the payment allocations of every live center. List the centers
   with
   `docker exec teka-db psql -U teka -d teka -Atc "SELECT id FROM centers WHERE deleted_at IS NULL ORDER BY id"`
   and pass each as `--center`. Each run's log must be a new file under
   `/srv/teka-ops` on the host, mounted into the container as `/ops` and
   writable by the image's non-root user (uid 65532). Never point `--log`
   anywhere else: the command refuses a log path inside a git checkout only
   when it can see the checkout's `.git`, which it cannot from inside the
   container, so there the mount is the only thing keeping the per-contact
   ids out of the public repository. The log files are 0600 and owned by
   uid 65532, so read them on the host with `sudo`.

   ```bash
   sudo install -d -m 0700 -o 65532 /srv/teka-ops
   # Dry run first: prints counts only and writes nothing.
   $COMPOSE run --rm --no-deps -v /srv/teka-ops:/ops migrate \
     rebuild-allocations --center <id> [--center <id> ...] --log /ops/rebuild-dry-run.log
   ```

   Check that the printed target database is the production one. Stdout
   carries counts only; the log holds the per-contact detail (contact,
   payment and invoice ids), so it stays in `/srv/teka-ops` and is never
   copied into the repository. Then decide before applying:

   - **Mismatch: stop.** If the dry run reports `mismatched` above 0 (it also
     exits non-zero), do **not** run `--apply`. A mismatch means a contact's
     rebuilt ledger would not come out right: its outstanding, summed without
     a floor, differs from its true debt plus the credit no invoice has room
     for, or an invoice would hold more than its total. Nothing has been
     written yet, so roll back: with the new image still set, run
     `$COMPOSE run --rm --no-deps migrate migrate down` (one step), then set
     `API_IMAGE` back to the previous image, and only then start the API with
     `$COMPOSE up -d api`. Investigate the `mismatch` contacts in the log
     (`contact` lines, with outstanding, true debt and credit) before trying
     the release again.
   - **Counts differ from the rehearsal: stop.** The dry run's `skipped` count
     per reason and the `contacts with an invoice below zero` count should
     match the rehearsal on the restored copy. A clear difference means the
     data is not what was rehearsed; stop and roll back the same way.
   - **Skips are not a blocker.** A skipped contact is left exactly as it was,
     because a person may have set its splits on purpose. The log lists each
     one on a `skip` line with its reasons: `manual_allocation` (a hand-picked
     split), `contact_changed` (a student who changed contact),
     `hand_fixed` (a double count already fixed by hand) or
     `reversal_mismatch` (a reversal that does not cancel its payment invoice
     by invoice). Count them with
     `sudo awk -F'\t' '$2 == "skip" {print $5}' /srv/teka-ops/rebuild-apply.log | sort | uniq -c`
     after the apply run, and settle each one by hand once the API is back
     up. `review` lines name carried-only invoices kept because they still
     hold money; settle those by hand too.
   - **An invoice below zero is not a blocker.** Its contact's other periods
     net against it, so the count is for comparison with the rehearsal only.

   Apply only when the dry run is clean, then run once more to confirm:

   ```bash
   # Apply. --force is required against production.
   $COMPOSE run --rm --no-deps -v /srv/teka-ops:/ops migrate \
     rebuild-allocations --center <id> [--center <id> ...] --apply --force --log /ops/rebuild-apply.log
   # Second run: must report "changed 0" and "mismatched 0".
   $COMPOSE run --rm --no-deps -v /srv/teka-ops:/ops migrate \
     rebuild-allocations --center <id> [--center <id> ...] --log /ops/rebuild-recheck.log
   ```

   If the apply run itself reports a mismatch, the contacts in question were
   rolled back and every other contact was committed. Do not run
   `migrate down` now; either settle those contacts by hand before starting
   the API, or roll the whole release back with
   [Restore the pre-migration backup](#restore-the-pre-migration-backup).
5. Start the API: `$COMPOSE up -d api`.

#### Restore the pre-migration backup

Use this only to roll back after `rebuild-allocations --apply` has run (before
it, the `migrate down` rollback in step 4 is enough). It replaces the whole database with the dump
from step 2, so anything written since — there should be nothing, the API
being stopped — is lost.

```bash
$COMPOSE stop api
# BACKUP is the absolute path set in step 2, e.g.
# BACKUP="$HOME/teka-backups/teka-pre-000039-<yymmdd-hhmm>.dump"
docker exec -i teka-db pg_restore -U teka -d teka \
  --clean --if-exists --single-transaction --exit-on-error < "$BACKUP"
```

`--single-transaction` makes the restore all or nothing: on any error the
database stays as it was. Then set `API_IMAGE` back to the previous image
before any `$COMPOSE up` (the new image would migrate the restored database
again), check that `$COMPOSE run --rm --no-deps migrate migrate status` reports the
version noted in step 3, and start the API with `$COMPOSE up -d api`.

## Topology

```
                        ┌──────────────┐
   client ── https ───► │ reverse proxy│
                        │  / TLS edge  │
                        └──────┬───────┘
         /api/*  ──────────────┤──── everything else
                        ┌──────▼───────┐      ┌──────────────┐
                        │  api :8080   │      │  web :8080   │
                        │ (distroless) │      │   (nginx)    │
                        └──────┬───────┘      └──────────────┘
                        ┌──────▼───────┐
                        │  PostgreSQL  │  managed (RDS/Cloud SQL/Neon)
                        └──────────────┘  or operator-run — not in compose
```

`docker-compose.prod.yml` encodes this shape (minus the proxy and the
database) with a one-shot `migrate` service gating the API start:

```bash
API_IMAGE=ghcr.io/OWNER/REPO/api:X.Y.Z \
WEB_IMAGE=ghcr.io/OWNER/REPO/web:X.Y.Z \
API_DATABASE_URL=postgres://... \
API_JWT_SECRET=... \
docker compose -f docker-compose.prod.yml up -d
```

TLS termination is the proxy's job (Caddy, Traefik, nginx, or the platform's
load balancer); neither image speaks TLS itself.

Run exactly one API instance. Zalo notification runs are held in process
memory (one run per teacher), and each boot marks any run left `running` as
interrupted — so overlapping instances (scale-out, rolling deploys with two
live containers) would flag each other's active runs and invite duplicate
messages on resume. Deploy the API with stop-then-start, not start-then-stop.

Grant the API a stop grace of **at least 30s** (both compose files set
`stop_grace_period: 30s`; replicate that in any external manifest). Worst-case
shutdown takes at least ~20s — HTTP drain, then event-bus drain, then the
final audit batch flush, with other subsystems closing in between — and a
shorter grace kills the process before the last audit rows are written. See
[`docs/event-bus.md`](./event-bus.md).

## Environment and secrets

The API is configured entirely through `API_*` environment variables:

| Variable | Required | Notes |
|----------|----------|-------|
| `API_ENV` | yes | `production` disables dev conveniences |
| `API_DATABASE_URL` | yes | Postgres DSN; use `sslmode=require` against managed Postgres |
| `API_JWT_SECRET` | yes | High-entropy secret; rotating it invalidates all sessions |
| `API_ZALO_CRED_KEY` | yes | Encrypts linked Zalo session credentials; min 32 bytes, hex or base64, generate with `openssl rand -base64 32`. Missing or too short is fatal on startup; rotating or losing it permanently orphans every already-linked account (every teacher must re-scan a QR code) — treat it as permanent, like `API_JWT_SECRET`. See [`.env.production.example`](../.env.production.example) |
| `API_HTTP_PORT` | no | Defaults to 8080 |
| `API_HTTP_MAX_BODY_BYTES` | no | Server-wide request body cap, default 1 MiB; roster import is exempt with its own 2 MiB cap |
| `API_HTTP_TRUSTED_PROXIES` | no | Comma-separated IPs or CIDRs whose `X-Forwarded-For` the API believes; empty (default) trusts none and disables the per-IP login limiter. See "Trusted proxies" below |
| `API_JWT_ACCESS_TTL` / `API_JWT_REFRESH_TTL` | no | Default 15m / 720h |
| `API_JWT_REFRESH_REUSE_GRACE` | no | Default 15s; window in which a rotated-away refresh token still counts as a concurrent tab, `0` for strict revocation |
| `API_LOG_LEVEL` | no | Use `info` in production |
| `API_CORS_ORIGINS` | no | Only for split-origin topologies |
| `API_AUDIT_BUFFER_SIZE` / `API_AUDIT_BATCH_SIZE` / `API_AUDIT_FLUSH_INTERVAL` / `API_AUDIT_DRAIN_TIMEOUT` | no | Audit capture tuning (defaults 1024 / 100 / 1s / 5s); see [`docs/event-bus.md`](./event-bus.md) |

Policy: secrets come from the platform's secret store (or an env file kept out
of git). Nothing under version control contains a production credential; the
only tracked env file is `.env.example` with dev defaults.

The web image takes no runtime configuration — everything is baked at build
time via `VITE_API_URL` and `VITE_PUBLIC_ORIGIN`.

## Homelab deployment with Traefik

This deployment exposes the API at
`https://teka-api.cauchuyenlaptrinh.com` and the web application at
`https://teka-web.cauchuyenlaptrinh.com`. API and web publish no host ports;
Traefik reaches port 8080 on each container through the external `homelab`
Docker network. The API also remains on Compose's private default network so it
can reach the migration job and the PostgreSQL address in its DSN. The
migration job never joins `homelab` and is not exposed through Traefik.

### Prerequisites

Provision these outside this repository before deploying:

- An existing external Docker network named `homelab`, shared with Traefik.
- Traefik's Docker provider configured with `exposedByDefault=false` and
  attached to `homelab`.
- Cloudflare Tunnel routes for both public hostnames, each targeting
  `http://traefik:80`. TLS terminates at Cloudflare; the Traefik routers use
  the internal `web` entrypoint.
- An external PostgreSQL instance reachable from the API host through
  `API_DATABASE_URL` — for this homelab, the operator-run instance described
  in the next section.

### Trusted proxies

By default the API trusts no proxy: the client IP it logs and rate-limits on
is the socket peer, which behind Traefik is Traefik itself. The per-phone
login limiter and the bcrypt gate work regardless, but the per-IP login
limiter (60/min) is only mounted once `API_HTTP_TRUSTED_PROXIES` lists the
addresses allowed to set `X-Forwarded-For`. Traefik's Docker provider
forwards that header by default, so set the variable to the subnet of the
`homelab` network (for example `172.18.0.0/16`, check with
`docker network inspect homelab`). Requests reach Traefik through
cloudflared on the same network, so that subnet already covers both hops; if
cloudflared ever runs on another network, add its subnet too.

Verify after enabling it: send one request from a known address and compare
the `client_ip` field of the request log line against the real client IP. If the
log still shows a Docker address, the list does not cover the hop that
actually connects to the API and the variable must be widened, not the
limiter relaxed. A wrong list is the only way a client can forge its IP for
the limiter, so keep it to the proxy subnets. Rate-limit buckets live in
memory per API replica.

### Operator-run PostgreSQL

The homelab database is provisioned by
[`infrastructure/postgres/docker-compose.yml`](../infrastructure/postgres/docker-compose.yml).
It is deliberately a **separate Compose stack** from `docker-compose.prod.yml`:
production data lives in its own named volume (`teka-pgdata`) with its own
lifecycle, so no `docker compose down -v` on the application stack can ever
touch it.

```bash
cd infrastructure/postgres
echo "POSTGRES_PASSWORD=$(openssl rand -base64 24)" > .env   # untracked
docker compose --env-file .env up -d
```

How the API reaches it:

- The database publishes **no host port**. It joins the application stack's
  default network, declared as the external network `teka_default`, and is
  addressable there by its container name `teka-db`:

  ```text
  API_DATABASE_URL=postgres://teka:<password>@teka-db:5432/teka?sslmode=disable
  ```

- **Network name contract:** `teka_default` is what Compose names the app
  stack's default network when the project name is `teka` (derived from the
  repository directory name). Running the app stack with `-p`, a
  `COMPOSE_PROJECT_NAME` override, or from a differently named clone directory
  changes that name and silently breaks this external reference — keep the
  project name `teka`.
- **First-boot order:** the network is created by the application stack. On a
  fresh host, bring the app stack up once first (the `migrate` job exits
  nonzero while the database is still missing — expected), start the database
  stack, then repeat the app stack's `up -d`.

Operational notes:

- Keep the image major version in sync with the dev stack's `postgres` service
  in the root [`docker-compose.yml`](../docker-compose.yml) (both currently
  `postgres:16-alpine`), so migrations are always exercised against the
  production major before they reach it.
- No initdb scripts are mounted here; migrations create the extensions they
  need (`pgcrypto`) idempotently.
- `POSTGRES_PASSWORD` lives in the untracked `infrastructure/postgres/.env`
  and must match the credential inside `API_DATABASE_URL` in
  `.env.production`.

### Gate on CI first

Production deploys only a commit that CI on master has proven. Run this before
building or pulling any image; a failure means stop:

```bash
git fetch origin
make ci-gate SHA=<commit to deploy>   # SHA defaults to HEAD
```

[`scripts/check-ci-green.sh`](../scripts/check-ci-green.sh) requires the commit
to be on `origin/master`, finds the nearest master run of API CI and Web CI at
or below it, and refuses if that run did not succeed or if a later commit
touches a path the workflow watches (read from its `on.push.paths`). Security
is not path-filtered, so its latest master run must be green; push does not
trigger it, so run it with `workflow_dispatch` after pushing. The script only
reads from GitHub, so a pull-only `gh` login is enough.

### Prepare images and environment

Pin both images to immutable version (`X.Y.Z`) tags. The web API URL is a Vite
build argument, not a runtime setting, so build or publish the web image with
the production API origin:

```bash
make build-image-api
make build-image-web \
  VITE_API_URL=https://teka-api.cauchuyenlaptrinh.com/api/v1 \
  VITE_PUBLIC_ORIGIN=https://teka-web.cauchuyenlaptrinh.com
```

Those commands create local `teka-api:local` and `teka-web:local` images. Tag
and push them to your registry using the release version, then put those
exact references in `.env.production`. If CI publishes the images instead, set
the repository's `VITE_API_URL` variable to the production API URL and
`VITE_PUBLIC_ORIGIN` to the production web origin before the
`vX.Y.Z` release tag is pushed:

```bash
docker tag teka-api:local ghcr.io/OWNER/REPO/api:X.Y.Z
docker tag teka-web:local ghcr.io/OWNER/REPO/web:X.Y.Z
docker push ghcr.io/OWNER/REPO/api:X.Y.Z
docker push ghcr.io/OWNER/REPO/web:X.Y.Z
```

Copy the tracked placeholder template to the ignored production file, then
replace every placeholder with the image references, database DSN, and
generated secrets for this deployment. The deliberately short `REPLACE_ME`
secret values fail API startup validation if they are not replaced:

```bash
cp .env.production.example .env.production
```

### Validate and start

Always pass the base production file first and the homelab overlay second:

```bash
docker compose --env-file .env.production \
  -f docker-compose.prod.yml \
  -f docker-compose.homelab.yml config

docker compose --env-file .env.production \
  -f docker-compose.prod.yml \
  -f docker-compose.homelab.yml up -d
```

Compose runs `migrate` first and starts the API only after migration exits
successfully. Traefik checks API readiness at `/readyz` before routing traffic.

### Verify and operate

Inspect all containers, including the completed migration job. Expect `api`
and `web` to be running, `migrate` to have exited with code 0, and no published
application ports. Compose does not define container healthchecks; the public
requests below verify readiness through the real Traefik and Tunnel path:

```bash
docker compose --env-file .env.production \
  -f docker-compose.prod.yml \
  -f docker-compose.homelab.yml ps --all

curl --fail https://teka-api.cauchuyenlaptrinh.com/readyz
curl --fail https://teka-web.cauchuyenlaptrinh.com/
```

Inspect logs with the same file order:

```bash
docker compose --env-file .env.production \
  -f docker-compose.prod.yml \
  -f docker-compose.homelab.yml logs --tail=200 api web migrate
```

For an update, change `API_IMAGE` and `WEB_IMAGE` in `.env.production` to the
new immutable SHA tags, ensure that the web image was built with the production
`VITE_API_URL` and `VITE_PUBLIC_ORIGIN`, run `config` again, and repeat `up -d`. To roll back, restore
the previous SHA tags and repeat the same validation and startup commands.
Database migrations are normally forward-only, so confirm migration
compatibility before rolling the API image back.

## Health probes

| Container | Probe | Endpoint | Notes |
|-----------|-------|----------|-------|
| api | Liveness | HTTP GET `/healthz` on 8080 | Static OK — process is up; never touches the DB |
| api | Readiness | HTTP GET `/readyz` on 8080 | Pings the database (1s timeout), 503 when unreachable — gate traffic on this one |
| web | Liveness/readiness | HTTP GET `/` on 8080 | Static nginx; any 200 means healthy |

Do not use `/healthz` for readiness: it returns 200 even when the API cannot
reach Postgres, so the orchestrator would route traffic to a replica that
fails every request.

The API image is distroless, so probes must be HTTP probes from the
orchestrator — there is no shell or wget inside the container for a
compose-style CMD healthcheck.

## Reconciling class sessions

`reconcile-sessions` aligns each class's untouched sessions from tomorrow on
with its current timetable, which repairs drift left by timetable edits made
before the API began reconciling them itself. It is a dry run unless `--apply`
is given; `--apply` requires `--log`, and in production it also requires
`--force`. Run `api reconcile-sessions --help` for the full contract,
including the log format and how to undo a change.

The change log is the only record of which sessions were removed or retimed,
so handle `--log` with care:

- Point it at a host directory mounted into the container. A log written to
  the container's own filesystem is lost with the container. The image is
  distroless and runs as `nonroot` (uid 65532), so that uid must be able to
  write to the directory, and the directory must sit outside any git
  checkout. The command resolves symlinks in the directory before checking,
  so a link from outside into a checkout is refused too.
- The file must not exist yet: it is created exclusively and never
  overwritten. A dry run with `--log` and the `--apply` that follows
  therefore need different file names.

```bash
docker run --rm -e ... -v /srv/teka/ops:/ops \
  ghcr.io/OWNER/REPO/api:X.Y.Z reconcile-sessions \
  --center <center-id> --log /ops/reconcile-dry-run.tsv
docker run --rm -e ... -v /srv/teka/ops:/ops \
  ghcr.io/OWNER/REPO/api:X.Y.Z reconcile-sessions \
  --center <center-id> --apply --force --log /ops/reconcile-apply.tsv
```

## Seeding

`seed` creates the development/demo users (idempotent, dev passwords). It is a
local and staging convenience — do not run it against production:

```bash
docker run --rm -e ... ghcr.io/OWNER/REPO/api:X.Y.Z seed
```
