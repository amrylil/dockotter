#!/usr/bin/env bash
# Installs the Dockotter panel from Docker Hub and sets up how it is accessed.
#   curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh | bash
#
# Run it again to change how the panel is accessed. The database, admin password, and master key are kept.
#
# Optional environment variables (without a terminal, they replace the questions):
#   DOCKOTTER_DIR             install directory (default: $HOME/dockotter)
#   PANEL_VERSION             image tag to pin (default: the tag in docker-compose.yml)
#   PANEL_HOST_PORT           port on 127.0.0.1 (default: 8080)
#   DOCKOTTER_ACCESS          local, cloudflare, caddy, nginx, or apache
#   DOCKOTTER_DOMAIN          domain of the panel, for caddy, nginx, and apache
#   CLOUDFLARE_TUNNEL_TOKEN   token of the tunnel, for cloudflare
set -euo pipefail
shopt -s inherit_errexit # a question left unanswered inside $(...) ends the script

COMPOSE_URL="${DOCKOTTER_COMPOSE_URL:-https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml}"
INTERACTIVE=""

die() {
  echo "Error: $*" >&2
  exit 1
}

random_hex() {
  od -An -v -tx1 -N"$1" /dev/urandom | tr -d ' \n'
}

# The script itself arrives on stdin, so questions go through the terminal.
say() {
  printf '%s\n' "$*" >/dev/tty
}

ask() {
  local reply
  printf '%s' "$1" >/dev/tty
  IFS= read -r reply </dev/tty || die "no answer."
  printf '%s' "$reply"
}

ask_secret() {
  local reply
  printf '%s' "$1" >/dev/tty
  IFS= read -rs reply </dev/tty || die "no answer."
  printf '\n' >/dev/tty
  printf '%s' "$reply"
}

port_in_use() {
  (: <"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

running() {
  [ "$(docker container inspect -f '{{.State.Running}}' "$1" 2>/dev/null)" = true ]
}

# get_env and set_env work on .env.tmp, which replaces .env once the images are downloaded.
get_env() {
  sed -n "s/^$1=//p" .env.tmp | tail -n 1
}

set_env() {
  KEY="$1" VALUE="$2" awk '
    index($0, ENVIRON["KEY"] "=") == 1 { if (!done) print ENVIRON["KEY"] "=" ENVIRON["VALUE"]; done = 1; next }
    { print }
    END { if (!done) print ENVIRON["KEY"] "=" ENVIRON["VALUE"] }
  ' .env.tmp >.env.new.tmp
  mv .env.new.tmp .env.tmp
}

# set_profile starts one optional Compose service, or none, and keeps profiles the user added.
set_profile() {
  local kept
  kept="$(get_env COMPOSE_PROFILES | tr ',' '\n' | grep -vxE 'tunnel|caddy|' | paste -sd, - || true)"
  set_env COMPOSE_PROFILES "${kept:+$kept${1:+,}}$1"
}

# write_config keeps an earlier version that differs, because users are meant to edit these files.
write_config() {
  local file="$1" content="$2"
  if [ -e "$file" ] && [ "$(cat "$file")" != "$content" ]; then
    mv "$file" "$file.bak"
    echo "The previous $file is kept as $file.bak"
  fi
  printf '%s\n' "$content" >"$file"
}

choose_access() {
  local existing="$1" fallback=1 reply
  say ""
  say "How will you open the panel?"
  if [ -n "$existing" ]; then
    fallback=0
    say "  0) Keep the current setup"
  fi
  say "  1) Without a domain, only from this server"
  say "  2) Cloudflare Tunnel (no public IP needed)"
  say "  3) Domain with automatic HTTPS, using Caddy (needs a public IP and free ports 80 and 443)"
  say "  4) Domain with the Nginx or Apache already on this server"
  while true; do
    reply="$(ask "Choose [$fallback]: ")"
    case "$reply" in
      "") [ "$fallback" = 0 ] && echo keep || echo local; return ;;
      0) [ -n "$existing" ] && { echo keep; return; } ;;
      1) echo local; return ;;
      2) echo cloudflare; return ;;
      3)
        if caddy_ports_free; then
          echo caddy
          return
        fi
        say "Port 80 or 443 is already used on this server. Choose another option."
        ;;
      4)
        while true; do
          reply="$(ask "1) Nginx or 2) Apache? ")"
          case "$reply" in
            1) echo nginx; return ;;
            2) echo apache; return ;;
          esac
        done
        ;;
    esac
  done
}

caddy_ports_free() {
  running dockotter-caddy || { ! port_in_use 80 && ! port_in_use 443; }
}

choose_port() {
  local port="${PANEL_HOST_PORT:-}" next
  if [ -z "$port" ]; then
    port="$(get_env PANEL_HOST_PORT)"
    port="${port:-8080}"
  fi
  while true; do
    if ! [[ "$port" =~ ^[1-9][0-9]{0,4}$ ]] || [ "$port" -gt 65535 ]; then
      [ -n "$INTERACTIVE" ] || die "PANEL_HOST_PORT must be a port number."
      say "Enter a number from 1 to 65535."
    elif port_in_use "$port"; then
      [ -n "$INTERACTIVE" ] || die "port $port is already used on this server. Set PANEL_HOST_PORT to a free port."
      say "Port $port is already used by another program on this server."
    else
      break
    fi
    next=8081
    while port_in_use "$next"; do next=$((next + 1)); done
    port="$(ask "Port for the panel [$next]: ")"
    port="${port:-$next}"
  done
  echo "$port"
}

choose_domain() {
  local domain="${DOCKOTTER_DOMAIN:-}"
  while true; do
    if [ -z "$domain" ]; then
      [ -n "$INTERACTIVE" ] || die "set DOCKOTTER_DOMAIN to the domain of the panel."
      domain="$(ask "Domain of the panel, such as panel.example.com: ")"
    fi
    domain="${domain#*://}"
    domain="$(printf '%s' "${domain%%/*}" | tr '[:upper:]' '[:lower:]')"
    if [ "${#domain}" -le 253 ] && [[ "$domain" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$ ]]; then
      echo "$domain"
      return
    fi
    [ -n "$INTERACTIVE" ] || die "DOCKOTTER_DOMAIN is not a valid domain."
    say "That is not a valid domain."
    domain=""
  done
}

choose_token() {
  local saved input token decoded
  saved="$(get_env CLOUDFLARE_TUNNEL_TOKEN)"
  input="${CLOUDFLARE_TUNNEL_TOKEN:-}"
  if [ -z "$input" ] && [ -n "$INTERACTIVE" ]; then
    say ""
    say "Create a tunnel in Cloudflare Zero Trust and copy its token. The whole install command works too."
  fi
  while true; do
    if [ -z "$input" ]; then
      if [ -n "$INTERACTIVE" ]; then
        input="$(ask_secret "Tunnel token (hidden${saved:+, press Enter to keep the saved one}): ")"
      fi
      input="${input:-$saved}"
    fi
    token="$(printf '%s' "$input" | grep -oE 'eyJ[A-Za-z0-9+/=_-]{20,}' | tail -n 1 || true)"
    decoded="$(printf '%s' "$token" | base64 -d 2>/dev/null | tr -d '\0' || true)"
    case "$decoded" in
      *'"t":'*)
        echo "$token"
        return
        ;;
    esac
    [ -n "$INTERACTIVE" ] || die "set CLOUDFLARE_TUNNEL_TOKEN to a valid tunnel token."
    say "That is not a tunnel token. It starts with eyJ."
    input=""
    saved=""
  done
}

# wait_for runs a check once a second until it succeeds.
wait_for() {
  local seconds="$1"
  shift
  for _ in $(seq 1 "$seconds"); do
    "$@" >/dev/null 2>&1 && return
    sleep 1
  done
  return 1
}

tunnel_connected() {
  grep -q "Registered tunnel connection" < <(docker compose logs cloudflared 2>&1)
}

nginx_config() {
  cat <<CONF
# Dockotter panel. Edit as needed; certbot adds HTTPS to this file.
server {
    listen 80;
    listen [::]:80;
    server_name $1;

    # The panel sets its own upload limits.
    client_max_body_size 0;
    proxy_request_buffering off;

    location / {
        proxy_pass http://127.0.0.1:$2;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;

        # Agent connections and live logs
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_buffering off;
        proxy_read_timeout 3600s;
    }
}
CONF
}

apache_config() {
  cat <<CONF
# Dockotter panel. Edit as needed; certbot adds HTTPS in a copy of this file.
# Needs the modules proxy, proxy_http, proxy_wstunnel, rewrite, and headers.
<VirtualHost *:80>
    ServerName $1

    # The panel sets its own upload limits.
    LimitRequestBody 0

    ProxyPreserveHost On
    ProxyTimeout 3600
    RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}

    # Agent connections
    RewriteEngine On
    RewriteCond %{HTTP:Upgrade} websocket [NC]
    RewriteRule ^/(.*)$ ws://127.0.0.1:$2/\$1 [P,L]

    # flushpackets keeps live logs from being held back
    ProxyPass / http://127.0.0.1:$2/ flushpackets=on
    ProxyPassReverse / http://127.0.0.1:$2/
</VirtualHost>
CONF
}

caddy_config() {
  cat <<CONF
# Dockotter panel. After editing, run: docker compose restart caddy
$1 {
	reverse_proxy panel:8080 {
		flush_interval -1
	}
}
CONF
}

show_proxy_steps() {
  local access="$1" domain="$2" file="$3"
  echo
  echo "To finish, install $file:"
  if [ "$access" = nginx ]; then
    echo "  sudo cp $file /etc/nginx/conf.d/dockotter.conf"
    echo "  sudo nginx -t && sudo systemctl reload nginx"
  elif [ -d /etc/httpd ]; then
    echo "  sudo cp $file /etc/httpd/conf.d/dockotter.conf"
    echo "  sudo apachectl configtest && sudo systemctl restart httpd"
  else
    echo "  sudo cp $file /etc/apache2/sites-available/dockotter.conf"
    echo "  sudo a2enmod proxy proxy_http proxy_wstunnel rewrite headers && sudo a2ensite dockotter"
    echo "  sudo apachectl configtest && sudo systemctl restart apache2"
  fi
  if [ "$(getenforce 2>/dev/null || true)" = Enforcing ]; then
    echo "  sudo setsebool -P httpd_can_network_connect 1"
  fi
  echo "Then add HTTPS, for example with certbot:"
  echo "  sudo certbot --$access -d $domain"
  echo "Log in at https://$domain. Logging in without HTTPS does not work."
}

# Wrapped in a function so a partially downloaded script never runs.
main() {
  local dir="${DOCKOTTER_DIR:-$HOME/dockotter}"

  command -v curl >/dev/null || die "curl is required."
  command -v docker >/dev/null || die "Docker is required: https://docs.docker.com/engine/install/"
  docker compose version >/dev/null 2>&1 || die "the Docker Compose plugin is required: https://docs.docker.com/compose/install/"
  docker info >/dev/null 2>&1 || die "cannot reach the Docker daemon. Start it, or run this script as a user allowed to use Docker."
  if (: >/dev/tty) 2>/dev/null; then INTERACTIVE=1; fi

  local access="${DOCKOTTER_ACCESS:-}"
  case "$access" in
    "" | local | cloudflare | caddy | nginx | apache) ;;
    *) die "DOCKOTTER_ACCESS must be local, cloudflare, caddy, nginx, or apache." ;;
  esac
  [[ "${PANEL_VERSION:-}" =~ ^[A-Za-z0-9._-]*$ ]] || die "PANEL_VERSION is not a valid image tag."

  if [ ! -e "$dir/docker-compose.yml" ] && docker container inspect dockpilot-panel >/dev/null 2>&1; then
    die "a dockpilot-panel container already exists but $dir has no installation. Set DOCKOTTER_DIR to its existing directory."
  fi

  mkdir -p "$dir"
  cd "$dir"
  dir="$PWD"

  # A new master key could not decrypt secrets stored in an existing database.
  if [ ! -e .env ] && [ -e data ]; then
    die "$dir/data exists but $dir/.env does not. Restore .env with the original PANEL_MASTER_KEY first."
  fi

  # Everything is prepared in .tmp files, so a failed run changes nothing.
  trap 'rm -f .env.tmp .env.new.tmp docker-compose.yml.tmp' EXIT
  # Values from the shell would win over the ones in .env.
  export -n PANEL_VERSION PANEL_HOST_PORT CLOUDFLARE_TUNNEL_TOKEN
  unset COMPOSE_PROFILES COMPOSE_FILE COMPOSE_PROJECT_NAME
  local old_umask password="" existing=""
  old_umask="$(umask)"
  umask 077
  if [ -e .env ]; then
    existing=1
    cat .env >.env.tmp
    echo "Found an installation in $dir. Its database, password, and master key are kept."
  else
    password="$(random_hex 12)"
    cat >.env.tmp <<ENV
# Back up PANEL_MASTER_KEY: stored secrets cannot be decrypted without it.
PANEL_MASTER_KEY=$(random_hex 32)
PANEL_ADMIN_USER=admin
PANEL_ADMIN_PASS=$password
# Set to true when the panel is served over HTTPS.
PANEL_COOKIE_SECURE=false
ENV
  fi

  if [ -z "$access" ]; then
    if [ -n "$INTERACTIVE" ]; then
      access="$(choose_access "$existing")"
    elif [ -n "$existing" ]; then
      access=keep
    else
      access=local
    fi
  elif [ "$access" = caddy ] && ! caddy_ports_free; then
    die "Caddy needs ports 80 and 443, but they are already used on this server."
  fi

  local domain="" token=""
  case "$access" in
    cloudflare)
      token="$(choose_token)"
      set_env CLOUDFLARE_TUNNEL_TOKEN "$token"
      set_profile tunnel
      ;;
    caddy)
      domain="$(choose_domain)"
      set_profile caddy
      ;;
    nginx | apache)
      domain="$(choose_domain)"
      set_profile ""
      ;;
    local) set_profile "" ;;
  esac
  case "$access" in
    keep) ;;
    local) set_env PANEL_COOKIE_SECURE false ;;
    *) set_env PANEL_COOKIE_SECURE true ;;
  esac

  if [ -n "${PANEL_VERSION:-}" ]; then
    set_env PANEL_VERSION "$PANEL_VERSION"
  fi

  local port saved_port
  saved_port="$(get_env PANEL_HOST_PORT)"
  saved_port="${saved_port:-8080}"
  if running dockpilot-panel && [ "${PANEL_HOST_PORT:-$saved_port}" = "$saved_port" ]; then
    port="$saved_port"
  else
    port="$(choose_port)"
  fi
  if [ "$port" != "$saved_port" ]; then
    set_env PANEL_HOST_PORT "$port"
  fi
  umask "$old_umask"

  if [ ! -e docker-compose.yml ]; then
    curl -fsSL "$COMPOSE_URL" -o docker-compose.yml.tmp || die "could not download docker-compose.yml."
  elif { [ "$access" = caddy ] || [ "$port" != 8080 ]; } && ! grep -q PANEL_HOST_PORT docker-compose.yml; then
    # Files from before v2.3.0-rc2 have neither Caddy nor a port setting.
    if [ -n "$INTERACTIVE" ]; then
      say "This needs a newer docker-compose.yml. Your current file will be kept as docker-compose.yml.bak."
      local reply
      reply="$(ask "Replace it? [y/N]: ")"
      case "$reply" in
        [Yy]*) ;;
        *) die "nothing was changed." ;;
      esac
    else
      die "this needs a newer docker-compose.yml. Move the one in $dir away, then run this again."
    fi
    curl -fsSL "$COMPOSE_URL" -o docker-compose.yml.tmp || die "could not download docker-compose.yml."
  else
    cat docker-compose.yml >docker-compose.yml.tmp
  fi

  echo
  if ! docker compose --project-directory . --env-file .env.tmp -f docker-compose.yml.tmp pull </dev/null; then
    local tag
    tag="$(get_env PANEL_VERSION)"
    echo >&2
    echo "Could not download the images for version ${tag:-v2}. Nothing was installed or changed." >&2
    echo "If that version was not found, choose one from https://hub.docker.com/r/ulilamry/dockotter/tags" >&2
    echo "Then run: curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh | PANEL_VERSION=<version> bash" >&2
    exit 1
  fi

  if [ -e docker-compose.yml ] && ! cmp -s docker-compose.yml docker-compose.yml.tmp; then
    mv docker-compose.yml docker-compose.yml.bak
  fi
  mv docker-compose.yml.tmp docker-compose.yml
  mv .env.tmp .env

  case "$access" in
    nginx) write_config nginx.conf "$(nginx_config "$domain" "$port")" ;;
    apache) write_config apache.conf "$(apache_config "$domain" "$port")" ;;
    caddy)
      mkdir -p caddy
      write_config caddy/Caddyfile "$(caddy_config "$domain")"
      ;;
  esac
  # Remove the services of the previous choice; a new Caddyfile also needs a new container.
  if [ "$access" != keep ]; then
    [ "$access" = cloudflare ] || docker rm -f dockotter-cloudflared >/dev/null 2>&1 || true
    docker rm -f dockotter-caddy >/dev/null 2>&1 || true
  fi

  docker compose up -d </dev/null || die "the panel could not be started. Fix the problem above, then run: cd $dir && docker compose up -d"

  echo
  if [ -n "$password" ]; then
    echo "Admin login: admin / $password"
    echo "Secrets are stored in $dir/.env. Back up that file."
  else
    echo "The first admin password is in $dir/.env, as PANEL_ADMIN_PASS."
  fi
  wait_for 30 curl -fsS "http://127.0.0.1:$port/api/health" ||
    die "the panel did not become healthy. Check: cd $dir && docker compose logs panel"
  echo "Dockotter is running at http://127.0.0.1:$port (this server only)."

  case "$access" in
    local)
      echo "To open it from another computer, run this there, then open http://127.0.0.1:$port:"
      echo "  ssh -L $port:127.0.0.1:$port ${USER:-user}@<this-server>"
      ;;
    cloudflare)
      if wait_for 30 tunnel_connected; then
        echo "Cloudflare Tunnel is connected."
      else
        echo "Warning: the tunnel is not connected yet. Check: cd $dir && docker compose logs cloudflared" >&2
      fi
      echo "To finish, add a public hostname to the tunnel in Cloudflare: type HTTP, URL panel:8080."
      echo "Then log in through that hostname."
      ;;
    caddy)
      if wait_for 60 curl -fsS --resolve "$domain:443:127.0.0.1" "https://$domain/api/health"; then
        echo "Log in at https://$domain"
      else
        echo "Warning: https://$domain has no certificate yet. Its DNS must point to this server, and" >&2
        echo "ports 80 and 443 must be reachable from the internet. Caddy keeps retrying." >&2
        echo "Check: cd $dir && docker compose logs caddy" >&2
      fi
      ;;
    nginx | apache) show_proxy_steps "$access" "$domain" "$dir/$access.conf" ;;
  esac

  echo
  echo "Update later with: cd $dir && docker compose pull && docker compose up -d"
  echo "Run the installer again to change how the panel is accessed."
}

main "$@"
