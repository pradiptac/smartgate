#!/bin/sh
# Installs GatePass for one customer on this server, or updates it. Run it again after
# changing a setting or fetching a new version: it keeps all data and secrets.
#   install.sh /etc/gatepass     a folder with settings.env, see settings.env.example
set -eu
umask 077

folder=${1:?Usage: install.sh FOLDER}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=deploy/dedicated/lib.sh
. "$here/lib.sh"
[ -f "$settings" ] || { echo "$settings is missing. Copy settings.env.example and fill it in." >&2; exit 1; }
chmod 600 "$settings" # It has the password of the mail server.

password() { openssl rand -hex 24; }
key() { openssl rand -base64 32; }
if [ ! -f "$secrets" ]; then
  # New keys could not open what the old ones closed.
  if has postgres; then
    echo "This server has data, but $secrets is missing. Put back the copy that you kept." >&2
    exit 1
  fi
  # Written as a whole or not at all.
  cat > "$secrets.new" <<END
# Made by install.sh. Keep a copy apart from the backups: without it they cannot be read.
POSTGRES_PASSWORD=$(password)
GATEPASS_API_DATABASE_PASSWORD=$(password)
GATEPASS_WORKER_DATABASE_PASSWORD=$(password)
GATEPASS_PLATFORM_DATABASE_PASSWORD=$(password)
GATEPASS_STORAGE_SECRET_KEY=$(password)
GATEPASS_JWT_KEYS=k1:$(key)
GATEPASS_ENCRYPTION_KEYS=k1:$(key)
GATEPASS_LOOKUP_KEY=$(key)
END
  mv "$secrets.new" "$secrets"
  echo "Made new secrets in $secrets. Keep a copy somewhere else."
fi
# Later versions need more than the first one made.
for name in GATEPASS_BACKUP_DATABASE_PASSWORD GATEPASS_BACKUP_PASSWORD GATEPASS_GRAFANA_PASSWORD; do
  [ -z "$(secret $name)" ] || continue
  echo "$name=$(password)" >> "$secrets"
  echo "Added $name to $secrets. Renew the copy that you keep."
done
[ -n "$(setting GATEPASS_BACKUP_TO)" ] || echo "WARNING: GATEPASS_BACKUP_TO is empty, so there are no backups. If this server breaks, everything is lost." >&2
[ -n "$(setting GATEPASS_ALERTS_TO)" ] || echo "WARNING: GATEPASS_ALERTS_TO is empty, so nobody hears when something breaks." >&2

compose --profile setup config -q # Says which setting is missing.
echo "Building the programs"
compose build

if has postgres; then
  echo "Saving the database before the update"
  mkdir -p "$folder/before-update"
  compose up -d --wait postgres
  copy=$folder/before-update/$(date -u +%Y%m%dT%H%M%SZ).dump
  compose exec -T postgres pg_dump -U postgres -Fc gatepass > "$copy.part"
  mv "$copy.part" "$copy"
  # Three are enough to go back. They are no replacement for backups on another machine.
  # shellcheck disable=SC2012 # The names are dates.
  ls -1 "$folder"/before-update/*.dump | sort -r | tail -n +4 | while read -r old; do rm -- "$old"; done
fi

place=yes
if [ -n "$(setting GATEPASS_BACKUP_TO)" ]; then
  echo "Trying the place for backups"
  compose run --rm --no-deps backup ready || place=no
fi

echo "Starting"
compose up -d --remove-orphans
compose run --rm organization

echo "Waiting until everything answers"
for part in api:8080/readyz admin:3000/ reception:3000/ visitor:3000/; do
  tries=0
  until compose exec -T proxy wget -q -O /dev/null "http://$part"; do
    tries=$((tries + 1))
    if [ $tries -ge 60 ]; then
      echo "$part does not answer. Look at: docker compose -p gatepass-dedicated logs ${part%%:*}" >&2
      exit 1
    fi
    sleep 2
  done
done
if ! compose ps --status running --services | grep -qx worker; then
  echo "The worker does not run. Look at: docker compose -p gatepass-dedicated logs worker" >&2
  exit 1
fi
if [ $place = no ]; then
  echo "THERE ARE NO BACKUPS: the place in GATEPASS_BACKUP_TO cannot be used, see above." >&2
fi
echo "GatePass runs. The malware scanner may need some minutes more before files are checked."
