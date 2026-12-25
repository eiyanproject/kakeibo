#!/usr/bin/env bash
# Creates the kakeibo LXC on a Proxmox node, clones this repo into it and runs
# scripts/install.sh (PostgreSQL, Go, build, systemd service).
#
# RUN THIS ON THE PROXMOX HOST (not inside a container). Standalone:
#
#   mkdir -p /home/scripts/kakeibo && cd /home/scripts/kakeibo
#   curl -fsSLO https://raw.githubusercontent.com/eiyanproject/kakeibo/master/scripts/create-lxc.sh
#   bash create-lxc.sh --ctid 112 --ip 192.168.0.16/24          # plan only
#   bash create-lxc.sh --ctid 112 --ip 192.168.0.16/24 --yes    # create
#
# To choose the database password, set it on the bash side:
#   KAKEIBO_DB_PASSWORD='...' bash create-lxc.sh ... --yes
#
# With --yes it first downloads its own newest copy from GitHub and re-runs
# that (--no-self-pull to skip). Nothing is created until you pass --yes.
set -Eeuo pipefail   # -E: the ERR trap also fires inside functions

SCRIPT_PATH=$(readlink -f "$0" 2>/dev/null || echo "$0")
ORIG_ARGS=("$@")
GH_REPO="eiyanproject/kakeibo"; GH_BRANCH="${KAKEIBO_SCRIPTS_BRANCH:-master}"

CTID=""; HOSTNAME_="kakeibo"; IP=""; GW="192.168.0.1"
STORAGE="local-lvm"; DISK="4"; MEMORY="512"; SWAP="512"; CORES="1"; BRIDGE="vmbr0"
REPO="https://github.com/eiyanproject/kakeibo.git"; BRANCH="master"; DIR="/opt/kakeibo"
CONFIRM="no"; SELF_PULL="yes"

die() { echo "error: $*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --ctid)         CTID="$2"; shift 2 ;;
    --hostname)     HOSTNAME_="$2"; shift 2 ;;
    --ip)           IP="$2"; shift 2 ;;
    --gw)           GW="$2"; shift 2 ;;
    --storage)      STORAGE="$2"; shift 2 ;;
    --disk)         DISK="$2"; shift 2 ;;
    --memory)       MEMORY="$2"; shift 2 ;;
    --swap)         SWAP="$2"; shift 2 ;;
    --cores)        CORES="$2"; shift 2 ;;
    --bridge)       BRIDGE="$2"; shift 2 ;;
    --branch)       BRANCH="$2"; shift 2 ;;
    --yes)          CONFIRM="yes"; shift ;;
    --no-self-pull) SELF_PULL="no"; shift ;;
    -h|--help)      sed -n '2,17p' "$SCRIPT_PATH"; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

self_pull() {
  [[ "$CONFIRM" == yes && "$SELF_PULL" == yes && -f "$SCRIPT_PATH" ]] || return 0
  local tmp sha ref; tmp=$(mktemp)
  # raw.githubusercontent.com serves a branch's files from a cache for up to
  # ~5 minutes after a push. A file fetched by commit id is never stale, so
  # ask the API for the branch's newest commit first.
  sha=$(curl -fsSL -H 'Accept: application/vnd.github.sha' \
          "https://api.github.com/repos/$GH_REPO/commits/$GH_BRANCH" 2>/dev/null || true)
  [[ "$sha" =~ ^[0-9a-f]{40}$ ]] && ref=$sha || ref=$GH_BRANCH
  if curl -fsSL "https://raw.githubusercontent.com/$GH_REPO/$ref/scripts/create-lxc.sh" -o "$tmp" 2>/dev/null; then
    if ! cmp -s "$tmp" "$SCRIPT_PATH"; then
      echo "==> a newer create-lxc.sh is on GitHub (${ref:0:7}) - replacing this copy and running it"
      cat "$tmp" > "$SCRIPT_PATH"; rm -f "$tmp"
      exec bash "$SCRIPT_PATH" "${ORIG_ARGS[@]}" --no-self-pull
    fi
  else
    echo "warning: could not check GitHub for a newer create-lxc.sh - carrying on with this copy" >&2
  fi
  rm -f "$tmp"
}

command -v pct >/dev/null || die "pct not found - run this on the Proxmox host"
self_pull
[[ -n "$CTID" ]] || die "--ctid is required (pvesh get /cluster/nextid suggests one)"
[[ -n "$IP"   ]] || die "--ip is required (CIDR, e.g. 192.168.0.16/24)"

# A container this script already created and then failed on (network, apt,
# build): carry on from the clone and install instead of refusing.
RESUME="no"
if pct status "$CTID" &>/dev/null; then
  [[ "$(pct config "$CTID" | awk '/^hostname:/ {print $2}')" == "$HOSTNAME_" ]] ||
    die "CT $CTID already exists on this node and is not '$HOSTNAME_' - pick another id"
  if [[ "$(pct status "$CTID")" == "status: running" ]] && pct exec "$CTID" -- test -f "$DIR/kakeibo" 2>/dev/null &&
     pct exec "$CTID" -- systemctl is-active -q kakeibo 2>/dev/null; then
    die "CT $CTID already runs kakeibo - use update-lxc.sh --ctid $CTID"
  fi
  RESUME="yes"
else
  # VMIDs are unique across the whole cluster; pct status only knows this node.
  if grep -qE "\"vmid\":\s*${CTID}[,}]" <<<"$(pvesh get /cluster/resources --type vm --output-format json 2>/dev/null)"; then
    suggested=$(pvesh get /cluster/nextid 2>/dev/null || true)
    die "CTID $CTID is already in use in this cluster${suggested:+ - next free id is $suggested}"
  fi
fi

TEMPLATE=""
if [[ "$RESUME" == "no" ]]; then
  # A Debian 13 template that is already downloaded, newest first.
  TEMPLATE=$(pveam list local 2>/dev/null | awk '/debian-13-standard/ {print $1}' | sort -V | tail -1 || true)
  [[ -n "$TEMPLATE" ]] ||
    die "no debian-13-standard template in 'local' - pveam update && pveam available | grep debian-13, then pveam download local <name>"
fi

cat <<PLAN

  Plan
  ----
  node          $(hostname)
  container     $CTID  ($HOSTNAME_)$( [[ "$RESUME" == yes ]] && echo "  - exists, carrying on with clone and install" )
  resources     ${CORES} core(s), ${MEMORY} MB RAM + ${SWAP} MB swap, ${DISK} GB on ${STORAGE}
  network       ${IP} via ${GW} on ${BRIDGE}
  features      unprivileged, nesting=1 (systemd in Debian 13), start on boot
  template      ${TEMPLATE:-(already created)}
  repo          ${REPO} (${BRANCH}) -> ${DIR}
  install       scripts/install.sh: PostgreSQL, poppler-utils, newest Go, build, systemd unit
  db password   $( [[ -n "${KAKEIBO_DB_PASSWORD:-}" ]] && echo "from KAKEIBO_DB_PASSWORD" || echo "random, generated by install.sh (set KAKEIBO_DB_PASSWORD to choose one)" )

PLAN

if [[ "$CONFIRM" != "yes" ]]; then
  echo "  Dry run. Nothing was created. Re-run with --yes to apply."
  exit 0
fi

trap 'echo >&2; echo "  Failed (see above). Re-running the same command carries on from here." >&2' ERR

if [[ "$RESUME" == "no" ]]; then
  echo "==> creating container $CTID"
  pct create "$CTID" "$TEMPLATE" \
    --hostname "$HOSTNAME_" --ostype debian \
    --cores "$CORES" --memory "$MEMORY" --swap "$SWAP" \
    --rootfs "${STORAGE}:${DISK}" \
    --net0 "name=eth0,bridge=${BRIDGE},ip=${IP},gw=${GW}" \
    --features nesting=1 \
    --unprivileged 1 --onboot 1
fi

if [[ "$(pct status "$CTID")" != "status: running" ]]; then
  echo "==> starting"
  pct start "$CTID"
fi

echo "==> waiting for network"
for _ in $(seq 1 30); do
  pct exec "$CTID" -- getent hosts github.com &>/dev/null && break
  sleep 2
done
pct exec "$CTID" -- getent hosts github.com &>/dev/null || die "CT $CTID cannot resolve github.com - check ${IP} / ${GW}"

echo "==> cloning repo"
pct exec "$CTID" -- bash -c "
  set -e
  export DEBIAN_FRONTEND=noninteractive
  command -v git >/dev/null || { apt-get update -qq && apt-get install -y -qq ca-certificates curl git >/dev/null; }
  if [ -d '${DIR}/.git' ]; then
    git -c safe.directory='${DIR}' -C '${DIR}' pull -q --ff-only
  else
    rm -rf '${DIR}'
    git clone -q --branch '${BRANCH}' '${REPO}' '${DIR}'
  fi
"

echo "==> installing (a few minutes: Go download and build)"
if [[ -n "${KAKEIBO_DB_PASSWORD:-}" ]]; then
  pct exec "$CTID" -- env KAKEIBO_DB_PASSWORD="$KAKEIBO_DB_PASSWORD" bash "${DIR}/scripts/install.sh"
else
  pct exec "$CTID" -- bash "${DIR}/scripts/install.sh"
fi
trap - ERR

cat <<DONE

  Done. kakeibo is at http://${IP%%/*}:8080 - the first visit asks for an admin account.

  Update later, from this host:
    bash /home/scripts/kakeibo/update-lxc.sh --ctid ${CTID} --snapshot --yes

DONE
