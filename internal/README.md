# internal/

| Package | Responsibility |
|---|---|
| `config` | Settings from the environment / `.env` |
| `db` | Database connection and SQL migrations, applied automatically on start-up |
| `repo` | Data access: accounts, transactions, categories, rules, import batches, users, sessions |
| `importer` | Statement parsers: CSV (`csv.go`) and PDF (`pdf.go`, via `pdftotext`) |
| `handlers` | HTTP routes and pages: dashboard, accounts, transactions, categories, import, admin, login |
| `auth` | Password hashing and sessions |
| `web` | HTML templates and static files, embedded into the binary |
| `testdb` | Throwaway Postgres databases for tests |
