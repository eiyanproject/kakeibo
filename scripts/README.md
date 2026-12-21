# scripts/

| Script | Runs on | Purpose |
|---|---|---|
| `create-lxc.sh` | Proxmox host | Create the container and install the app (plan only until `--yes`; resumes after a failure) |
| `update-lxc.sh` | Proxmox host | Pull, rebuild, restart, check the login page answers |
| `install.sh` | Inside the container | PostgreSQL, `poppler-utils`, Go, build, systemd service |
| `backup.sh` | Inside the container | Dump the database |
