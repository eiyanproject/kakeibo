#!/usr/bin/env bash
# Updates the kakeibo LXC from the Proxmox host: optional snapshot, pull the
# repo inside the container, rebuild, restart, check that it answers.
#
# RUN THIS ON THE PROXMOX HOST that hosts the container. Standalone:
#
#   mkdir -p /home/scripts/kakeibo && cd /home/scripts/kakeibo
#   curl -fsSLO https://raw.githubusercontent.com/eiyanproject/kakeibo/master/scripts/update-lxc.sh
#   bash update-lxc.sh                       # plan only
#   bash update-lxc.sh --snapshot --yes      # rollback point, then update
#
# --ctid is optional: without it, the one running container on this node with
# /opt/kakeibo in it is used.
#
# With --yes it first downloads its own newest copy from GitHub and re-runs
# that (--no-self-pull to skip). Nothing is changed until you pass --yes.
set -Eeuo pipefail   # -E: the ERR trap also fires inside functions

SCRIPT_PATH=$(readlink -f "$0" 2>/dev/null || echo "$0")
ORIG_ARGS=("$@")
GH_REPO="eiyanproject/kakeibo"; GH_BRANCH="${KAKEIBO_SCRIPTS_BRANCH:-master}"
DIR="/opt/kakeibo"
CTID=""; SNAPSHOT="no"; CONFIRM="no"; SELF_PULL="yes"

# Free space the update needs in the container's root disk, in MiB: a Go
# download (~80) and a build with empty caches (~250). install.sh clears the
# Go caches before it builds, so their size counts as free.
NEED_MB=350

die() { echo "error: $*" >&2; exit 1; }

while [[ $# -gt 0 ]]; do
  case "$1" in
    --ctid)         CTID="$2"; shift 2 ;;
    --snapshot)     SNAPSHOT="yes"; shift ;;
    --yes)          CONFIRM="yes"; shift ;;
    --no-self-pull) SELF_PULL="no"; shift ;;
    -h|--help)      sed -n '2,17p' "$SCRIPT_PATH"; exit 0 ;;
    *) die "unknown argument: $1" ;;
  esac
done

# Replace this copy with the newest one on GitHub and run that instead, so a
# fix pushed to the script reaches the host without a manual download.
self_pull() {
  [[ "$CONFIRM" == yes && "$SELF_PULL" == yes && -f "$SCRIPT_PATH" ]] || return 0
  local tmp sha ref; tmp=$(mktemp)
  # raw.githubusercontent.com serves a branch's files from a cache for up to
  # ~5 minutes after a push. A file fetched by commit id is never stale, so
  # ask the API for the branch's newest commit first.
  sha=$(curl -fsSL -H 'Accept: application/vnd.github.sha' \
          "https://api.github.com/repos/$GH_REPO/commits/$GH_BRANCH" 2>/dev/null || true)
  [[ "$sha" =~ ^[0-9a-f]{40}$ ]] && ref=$sha || ref=$GH_BRANCH
  if curl -fsSL "https://raw.githubusercontent.com/$GH_REPO/$ref/scripts/update-lxc.sh" -o "$tmp" 2>/dev/null; then
    if ! cmp -s "$tmp" "$SCRIPT_PATH"; then
      echo "==> a newer update-lxc.sh is on GitHub (${ref:0:7}) - replacing this copy and running it"
      cat "$tmp" > "$SCRIPT_PATH"; rm -f "$tmp"
      exec bash "$SCRIPT_PATH" "${ORIG_ARGS[@]}" --no-self-pull
    fi
  else
    echo "warning: could not check GitHub for a newer update-lxc.sh - carrying on with this copy" >&2
  fi
  rm -f "$tmp"
}

command -v pct >/dev/null || die "pct not found - run this on the Proxmox host"
self_pull

# ---- find the container ------------------------------------------------------
if [[ -z "$CTID" ]]; then
  found=()
  while read -r id; do
    # </dev/null: pct exec passes stdin through and would eat the rest of the list.
    pct exec "$id" -- test -d "$DIR" </dev/null 2>/dev/null && found+=("$id")
  done < <(pct list 2>/dev/null | awk 'NR > 1 && $2 == "running" {print $1}')
  [[ ${#found[@]} -eq 1 ]] ||
    die "found ${#found[@]} running containers with $DIR on this node (${found[*]:-none}) - pass --ctid"
  CTID=${found[0]}
fi
pct status "$CTID" &>/dev/null || die "CT $CTID does not exist on this node (run on the node that hosts it)"
[[ "$(pct status "$CTID")" == "status: running" ]] || die "CT $CTID is not running"
pct exec "$CTID" -- test -d "$DIR/.git" ||
  die "CT $CTID has no git checkout at $DIR - install it with create-lxc.sh"

in_ct() { pct exec "$CTID" -- bash -c "$1"; }
GIT="git -c safe.directory=$DIR -C $DIR"

# ---- what would change -------------------------------------------------------
in_ct "$GIT fetch -q origin" 2>/dev/null || die "git fetch failed inside CT $CTID - is its network up?"
CURRENT=$(in_ct "$GIT rev-parse --short HEAD")
LATEST=$(in_ct "$GIT rev-parse --short '@{u}'")
COMMITS=$(in_ct "$GIT log --oneline HEAD..'@{u}'" 2>/dev/null | sed 's/^/                /' || true)
DIRTY=$(in_ct "$GIT status --porcelain --untracked-files=no" 2>/dev/null || true)

GO_HAVE=$(in_ct "/usr/local/go/bin/go version 2>/dev/null | awk '{print \$3}'" || true)
GO_WANT=$(curl -fsSL 'https://go.dev/VERSION?m=text' 2>/dev/null | head -n1 || true)

FREE_MB=$(in_ct "df -Pm / | awk 'NR==2 {print \$4}'")
TOTAL_MB=$(in_ct "df -Pm / | awk 'NR==2 {print \$2}'")
CACHE_MB=$(in_ct "
  [ -x /usr/local/go/bin/go ] || { echo 0; exit; }
  du -smc \$(HOME=/root /usr/local/go/bin/go env GOCACHE GOMODCACHE) 2>/dev/null | awk 'END {print \$1+0}'
" || echo 0)
AVAIL_MB=$(( FREE_MB + CACHE_MB ))

H=$(pct config "$CTID" | awk '/^hostname:/ {print $2}')
IP=$(in_ct "hostname -I" 2>/dev/null | awk '{print $1}')
SNAPNAME="pre_update_$(date +%Y%m%d_%H%M)"

# shellcheck disable=SC2001 # sed indents every line of a multi-line list
cat <<PLAN

  Plan
  ----
  container     $CTID  (${H:-?}, ${IP:-no ip})
  version       $CURRENT -> $LATEST$( [[ "$CURRENT" == "$LATEST" ]] && echo "  (already current: rebuild and restart only)" )
$( [[ -n "$COMMITS" ]] && printf '  new commits\n%s\n' "$COMMITS" )
  go            ${GO_HAVE:-none} -> ${GO_WANT:-? (go.dev did not answer)}
  disk          ${FREE_MB} MiB free of ${TOTAL_MB} MiB, + ${CACHE_MB} MiB of Go caches cleared before the build
                needs ${NEED_MB} MiB: $( (( AVAIL_MB >= NEED_MB )) && echo ok || echo "NOT ENOUGH" )
  snapshot      $( [[ "$SNAPSHOT" == "yes" ]] && echo "$SNAPNAME" || echo "none (pass --snapshot for a rollback point)" )
  steps         git pull, scripts/install.sh (Go if newer, build, restart), wait for /login
$( [[ -n "$DIRTY" ]] && echo "  WARNING       local edits in $DIR - git pull --ff-only stops if they clash:" && sed 's/^/                /' <<<"$DIRTY" )

PLAN

if (( AVAIL_MB < NEED_MB )); then
  echo "  Stopped: CT $CTID has ${AVAIL_MB} MiB to work with and the update needs ${NEED_MB} MiB."
  echo "  Find what is using the disk:  pct exec $CTID -- du -xsh /var/log /var/cache/apt /tmp /root /opt"
  exit 1
fi

if [[ "$CONFIRM" != "yes" ]]; then
  echo "  Dry run. Nothing was changed. Re-run with --yes to apply."
  exit 0
fi

# ---- apply -------------------------------------------------------------------
if [[ "$SNAPSHOT" == "yes" ]]; then
  echo "==> snapshot $SNAPNAME"
  pct snapshot "$CTID" "$SNAPNAME" --description "before kakeibo update ($CURRENT -> $LATEST)"
fi

rollback_hint() {
  if [[ "$SNAPSHOT" == "yes" ]]; then
    echo "  Roll back:  pct rollback $CTID $SNAPNAME && pct start $CTID" >&2
  fi
  echo "  Logs:       pct exec $CTID -- journalctl -u kakeibo -n 50 --no-pager" >&2
}
trap 'echo >&2; echo "  Update failed (see above). Re-running the same command carries on." >&2; rollback_hint' ERR

echo "==> pulling $CURRENT -> $LATEST"
in_ct "$GIT pull -q --ff-only"

# The installer from the commit just pulled, not the copy that was there before.
echo "==> installing"
pct exec "$CTID" -- bash "$DIR/scripts/install.sh"

# The port kakeibo listens on: ADDR in .env, :8080 by default.
PORT=$(in_ct "sed -n 's/^ADDR=.*:\\([0-9]*\\)\$/\\1/p' $DIR/.env" 2>/dev/null | tail -1)
PORT=${PORT:-8080}
echo "==> waiting for kakeibo to answer on :$PORT"
code=""
for _ in $(seq 1 30); do
  code=$(in_ct "curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:$PORT/login" 2>/dev/null || true)
  [[ "$code" =~ ^[23] ]] && break   # 303 to /setup until an admin exists
  sleep 1
done
trap - ERR
if [[ ! "$code" =~ ^[23] ]]; then
  echo >&2
  echo "  kakeibo is not answering on :$PORT/login (last status: ${code:-none})." >&2
  rollback_hint
  exit 1
fi

echo
echo "  Done. kakeibo $LATEST is at http://${IP:-<ct ip>}:$PORT"
if [[ "$SNAPSHOT" == "yes" ]]; then
  cat <<SNAP
  Roll back:         pct rollback $CTID $SNAPNAME && pct start $CTID
  Delete when happy: pct delsnapshot $CTID $SNAPNAME
  (snapshots older than 14 days raise a monitoring alert)
SNAP
fi
