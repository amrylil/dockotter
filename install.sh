#!/usr/bin/env bash
# Installs the Dockotter panel from Docker Hub.
#   curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh | bash
#
# Optional environment variables:
#   DOCKOTTER_DIR   install directory (default: $HOME/dockotter)
#   PANEL_VERSION   image tag to pin, e.g. v2.3.0 (default: the tag in docker-compose.yml)
set -euo pipefail

COMPOSE_URL="${DOCKOTTER_COMPOSE_URL:-https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml}"
HEALTH_URL="http://127.0.0.1:8080/api/health"

die() {
  echo "Error: $*" >&2
  exit 1
}

random_hex() {
  od -An -v -tx1 -N"$1" /dev/urandom | tr -d ' \n'
}

# Wrapped in a function so a partially downloaded script never runs.
main() {
  local dir="${DOCKOTTER_DIR:-$HOME/dockotter}"

  command -v curl >/dev/null || die "curl is required."
  command -v docker >/dev/null || die "Docker is required: https://docs.docker.com/engine/install/"
  docker compose version >/dev/null 2>&1 || die "the Docker Compose plugin is required: https://docs.docker.com/compose/install/"
  docker info >/dev/null 2>&1 || die "cannot reach the Docker daemon. Start it, or run this script as a user allowed to use Docker."

  if [ ! -e "$dir/docker-compose.yml" ] && docker container inspect dockpilot-panel >/dev/null 2>&1; then
    die "a dockpilot-panel container already exists but $dir has no installation. Set DOCKOTTER_DIR to its existing directory."
  fi

  mkdir -p "$dir"
  cd "$dir"

  # A new master key could not decrypt secrets stored in an existing database.
  if [ ! -e .env ] && [ -e data ]; then
    die "$dir/data exists but $dir/.env does not. Restore .env with the original PANEL_MASTER_KEY first."
  fi

  if [ -e docker-compose.yml ]; then
    echo "Keeping existing $dir/docker-compose.yml"
  else
    curl -fsSL "$COMPOSE_URL" -o docker-compose.yml.tmp
    mv docker-compose.yml.tmp docker-compose.yml
  fi

  local password=""
  if [ -e .env ]; then
    echo "Keeping existing $dir/.env"
  else
    password="$(random_hex 12)"
    (
      umask 077
      {
        echo "# Back up PANEL_MASTER_KEY: stored secrets cannot be decrypted without it."
        echo "PANEL_MASTER_KEY=$(random_hex 32)"
        echo "PANEL_ADMIN_USER=admin"
        echo "PANEL_ADMIN_PASS=$password"
        echo "# Set to true when the panel is served over HTTPS."
        echo "PANEL_COOKIE_SECURE=false"
        if [ -n "${PANEL_VERSION:-}" ]; then
          echo "PANEL_VERSION=$PANEL_VERSION"
        fi
      } >.env.tmp
      mv .env.tmp .env
    )
  fi

  docker compose pull </dev/null
  docker compose up -d </dev/null

  local healthy=""
  for _ in $(seq 1 30); do
    if curl -fsS "$HEALTH_URL" >/dev/null 2>&1; then
      healthy=1
      break
    fi
    sleep 1
  done

  echo
  if [ -n "$password" ]; then
    echo "Admin login: admin / $password"
    echo "Secrets are stored in $dir/.env. Back up that file."
  fi
  [ -n "$healthy" ] || die "the panel did not become healthy. Check: cd $dir && docker compose logs panel"

  echo "Dockotter is running at http://127.0.0.1:8080 (this machine only)."
  echo "For remote access use a tunnel or HTTPS reverse proxy, and set PANEL_COOKIE_SECURE=true."
  echo "Update later with: cd $dir && docker compose pull && docker compose up -d"
}

main "$@"
