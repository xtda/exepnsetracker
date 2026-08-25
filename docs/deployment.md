# Deployment and recovery runbook

Run exactly one application instance because the database is SQLite. Terminate TLS at Caddy or another trusted reverse proxy, set `COOKIE_SECURE=true`, and mount both the database and backup directories on persistent storage. Workbook files do not need to be deployed; an owner uploads one through the import screen only when performing the initial migration.

## Container deployment

1. Set `APP_DOMAIN` to the HTTPS hostname.
2. Run `docker compose up -d --build`.
3. Confirm `/health/live` and `/health/ready` return `200`.
4. Open `/setup` once and create the owner account.

The Compose definition uses named volumes and declares a single replica. For a systemd installation, copy the binary and admin command to `/opt/dulce-control`, install the units under `deploy/`, and set:

```dotenv
APP_ADDRESS=127.0.0.1:8080
DATABASE_PATH=/var/lib/dulce-control/dulce-control.db
BACKUP_DIR=/var/backups/dulce-control
COOKIE_SECURE=true
```

Enable the app and daily verified backup timer with `systemctl enable --now dulce-control.service dulce-control-backup.timer`.

## Backup policy

`dulce-admin backup --keep 30` uses SQLite `VACUUM INTO`, runs `PRAGMA quick_check`, and retains the newest 30 local backups. Copy at least one backup to encrypted off-host storage. Alert when the timer fails or the newest verified backup is over 26 hours old.

## Restore drill

Stop the app before replacing its database. Never restore over a running SQLite connection.

```sh
dulce-admin verify --source /var/backups/dulce-control/dulce-control-YYYYMMDD-HHMMSS.db
dulce-admin restore --source /var/backups/dulce-control/dulce-control-YYYYMMDD-HHMMSS.db --destination /var/lib/dulce-control/restored.db --verify
DATABASE_PATH=/var/lib/dulce-control/restored.db dulce-control
```

Confirm `/health/ready`, login, dashboard totals, an historical order cost breakdown, and CSV exports. After validation, stop the temporary instance, archive the damaged database, atomically move `restored.db` into the configured database path, and restart the service.

## Recovery checks

- Database `PRAGMA quick_check` is `ok`.
- Schema version is present in `goose_db_version`.
- Historical order item costs match their component snapshots.
- Completed-order totals use the order completion timestamp; no separate payment ledger is entered by users.
- Dashboard cash movement and production margin remain distinct.
