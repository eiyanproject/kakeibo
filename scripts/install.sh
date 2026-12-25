#!/usr/bin/env bash
# One-command installer for a Debian/Ubuntu-based host (e.g. a Proxmox LXC).
#
# Usually run for you from the Proxmox host by scripts/create-lxc.sh (first
# install) and scripts/update-lxc.sh (updates). By hand, as root inside the LXC:
#   curl -fsSL https://raw.githubusercontent.com/eiyanproject/kakeibo/master/scripts/install.sh | bash
#
# Re-running this script updates an existing install (git pull, rebuild, restart).
# The DB password is random (written only to .env, mode 600) unless you choose
# one with: KAKEIBO_DB_PASSWORD=... before the command above.
set -euo pipefail

REPO_URL="https://github.com/eiyanproject/kakeibo.git"
INSTALL_DIR="/opt/kakeibo"
SERVICE_USER="kakeibo"
DB_NAME="kakeibo"
DB_USER="kakeibo"
# Random 48-hex-character password when none is given (URL- and SQL-safe).
DB_PASS="${KAKEIBO_DB_PASSWORD:-$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')}"

if [ "$(id -u)" -ne 0 ]; then
  echo "This installer must be run as root (e.g. inside the LXC as root, or with sudo)." >&2
  exit 1
fi
# pct exec starts with an empty environment; Go needs HOME for its caches.
export HOME="${HOME:-/root}"

# Go's build and module caches are the bulk of what fills the container's
# small disk, and the build needs nothing from an earlier one: clear them
# before the Go download and again after the build.
clear_go_caches() {
  if [ -x /usr/local/go/bin/go ]; then
    /usr/local/go/bin/go clean -cache -modcache 2>/dev/null || true
  fi
}
clear_go_caches

echo "==> Installing system dependencies (git, postgresql, poppler-utils)"
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq git curl ca-certificates sudo postgresql poppler-utils >/dev/null

case "$(dpkg --print-architecture)" in
  amd64) GOARCH=amd64 ;;
  arm64) GOARCH=arm64 ;;
  *) echo "Unsupported architecture: $(dpkg --print-architecture)" >&2; exit 1 ;;
esac

# The newest stable Go, checked against the SHA-256 Go publishes for it.
GO_VERSION="$(curl -fsSL 'https://go.dev/VERSION?m=text' | head -n1)"   # e.g. go1.27.5
if ! command -v go >/dev/null 2>&1 || [ "$(go version | awk '{print $3}')" != "${GO_VERSION}" ]; then
  echo "==> Installing ${GO_VERSION}"
  GO_TGZ="${GO_VERSION}.linux-${GOARCH}.tar.gz"
  curl -fsSL "https://dl.google.com/go/${GO_TGZ}" -o /tmp/go.tar.gz
  echo "$(curl -fsSL "https://dl.google.com/go/${GO_TGZ}.sha256")  /tmp/go.tar.gz" | sha256sum -c --quiet -
  rm -rf /usr/local/go
  tar -C /usr/local -xzf /tmp/go.tar.gz
  rm /tmp/go.tar.gz
  ln -sf /usr/local/go/bin/go /usr/local/bin/go
  ln -sf /usr/local/go/bin/gofmt /usr/local/bin/gofmt
fi

echo "==> Fetching kakeibo"
# The install dir ends up owned by $SERVICE_USER after the first run (see chown below),
# so git run as root on a later re-run refuses to touch it without this exception.
git config --global --add safe.directory "$INSTALL_DIR"
if [ -d "$INSTALL_DIR/.git" ]; then
  git -C "$INSTALL_DIR" pull --ff-only
else
  git clone --depth 1 "$REPO_URL" "$INSTALL_DIR"
fi

# An existing .env keeps its password; with no .env the role must get the new one.
if [ -f "$INSTALL_DIR/.env" ]; then SYNC_ROLE_PASSWORD=false; else SYNC_ROLE_PASSWORD=true; fi

echo "==> Setting up PostgreSQL role and database"
sudo -u postgres psql -v ON_ERROR_STOP=1 -q <<SQL
DO \$\$
BEGIN
   IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '${DB_USER}') THEN
      CREATE ROLE ${DB_USER} LOGIN PASSWORD '${DB_PASS}';
   ELSIF ${SYNC_ROLE_PASSWORD} THEN
      -- No .env to read the old password from: make the role match the new one.
      ALTER ROLE ${DB_USER} PASSWORD '${DB_PASS}';
   END IF;
END
\$\$;
SQL
grep -q 1 <<<"$(sudo -u postgres psql -tAc "SELECT 1 FROM pg_database WHERE datname='${DB_NAME}'")" \
  || sudo -u postgres createdb -O "${DB_USER}" "${DB_NAME}"

echo "==> Building kakeibo"
cd "$INSTALL_DIR"
/usr/local/go/bin/go build -o kakeibo ./cmd/server
clear_go_caches

if [ ! -f "$INSTALL_DIR/.env" ]; then
  echo "==> Writing .env"
  umask 077
  cat > "$INSTALL_DIR/.env" <<EOF
DATABASE_URL=postgres://${DB_USER}:${DB_PASS}@localhost:5432/${DB_NAME}?sslmode=disable
ADDR=:8080
SESSION_SECURE=false
EOF
  umask 022
fi

echo "==> Installing systemd service"
id -u "$SERVICE_USER" >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin "$SERVICE_USER"
chown -R "$SERVICE_USER":"$SERVICE_USER" "$INSTALL_DIR"
cp "$INSTALL_DIR/deploy/kakeibo.service" /etc/systemd/system/kakeibo.service
systemctl daemon-reload
systemctl enable --now kakeibo
systemctl restart kakeibo

IP=$(hostname -I | awk '{print $1}')
echo ""
echo "==> Done. Kakeibo is running at http://${IP}:8080"
echo "    First visit will prompt you to create an admin account."
echo "    Put a reverse proxy in front for HTTPS and set SESSION_SECURE=true in ${INSTALL_DIR}/.env if you expose this beyond your LAN."
