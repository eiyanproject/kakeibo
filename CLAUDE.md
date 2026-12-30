# Kakeibo - notes for a coding session

**Start from the vault's `Code reference` folder, not from the repo.** It says
what every file and function is for, every route and its guard, the tables, how
to run and test, and the traps. Open only the file you are changing.

Index: `Code reference/Code reference.md` in the kakeibo vault (`AI Things`).
Each note ends in a "Verify this note" block; if one fails, the code wins:
fix the note in the same change.

Short version:

- Go + PostgreSQL + `html/template` + htmx, no JS build. Module `kakeibo`.
- `cmd/server/main.go` wires `internal/{config,db,repo,handlers,importer,auth,web}`. All SQL is in `internal/repo`; routes are all in `internal/handlers/router.go`.
- Money is `amount_minor` (yen x 100); **spend is stored negative**, totals are `SUM(-amount_minor)`.
- Templates and static files are embedded: rebuild after editing them.
- `go test ./...` skips the database tests unless `KAKEIBO_TEST_DATABASE_URL` is set (see `docs/DETAILS.md`).
- Never commit secrets or real statement data.
