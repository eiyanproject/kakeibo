<!-- Full technical write-up. The short overview is the repo's README.md. -->

# Kakeibo (家計簿)

A self-hosted personal finance tracker: import bank CSV/PDF statements and
auto-categorize spending. Go backend, PostgreSQL, server-rendered HTML with htmx —
no JS build step, works fine from a phone browser.

## Local development

1. Start Postgres:
   ```
   docker compose up -d
   ```
2. Copy `.env.example` to `.env` and adjust if needed.
3. Run the server (it applies DB migrations automatically on startup):
   ```
   go run ./cmd/server
   ```
4. Open http://localhost:8080 — first visit prompts you to create an admin account.

## Tests

```
go test ./...
```

Tests that need PostgreSQL are skipped unless `KAKEIBO_TEST_DATABASE_URL` points at
a server they may create and drop databases on (each test gets its own):

```
docker run -d --rm --name kakeibo-test-pg -e POSTGRES_USER=kakeibo -e POSTGRES_PASSWORD=kakeibo -p 127.0.0.1:15432:5432 postgres:16-alpine
KAKEIBO_TEST_DATABASE_URL="postgres://kakeibo:kakeibo@127.0.0.1:15432/kakeibo?sslmode=disable" go test ./...
```

## Importing a statement

Go to **Import**, pick the account, upload a CSV or PDF statement, then map which
columns hold the date / description / amount. The mapping is remembered per account,
so re-importing next month's statement is a one-click "Preview" → "Commit".
Re-uploading the same file is safe — rows already imported (same account, date,
merchant, amount) are skipped. Identical rows within one file (two ¥150 coffees at
the same shop on the same day) are separate purchases and are all kept.

Every amount is sign-flipped on import, since statements show purchases as positive.
A refund or credit (negative in the statement) is stored positive, and spending
totals are net: purchases minus refunds.

A previewed upload that is never committed is deleted after an hour.

PDF import currently targets Yucho Bank ("ゆうちょ銀行") meisai-style credit card
statements (`ご利用明細書`) and requires `pdftotext` (from `poppler-utils`) to be
installed on the host — `pacman -S poppler` / `apt install poppler-utils`. Files are
read strictly by content (a real `%PDF-` header), not by filename.

## Categorization

**Categories** page lets you add categories and "rules": if a transaction's merchant
name contains some text (case-insensitive), it's auto-assigned to that category on
import. You can also fix a category inline from the Transactions page — check
"create rule from this" (via the merchant field) to turn that fix into a future rule.

## Accounts

Each account is `checking`, `credit`, `cash`, `investment`, or `other` (a display
label). Accounts fed by CSV/PDF imports get their balance from opening balance + all
transactions. Accounts without a transaction feed (e.g. investments) can instead get
periodic manual **balance snapshots** from the account detail page.

## Deploying to a Proxmox LXC

From the **Proxmox host**, as root. The scripts live in `/home/scripts/kakeibo`;
without `--yes` they only print a plan, and with `--yes` they first replace
themselves with their newest copy on GitHub.

First install (makes the container, clones this repo into `/opt/kakeibo`, runs
`scripts/install.sh`: PostgreSQL, poppler-utils, the newest Go, build, systemd):

```bash
mkdir -p /home/scripts/kakeibo && cd /home/scripts/kakeibo
curl -fsSLO https://raw.githubusercontent.com/eiyanproject/kakeibo/master/scripts/create-lxc.sh
bash create-lxc.sh --ctid 112 --ip 192.168.0.16/24          # plan only
bash create-lxc.sh --ctid 112 --ip 192.168.0.16/24 --yes    # create
```

Choose the database password with `KAKEIBO_DB_PASSWORD='...' bash create-lxc.sh ...`.
A run that failed part-way carries on when re-run.

Update (pull, rebuild, restart, check that `/login` answers):

```bash
cd /home/scripts/kakeibo
curl -fsSLO https://raw.githubusercontent.com/eiyanproject/kakeibo/master/scripts/update-lxc.sh   # first time only
bash update-lxc.sh                       # plan: versions, new commits, Go, free disk
bash update-lxc.sh --snapshot --yes      # rollback point, then update
```

`--ctid` is optional when one container on the node has `/opt/kakeibo`. The update
stops before changing anything if the container has under 350 MiB to work with
(Go's caches count as free: `install.sh` clears them before and after building).

Inside the container, `bash /opt/kakeibo/scripts/install.sh` still installs or
updates by hand.

To reach it from your phone: either connect via Tailscale/WireGuard to the LXC's LAN,
or put a reverse proxy (Caddy is simplest — automatic HTTPS) in front and set
`SESSION_SECURE=true` in `/opt/kakeibo/.env` so session cookies require HTTPS.

<details>
<summary>Manual install (if you'd rather not pipe a script into bash)</summary>

1. Build a Linux binary (cross-compile from Windows):
   ```
   $env:GOOS="linux"; $env:GOARCH="amd64"; go build -o kakeibo ./cmd/server
   ```
2. Copy `kakeibo` (the binary — templates/static assets are embedded in it) and `.env`
   to `/opt/kakeibo` on the LXC.
3. Run Postgres in the LXC (or a separate LXC/container) — `apt install postgresql`
   or run the same `docker-compose.yml`.
4. Install the systemd unit:
   ```
   sudo cp deploy/kakeibo.service /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now kakeibo
   ```
</details>

## Dependency and OS updates

- **Go modules, the compose Postgres image, GitHub Actions:** Dependabot
  (`.github/dependabot.yml`) opens a weekly PR for each. The compose image is
  pinned to a minor tag (`postgres:16.16-alpine`); Dependabot proposes bumps.
- **Go toolchain:** `go.mod` says `go 1.26.0`; `install.sh` installs the newest
  stable Go on every run, so `update-lxc.sh` is also the Go update.
- **Container OS:** `install.sh` installs `unattended-upgrades` and enables the
  daily Debian security run (`/etc/apt/apt.conf.d/20auto-upgrades`). Existing
  containers get it on their next `update-lxc.sh --yes`. Kernel updates are the
  Proxmox host's business.

## Backup & migration

Postgres's own tools handle this — nothing app-specific needed:

```bash
# Backup
DATABASE_URL=postgres://kakeibo:kakeibo@localhost:5432/kakeibo pg_dump "$DATABASE_URL" -F c -f kakeibo.dump
# or: ./scripts/backup.sh

# Restore (into a fresh empty database)
pg_restore -d "$DATABASE_URL" --clean --if-exists kakeibo.dump
```

To migrate to the homelab: `pg_dump` on the source, copy the `.dump` file over, then
`pg_restore` into the LXC's Postgres. The app's schema migrations run automatically
on next startup if the schema version there is behind.
