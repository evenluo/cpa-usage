# Shared Compose CLI detection for install and verify scripts.
# Trigger: Compose v2 is shipped as `docker compose` or standalone `docker-compose`.
# Scope: public install scripts only. Remove the standalone branch when supported
# hosts all have the plugin.

load_compose_cmd() {
  if command -v docker >/dev/null 2>&1 && docker compose version >/dev/null 2>&1; then
    compose_cmd=(docker compose)
    return 0
  fi
  if command -v docker-compose >/dev/null 2>&1 && docker-compose version >/dev/null 2>&1; then
    compose_cmd=(docker-compose)
    return 0
  fi
  return 1
}
