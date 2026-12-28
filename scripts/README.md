# scripts/

| Script | Runs on | Purpose |
|---|---|---|
| `create-lxc.sh` | Proxmox host | Create the container and install the app (plan only until `--yes`; resumes after a failure) |
| `update-lxc.sh` | Proxmox host | Pull, rebuild, restart, check the login page answers |
| `install.sh` | Inside the container | PostgreSQL, `poppler-utils`, Go, build, systemd service |
| `backup.sh` | Inside the container | Dump the database, check the dump, keep the newest 14. Run nightly by `kakeibo-backup.timer` |
| `pull-backup.sh` | Proxmox host | Copy the newest dump out of the container (`--ctid 112`) |
| `restore-test.sh` | Dev machine (Docker) | Restore a dump into the `docker compose` Postgres and count the tables (REL-06) |
