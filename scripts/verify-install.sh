#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=lib/compose-cli.sh
source "$repo_root/scripts/lib/compose-cli.sh"

sidecar_compose="$repo_root/docker-compose.example.yml"
sidecar_service="$repo_root/deploy/example/cpa-usage.service.yml"
stack_compose="$repo_root/deploy/example/cpa-usage.stack.compose.yml"
install_script="$repo_root/scripts/install-cpa-usage.sh"
release_pins="$repo_root/deploy/example/release-pins.env"
sidecar_env_example="$repo_root/deploy/example/cpa-usage.sidecar.env.example"
stack_env_example="$repo_root/deploy/example/cpa-usage.stack.env.example"

die() {
  printf '%s\n' "$*" >&2
  exit 1
}

pin_value() {
  local key="$1"
  local line=""
  while IFS= read -r line || [[ -n "$line" ]]; do
    case "$line" in
      "$key="*)
        printf '%s\n' "${line#*=}"
        return 0
        ;;
    esac
  done < "$release_pins"
  die "missing $key in $release_pins"
}

[[ -f "$sidecar_compose" ]] || die "missing $sidecar_compose"
[[ -f "$sidecar_service" ]] || die "missing $sidecar_service"
[[ -f "$stack_compose" ]] || die "missing $stack_compose"
[[ -f "$install_script" ]] || die "missing $install_script"
[[ -f "$release_pins" ]] || die "missing $release_pins"
[[ -f "$sidecar_env_example" ]] || die "missing sidecar env example"
[[ -f "$stack_env_example" ]] || die "missing stack env example"
[[ -f "$repo_root/deploy/example/cliproxyapi.config.example.yaml" ]] || die "missing stack CPA config example"

bash -n "$install_script"
bash -n "$repo_root/scripts/verify-install.sh"
bash -n "$repo_root/scripts/smoke-cpa-usage.sh"
bash -n "$repo_root/scripts/lib/compose-cli.sh"

cpa_usage_image="$(pin_value CPA_USAGE_IMAGE)"
cliproxyapi_image="$(pin_value CLIPROXYAPI_IMAGE)"
[[ "$cpa_usage_image" == ghcr.io/evenluo/cpa-usage:* ]] || die "CPA_USAGE_IMAGE pin must use ghcr.io/evenluo/cpa-usage:<immutable-tag>"
[[ "$cliproxyapi_image" == eceasy/cli-proxy-api:* ]] || die "CLIPROXYAPI_IMAGE pin must use eceasy/cli-proxy-api:<immutable-tag>"
[[ "$cpa_usage_image" != *:latest && "$cliproxyapi_image" != *:latest ]] || die "release pins must not use latest"

dev_image="$(grep -E '^CPA_USAGE_IMAGE=' "$repo_root/.env.example" | cut -d= -f2-)"
[[ "$dev_image" == "$cpa_usage_image" ]] || die ".env.example CPA_USAGE_IMAGE must match $release_pins"

if grep -E 'CPA_USAGE_IMAGE=|CLIPROXYAPI_IMAGE=' "$sidecar_env_example" "$stack_env_example"; then
  die "sidecar/stack env examples must not pin images; use $release_pins"
fi

if grep -E 'ghcr.io/evenluo/cpa-usage:v[0-9]' "$repo_root/README.md" "$repo_root/docs/deploy/sidecar-install.md"; then
  die "README and sidecar-install.md must source image pins from $release_pins"
fi

for forbidden in "cpa-usage-keeper" "KEEPER_LOGIN_PASSWORD" ":latest"; do
  if grep -q -- "$forbidden" "$sidecar_compose" "$sidecar_service" "$stack_compose" "$install_script" "$release_pins"; then
    die "install files contain forbidden token: $forbidden"
  fi
done

grep -q 'APP_BASE_PATH: \${APP_BASE_PATH:-/usage}' "$sidecar_service" || die "shared cpa-usage service must default APP_BASE_PATH to /usage"
grep -q 'AUTH_ENABLED: \${AUTH_ENABLED:-true}' "$sidecar_service" || die "shared cpa-usage service must default AUTH_ENABLED to true"
grep -q 'file: deploy/example/cpa-usage.service.yml' "$sidecar_compose" || die "sidecar compose must extend deploy/example/cpa-usage.service.yml"
grep -q 'host.docker.internal:host-gateway' "$sidecar_compose" || die "sidecar compose must map host.docker.internal"
if grep -Eq '^  cliproxyapi:$' "$sidecar_compose"; then
  die "sidecar compose must not start CPA"
fi

grep -q 'file: cpa-usage.service.yml' "$stack_compose" || die "stack compose must extend cpa-usage.service.yml"
grep -Eq '^  cliproxyapi:$' "$stack_compose" || die "stack compose must include cliproxyapi"
grep -Eq '^  cpa-usage:$' "$stack_compose" || die "stack compose must include cpa-usage"
grep -q 'usage-statistics-enabled: true' "$repo_root/deploy/example/cliproxyapi.config.example.yaml" || die "stack CPA config example must enable usage-statistics-enabled"

if ! load_compose_cmd; then
  die "docker compose is required for make verify-install"
fi

sidecar_env=(
  "CPA_USAGE_IMAGE=$cpa_usage_image"
  "CPA_BASE_URL=http://host.docker.internal:8317"
  "CPA_MANAGEMENT_KEY=example-management-key"
  "CPA_USAGE_LOGIN_PASSWORD=example-login-password"
  "AUTH_SESSION_SECRET=example-session-secret-at-least-32-chars"
)

env "${sidecar_env[@]}" "${compose_cmd[@]}" -f "$sidecar_compose" config >/dev/null
sidecar_services="$(env "${sidecar_env[@]}" "${compose_cmd[@]}" -f "$sidecar_compose" config --services)"
[[ "$sidecar_services" == "cpa-usage" ]] || die "sidecar compose must contain only cpa-usage; got: $sidecar_services"

stack_env=(
  "CPA_USAGE_IMAGE=$cpa_usage_image"
  "CLIPROXYAPI_IMAGE=$cliproxyapi_image"
  "CPA_MANAGEMENT_KEY=example-management-key"
  "CPA_USAGE_LOGIN_PASSWORD=example-login-password"
  "AUTH_SESSION_SECRET=example-session-secret-at-least-32-chars"
  "CPA_CONFIG_PATH=$repo_root/deploy/example/cliproxyapi.config.example.yaml"
)

env "${stack_env[@]}" "${compose_cmd[@]}" -f "$stack_compose" config >/dev/null
stack_services="$(env "${stack_env[@]}" "${compose_cmd[@]}" -f "$stack_compose" config --services | sort | tr '\n' ' ')"
[[ "$stack_services" == "cliproxyapi cpa-usage " ]] || die "stack compose must contain cliproxyapi and cpa-usage; got: $stack_services"

echo "OK install files"
