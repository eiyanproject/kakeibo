# Kakeibo (家計簿)

A self-hosted personal finance tracker: import bank and credit-card
statements, categorise spending automatically, and track net worth across
accounts. Go back end, PostgreSQL, server-rendered HTML with htmx: no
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
- **Accounts and net worth:** checking, credit, cash and investment accounts;
  balances from transactions or from manual snapshots.
- **Dashboard** of spending by category over time.
- First visit creates the admin account; sessions are stored in the database.

**Stack:** Go · PostgreSQL · htmx · HTML templates · systemd · Proxmox LXC ·
GitHub Actions (lint, tests, mutation tests)

```
go run ./cmd/server      # after `docker compose up -d` for Postgres
```

## Repository layout

| Folder | What's in it |
|---|---|
| [`cmd/`](cmd/) | The server's entry point |
| [`internal/`](internal/) | Application code: handlers, database, importers, templates |
| [`scripts/`](scripts/) | Create/update the container, install, back up |
| [`deploy/`](deploy/) | systemd service file |
| [`docs/`](docs/) | The full technical write-up |
| `docker-compose.yml` | Local Postgres for development |
| `CLAUDE.md` | Tells a coding session to start from the vault's `Code reference` notes |

Full technical details: [docs/DETAILS.md](docs/DETAILS.md).
