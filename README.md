# Kakeibo (家計簿)

A self-hosted personal finance tracker: import bank and credit-card
statements and categorise spending automatically. Go back end, PostgreSQL, server-rendered HTML with htmx: no
JavaScript build step, and it works well from a phone browser. Built with
Claude Code.

## What it does

- **Statement import** from CSV, plus PDF credit-card statements from a
  Japanese bank. Column mapping is remembered per account, so next month's
  import is preview → commit.
- **Safe re-imports:** rows already imported are skipped; genuine duplicate
  purchases within one file are kept.
- **Rules-based categorisation:** "merchant contains X → category Y", and
  fixing one transaction can create a rule for the future.
- **Accounts:** one per bank or card, used to keep imports and the account
  filter apart. The app tracks spending only: no balances and no net worth.
- **Dashboard** of spending by category over time.
- First visit creates the admin account; sessions are stored in the database.

**Stack:** Go · PostgreSQL · htmx · HTML templates · systemd · Proxmox LXC ·
GitHub Actions (lint, tests, mutation tests)

```
go run ./cmd/server      # after `docker compose up -d` for Postgres
```

## Targets and decisions

- **Availability:** best effort for one household on the LAN. Being down
  overnight or for a day is fine, and nothing is measured against a percentage.
- **Response time:** pages load in under 1 s on the LAN (an import of one
  statement under 10 s). This is a target only; the app does not measure it yet.
- **Recovery:** RPO 1 day (lose at most the last day of imports), RTO 1 day
  (back within a day from the newest dump with `pg_restore`).
- **Sensitive data:** the database holds real transactions (dates, merchants,
  amounts) and the users' password hashes. It is served over plain HTTP on the
  LAN only, so set `KAKEIBO_DB_PASSWORD` at install (the default is
  `kakeibo`), keep dumps off shared places, and never commit a statement.
  Uploaded statements are temp files that are swept after a while; nothing is
  encrypted at rest.
- **Roles:** there are none, on purpose. Every login is a trusted member of
  the household and sees all accounts and transactions.

## Repository layout

| Folder | What's in it |
|---|---|
| [`cmd/`](cmd/) | The server's entry point |
| [`internal/`](internal/) | Application code: handlers, database, importers, templates |
| [`scripts/`](scripts/) | Create/update the container, install, back up |
| [`deploy/`](deploy/) | systemd service file |
| [`docs/`](docs/) | The full technical write-up |
| `docker-compose.yml` | Local Postgres for development |

Full technical details: [docs/DETAILS.md](docs/DETAILS.md).
