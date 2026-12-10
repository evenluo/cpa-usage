#!/usr/bin/env bash
# Attach CPA Usage to an already running CPA service.
# Run from a cpa-usage checkout. This script does not start CPA and does not
# change CPA configuration.
set -euo pipefail

usage() {
  cat <<'EOF'
Attach CPA Usage to an existing CPA service.

Usage:
  scripts/install-cpa-usage.sh

Requires curl, python3, openssl, and Docker Compose.

Required:
  CPA_MANAGEMENT_KEY   CPA management key (prompted when stdin is a terminal)

Optional:
  CPA_BASE_URL         Host-reachable CPA URL. Detected from 127.0.0.1:8317 when unset.
  REDIS_QUEUE_ADDR     Usage-queue RESP host:port. Derived from CPA_BASE_URL when unset.
  REDIS_QUEUE_TLS      true when the queue RESP port uses TLS.
  CPA_USAGE_IMAGE      ghcr.io/evenluo/cpa-usage:<immutable-tag>
  CPA_USAGE_INSTALL_DIR  Directory for compose, .env, and data. Default: $HOME/cpa-usage
  CPA_USAGE_HOST_PORT  Host port published for the dashboard. Default: 8080
  CPA_USAGE_LOGIN_PASSWORD
  AUTH_SESSION_SECRET  Generated when unset
  CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP=1
  CPA_USAGE_DRY_RUN=1
  CPA_USAGE_SKIP_START=1
  CPA_USAGE_SKIP_SMOKE=1
  CPA_USAGE_OVERWRITE=1
  TLS_SKIP_VERIFY=true
EOF
}

if [[ "${1:-}" == "-h" || "${1:-}" == "--help" ]]; then
  usage
  exit 0
fi

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/.." && pwd)"
# shellcheck source=lib/compose-cli.sh
source "$script_dir/lib/compose-cli.sh"
sidecar_compose="$repo_root/docker-compose.example.yml"
sidecar_service="$repo_root/deploy/example/cpa-usage.service.yml"
sidecar_env_example="$repo_root/deploy/example/cpa-usage.sidecar.env.example"
release_pins="$repo_root/deploy/example/release-pins.env"
smoke_script="$repo_root/scripts/smoke-cpa-usage.sh"

die() {
  printf 'ERROR: %s\n' "$*" >&2
  exit 1
}

say() {
  printf '%s\n' "$*"
}

require_command() {
  command -v "$1" >/dev/null 2>&1 || die "missing command: $1"
}

has_line_break() {
  case "$1" in
    *$'\n'*|*$'\r'*) return 0 ;;
    *) return 1 ;;
  esac
}

validate_single_line() {
  local label="$1"
  local value="$2"
  [[ -n "$value" ]] || die "$label must not be empty."
  if has_line_break "$value"; then
    die "$label must be a single line."
  fi
}

validate_env_value() {
  local label="$1"
  local value="$2"
  validate_single_line "$label" "$value"
  case "$value" in
    *[[:space:]]*|*[\"\'#\$\`\\]*)
      die "$label contains characters that cannot be written to .env unquoted."
      ;;
  esac
}

management_response_body="$(mktemp)"
trap 'rm -f "$management_response_body"' EXIT

curl_args=(-sS --max-time 8)
if [[ "${TLS_SKIP_VERIFY:-false}" == "true" ]]; then
  curl_args+=(-k)
fi

require_command curl
require_command python3
require_command docker
require_command openssl

[[ -f "$sidecar_compose" ]] || die "sidecar compose template not found: $sidecar_compose. Run this script from a cpa-usage checkout."
[[ -f "$sidecar_service" ]] || die "shared cpa-usage service not found: $sidecar_service. Run this script from a cpa-usage checkout."
[[ -f "$sidecar_env_example" ]] || die "sidecar env example not found: $sidecar_env_example. Run this script from a cpa-usage checkout."
[[ -f "$release_pins" ]] || die "release pins not found: $release_pins. Run this script from a cpa-usage checkout."
[[ -f "$smoke_script" ]] || die "smoke script not found: $smoke_script. Run this script from a cpa-usage checkout."

if ! load_compose_cmd; then
  die "docker compose is required."
fi

install_dir="${CPA_USAGE_INSTALL_DIR:-$HOME/cpa-usage}"
validate_single_line "CPA_USAGE_INSTALL_DIR" "$install_dir"
host_port="${CPA_USAGE_HOST_PORT:-8080}"
case "$host_port" in
  ''|*[!0-9]*) die "CPA_USAGE_HOST_PORT must be an integer port." ;;
esac
if (( host_port < 1 || host_port > 65535 )); then
  die "CPA_USAGE_HOST_PORT must be between 1 and 65535."
fi

prompt_secret() {
  local prompt="$1"
  local value="${2:-}"
  if [[ -n "$value" ]]; then
    printf '%s\n' "$value"
    return
  fi
  if [[ ! -t 0 ]]; then
    die "$prompt is required. Set the environment variable or run from a terminal."
  fi
  printf '%s: ' "$prompt" >&2
  local typed=""
  IFS= read -r -s typed
  printf '\n' >&2
  printf '%s\n' "$typed"
}

confirm_queue_ownership() {
  cat <<'EOF'
This installer starts one CPA Usage collector.
After start, this collector subscribes to the CPA usage channel and drains
LPOP usage as backfill. Every subscriber receives every record, so a second
CPA Usage collector on the same CPA instance ingests every record twice.
A tool that only uses LPOP sees an empty queue while CPA Usage is subscribed.
EOF
  if [[ "${CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP:-}" == "1" ]]; then
    say "Queue ownership accepted via CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP=1."
    return
  fi
  if [[ ! -t 0 ]]; then
    die "Set CPA_USAGE_ACCEPT_QUEUE_OWNERSHIP=1 after confirming this is the only CPA Usage collector."
  fi
  local answer=""
  printf 'This host will be the only CPA Usage collector for this CPA instance. Type yes to continue: ' >&2
  IFS= read -r answer
  [[ "$answer" == "yes" ]] || die "aborted."
}

detect_cpa_base_url() {
  if [[ -n "${CPA_BASE_URL:-}" ]]; then
    printf '%s\n' "${CPA_BASE_URL%/}"
    return
  fi
  if python3 - <<'PY' >/dev/null 2>&1
import socket
sock = socket.socket()
sock.settimeout(1)
try:
    sock.connect(("127.0.0.1", 8317))
except OSError:
    raise SystemExit(1)
finally:
    sock.close()
PY
  then
    printf 'http://127.0.0.1:8317\n'
    return
  fi
  die "CPA was not found at http://127.0.0.1:8317. Set CPA_BASE_URL to a host-reachable CPA URL."
}

container_cpa_base_url() {
  python3 - "$1" <<'PY'
from urllib.parse import urlparse
import sys

parsed = urlparse(sys.argv[1])
host = parsed.hostname or ""
if host not in {"127.0.0.1", "localhost", "::1"}:
    print(sys.argv[1].rstrip("/"))
    raise SystemExit(0)
netloc = "host.docker.internal" if parsed.port is None else f"host.docker.internal:{parsed.port}"
print(f"{parsed.scheme}://{netloc}")
PY
}

usage_queue_addr() {
  python3 - "$1" <<'PY'
from urllib.parse import urlparse
import sys

parsed = urlparse(sys.argv[1])
host = parsed.hostname or ""
if not host:
    raise SystemExit("CPA_BASE_URL host is missing")
print(f"{host}:{parsed.port or 8317}")
PY
}

read_release_pin() {
  local key="$1"
  local line=""
  local value=""
  while IFS= read -r line || [[ -n "$line" ]]; do
    case "$line" in
      "$key="*)
        value="${line#*=}"
        printf '%s\n' "$value"
        return 0
        ;;
    esac
  done < "$release_pins"
  die "missing $key in $release_pins"
}

resolve_image() {
  if [[ -n "${CPA_USAGE_IMAGE:-}" ]]; then
    printf '%s\n' "$CPA_USAGE_IMAGE"
    return
  fi
  local tag=""
  if command -v git >/dev/null 2>&1 && [[ -d "$repo_root/.git" ]]; then
    tag="$(git -C "$repo_root" describe --tags --exact-match HEAD 2>/dev/null || true)"
  fi
  if [[ -n "$tag" ]]; then
    printf 'ghcr.io/evenluo/cpa-usage:%s\n' "$tag"
    return
  fi
  read_release_pin CPA_USAGE_IMAGE
}

validate_image() {
  local image="$1"
  [[ "$image" == ghcr.io/evenluo/cpa-usage:* ]] || die "CPA_USAGE_IMAGE must use ghcr.io/evenluo/cpa-usage:<immutable-tag>."
  local tag="${image##*:}"
  [[ "$tag" =~ ^(v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?|sha-[0-9a-f]{12})$ ]] || die "CPA_USAGE_IMAGE tag must be SemVer or sha-<12 hex>."
}

http_code() {
  local url="$1"
  shift
  curl "${curl_args[@]}" "$@" -o "$management_response_body" -w '%{http_code}' "$url" || true
}

validate_management_key() {
  local base_url="$1"
  local key="$2"
  local code
  code="$(http_code "$base_url/v0/management/config" -H "Authorization: Bearer $key")"
  if [[ "$code" != "200" ]]; then
    die "CPA management key was rejected by $base_url/v0/management/config (HTTP $code). CPA Usage does not change CPA configuration."
  fi
}

validate_usage_statistics_enabled() {
  local base_url="$1"
  local key="$2"
  local code
  code="$(http_code "$base_url/v0/management/usage-statistics-enabled" -H "Authorization: Bearer $key")"
  if [[ "$code" != "200" ]]; then
    die "GET $base_url/v0/management/usage-statistics-enabled returned HTTP $code. Enable usage-statistics-enabled on CPA, then rerun. This installer does not change CPA configuration."
  fi
  python3 - "$management_response_body" <<'PY'
import json, sys
path = sys.argv[1]
with open(path, encoding="utf-8") as handle:
    payload = json.load(handle)
if payload.get("usage-statistics-enabled") is not True:
    raise SystemExit("CPA usage-statistics-enabled is not true. Enable it on CPA, then rerun. This installer does not change CPA configuration.")
PY
}

validate_queue_resp() {
  local addr="$1"
  local key="$2"
  local use_tls="${3:-false}"
  python3 - "$addr" "$key" "$use_tls" <<'PY'
import socket, ssl, sys

addr, key, use_tls = sys.argv[1], sys.argv[2], sys.argv[3] == "true"
if ":" not in addr:
    raise SystemExit(f"REDIS_QUEUE_ADDR must be host:port, got {addr!r}")
host, port_text = addr.rsplit(":", 1)
try:
    port = int(port_text)
except ValueError as exc:
    raise SystemExit(f"REDIS_QUEUE_ADDR port is invalid: {addr}") from exc

def encode(*parts: str) -> bytes:
    out = f"*{len(parts)}\r\n".encode()
    for part in parts:
        payload = part.encode()
        out += f"${len(payload)}\r\n".encode() + payload + b"\r\n"
    return out

def read_line(sock):
    data = b""
    while not data.endswith(b"\r\n"):
        chunk = sock.recv(1)
        if not chunk:
            raise SystemExit("usage queue RESP connection closed")
        data += chunk
    return data[:-2]

def read_value(sock):
    prefix = sock.recv(1)
    if not prefix:
        raise SystemExit("usage queue RESP connection closed")
    if prefix == b"+":
        return read_line(sock)
    if prefix == b"-":
        raise SystemExit(f"usage queue RESP error: {read_line(sock).decode('utf-8', 'replace')}")
    raise SystemExit(f"usage queue AUTH returned an unexpected RESP prefix: {prefix!r}")

raw = socket.create_connection((host, port), 5)
sock = raw
if use_tls:
    sock = ssl.create_default_context().wrap_socket(raw, server_hostname=host)
sock.settimeout(5)
try:
    sock.sendall(encode("AUTH", key))
    read_value(sock)
finally:
    sock.close()
PY
}

write_env_file() {
  local file="$1"
  python3 - "$file" "$release_pins" "$sidecar_env_example" \
    "$image" "$container_base_url" "$management_key" "$container_queue_addr" \
    "$queue_tls" "$host_port" "$login_password" "$session_secret" \
    "${TLS_SKIP_VERIFY:-false}" <<'PY'
from pathlib import Path
import sys

dest, pins_path, example_path = Path(sys.argv[1]), Path(sys.argv[2]), Path(sys.argv[3])
updates = {
    "CPA_USAGE_IMAGE": sys.argv[4],
    "CPA_BASE_URL": sys.argv[5],
    "CPA_MANAGEMENT_KEY": sys.argv[6],
    "REDIS_QUEUE_ADDR": sys.argv[7],
    "REDIS_QUEUE_TLS": sys.argv[8],
    "CPA_USAGE_HOST_PORT": sys.argv[9],
    "CPA_USAGE_LOGIN_PASSWORD": sys.argv[10],
    "AUTH_SESSION_SECRET": sys.argv[11],
    "TLS_SKIP_VERIFY": sys.argv[12],
}

lines = pins_path.read_text(encoding="utf-8").splitlines()
lines.append("")
lines.extend(example_path.read_text(encoding="utf-8").splitlines())
written = []
seen = set()
for line in lines:
    if not line or line.startswith("#") or "=" not in line:
        written.append(line)
        continue
    key, _ = line.split("=", 1)
    if key in updates:
        written.append(f"{key}={updates[key]}")
        seen.add(key)
    else:
        written.append(line)
for key, value in updates.items():
    if key not in seen:
        written.append(f"{key}={value}")
dest.write_text("\n".join(written) + "\n", encoding="utf-8")
PY
  chmod 600 "$file"
}

management_key="$(prompt_secret "CPA_MANAGEMENT_KEY" "${CPA_MANAGEMENT_KEY:-}")"
validate_env_value "CPA_MANAGEMENT_KEY" "$management_key"

host_base_url="$(detect_cpa_base_url)"
validate_single_line "CPA_BASE_URL" "$host_base_url"
case "$host_base_url" in
  http://*|https://*) ;;
  *) die "CPA_BASE_URL must start with http:// or https://." ;;
esac

container_base_url="$(container_cpa_base_url "$host_base_url")"
queue_tls="${REDIS_QUEUE_TLS:-false}"
case "$queue_tls" in
  true|false) ;;
  *) die "REDIS_QUEUE_TLS must be true or false." ;;
esac
if [[ "$host_base_url" == https://* && -z "${REDIS_QUEUE_ADDR:-}" ]]; then
  die "An https CPA_BASE_URL cannot derive REDIS_QUEUE_ADDR. Set REDIS_QUEUE_ADDR to the usage-queue RESP host:port, and set REDIS_QUEUE_TLS=true only when that port uses TLS."
fi

if [[ -n "${REDIS_QUEUE_ADDR:-}" ]]; then
  host_queue_addr="$REDIS_QUEUE_ADDR"
  container_queue_addr="$REDIS_QUEUE_ADDR"
else
  host_queue_addr="$(usage_queue_addr "$host_base_url")"
  container_queue_addr="$(usage_queue_addr "$container_base_url")"
fi

image="$(resolve_image)"
validate_image "$image"

login_password="${CPA_USAGE_LOGIN_PASSWORD:-}"
if [[ -z "$login_password" ]]; then
  login_password="cpa_usage_$(openssl rand -hex 12)"
fi
validate_env_value "CPA_USAGE_LOGIN_PASSWORD" "$login_password"

session_secret="${AUTH_SESSION_SECRET:-}"
if [[ -z "$session_secret" ]]; then
  session_secret="$(openssl rand -base64 48 | tr -d '\n')"
fi
validate_env_value "AUTH_SESSION_SECRET" "$session_secret"
if (( ${#session_secret} < 32 )); then
  die "AUTH_SESSION_SECRET must be at least 32 characters."
fi

say "Validating CPA management API at $host_base_url"
validate_management_key "$host_base_url" "$management_key"
validate_usage_statistics_enabled "$host_base_url" "$management_key"
say "CPA usage-statistics-enabled is true."

say "Validating usage queue RESP at $host_queue_addr with AUTH only"
validate_queue_resp "$host_queue_addr" "$management_key" "$queue_tls"
say "Usage queue AUTH succeeded."

confirm_queue_ownership

compose_file="$install_dir/docker-compose.yml"
env_file="$install_dir/.env"

say ""
say "Install plan"
say "  directory: $install_dir"
say "  image: $image"
say "  host CPA URL: $host_base_url"
say "  container CPA URL: $container_base_url"
say "  host queue: $host_queue_addr"
say "  dashboard: http://127.0.0.1:${host_port}/usage"
say "  compose: $compose_file"

if [[ "${CPA_USAGE_DRY_RUN:-}" == "1" ]]; then
  say "Dry run: no files written and no containers started."
  exit 0
fi

if [[ -e "$compose_file" || -e "$env_file" ]]; then
  [[ "${CPA_USAGE_OVERWRITE:-}" == "1" ]] || die "$install_dir already has compose or .env. Set CPA_USAGE_OVERWRITE=1 to replace them."
fi

mkdir -p "$install_dir/data"
cp "$sidecar_service" "$install_dir/cpa-usage.service.yml"
sed 's|file: deploy/example/cpa-usage.service.yml|file: cpa-usage.service.yml|' \
  "$sidecar_compose" > "$compose_file"
write_env_file "$env_file"
say "Wrote $compose_file"
say "Wrote $env_file"

if [[ "${CPA_USAGE_SKIP_START:-}" == "1" ]]; then
  say "Start skipped. Run: ${compose_cmd[*]} --env-file \"$env_file\" -f \"$compose_file\" up -d"
  exit 0
fi

docker info >/dev/null 2>&1 || die "Docker daemon is not available."
(
  cd "$install_dir"
  "${compose_cmd[@]}" --env-file "$env_file" -f "$compose_file" up -d
)

if [[ "${CPA_USAGE_SKIP_SMOKE:-}" == "1" ]]; then
  say "Smoke skipped. Dashboard: http://127.0.0.1:${host_port}/usage"
  exit 0
fi

say "Waiting for /usage/healthz"
ready="0"
for _ in $(seq 1 30); do
  code="$(curl "${curl_args[@]}" -o /dev/null -w '%{http_code}' "http://127.0.0.1:${host_port}/usage/healthz" || true)"
  if [[ "$code" == "200" ]]; then
    ready="1"
    break
  fi
  sleep 2
done
[[ "$ready" == "1" ]] || die "cpa-usage did not become healthy at http://127.0.0.1:${host_port}/usage/healthz"

REQUIRE_CPA_ROOT=false \
BASE_URL="http://127.0.0.1:${host_port}" \
BASE_PATH="/usage" \
CPA_USAGE_LOGIN_PASSWORD="$login_password" \
"$smoke_script"

say ""
say "CPA Usage is attached to $host_base_url."
say "Open http://127.0.0.1:${host_port}/usage"
say "Login password is stored in $env_file."
say "Same-origin shared login with CPA on another host or port needs a reverse proxy. See docs/deploy/self-hosted-shared-login.md."
