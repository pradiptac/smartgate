#!/bin/sh
# Puts a backup back, on this server or on a new one.
#   restore.sh FOLDER [TIME]     TIME is from the list of backups. Without it, the last one.
# The folder needs settings.env, and the secrets.env that belongs to the backup. Everything
# that was entered after the backup is lost, so this asks first. "--yes" does not ask.
set -eu
umask 077

yes=no
[ "${1:-}" != --yes ] || { yes=yes; shift; }
folder=${1:?Usage: restore.sh [--yes] FOLDER [TIME]}
time=${2:-latest}
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=deploy/dedicated/lib.sh
. "$here/lib.sh"
[ -f "$secrets" ] || { echo "$secrets is missing. Put back the copy that you kept: without it a backup is of no use." >&2; exit 1; }
[ -n "$(setting GATEPASS_BACKUP_TO)" ] || { echo "GATEPASS_BACKUP_TO is not set in $settings." >&2; exit 1; }

if [ $yes = no ]; then
  if has postgres; then echo "This replaces the database and all files of this installation."; fi
  printf 'Put back the backup "%s"? Type yes: ' "$time"
  read -r answer
  [ "$answer" = yes ] || exit 1
fi

echo "Building the programs"
compose build --quiet
echo "Stopping them"
compose stop proxy api worker backup admin reception visitor
# A new server knows the groups of the database only after the migrations have run.
compose up -d --wait postgres storage
compose run --rm logins
compose stop storage
compose run --rm -e POSTGRES_PASSWORD="$(secret POSTGRES_PASSWORD)" -v gatepass-dedicated_files:/put-back backup restore "$time"
"$here/install.sh" "$folder"
echo "The backup is back. Tell reception and security from when it is: later entries are lost."
