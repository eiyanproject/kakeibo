# deploy/

`kakeibo.service`: the systemd unit that runs the server inside the
container. Installed by `scripts/install.sh`.

`kakeibo-backup.service` + `kakeibo-backup.timer`: nightly `pg_dump` at about
02:30 into `/var/backups/kakeibo` (14 kept, mode 700, owned by `kakeibo`).
Also installed by `install.sh`. Check with
`systemctl list-timers kakeibo-backup.timer` and `journalctl -u kakeibo-backup`.
