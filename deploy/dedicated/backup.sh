#!/bin/sh
# Backups of one installation, encrypted before they leave the server.
#   run              one every some hours, for ever
#   once             one now
#   ready            see whether the place can be used
#   check            read a backup back and see whether it can be used
#   list             what there is
#   restore TIME     put one back: a time from the list, or "latest". restore.sh runs this,
#                    with the volume of the files at /put-back
# A backup is two snapshots with the same tag: the database first, then the files, so that
# every file that the database knows is there.
set -eu
# shellcheck disable=SC3040 # The shell of Alpine has it.
set -o pipefail
state=/state
export RESTIC_CACHE_DIR=$state/cache

say() { echo "$(date -u +%FT%TZ) $*"; }

# Prometheus reads this file, and the health check of the container looks at it.
note() {
  date +%s > "$state/$1"
  mkdir -p "$state/web"
  {
    for name in success check; do
      [ ! -f "$state/$name" ] || echo "gatepass_backup_last_${name}_timestamp_seconds $(cat "$state/$name")"
    done
  } > "$state/web/metrics.new"
  mv "$state/web/metrics.new" "$state/web/metrics"
}

ready() {
  restic cat config > /dev/null 2>&1 && return
  # Fails if there is a repository that this password does not open.
  say "Making a new repository"
  restic init
}

once() {
  tag=$(date -u +%Y%m%dT%H%M%SZ)
  say "Backup $tag"
  ready
  restic unlock --quiet # Of a backup that was cut off. Locks of a running one stay.
  restic backup --quiet --host gatepass --tag "database,$tag" --stdin-filename database.dump --stdin-from-command -- \
    pg_dump -Fc --no-password
  restic backup --quiet --host gatepass --tag "files,$tag" /files
  note success
  if [ "${GATEPASS_BACKUP_CLEAN_UP:-yes}" = yes ]; then
    restic forget --quiet --host gatepass --group-by host,paths --keep-within 2d --keep-daily 14 --keep-weekly 5 --prune
  fi
  say "Done"
}

check() {
  say "Reading the last backup"
  restic check --quiet --read-data-subset=10%
  # Goes through the whole copy, so a damaged or cut off one is found.
  restic dump --tag database latest /database.dump | pg_restore -f /dev/null
  note check
  say "It can be used"
}

run() {
  every=$((${GATEPASS_BACKUP_HOURS:-6} * 3600))
  mkdir -p "$state/web"
  touch "$state/web/metrics"
  busybox-extras httpd -p 9101 -h "$state/web"
  while true; do
    last=$(cat "$state/success" 2>/dev/null || echo 0)
    checked=$(cat "$state/check" 2>/dev/null || echo 0)
    if [ $(($(date +%s) - last)) -ge "$every" ]; then
      # In a shell of its own: a failure is tried again soon, and seen by who watches.
      sh /backup.sh once || say "THE BACKUP FAILED"
    fi
    if [ -f "$state/success" ] && [ $(($(date +%s) - checked)) -ge 604800 ]; then
      sh /backup.sh check || say "THE BACKUP CANNOT BE USED"
    fi
    sleep 300 &
    wait $!
  done
}

restore() {
  only=
  [ "$1" = latest ] || only=,$1
  # Both parts have to be of the same backup.
  time=$(restic snapshots --host gatepass --tag "files$only" --latest 1 --json | grep -o '[0-9]\{8\}T[0-9]\{6\}Z' | tail -1) || true
  [ -n "$time" ] || { say "There is no such backup"; exit 1; }
  # Looks at it before anything is deleted.
  trap 'rm -f "$state/restore.dump"' EXIT
  restic dump --tag "database,$time" latest /database.dump > "$state/restore.dump"
  pg_restore -f /dev/null "$state/restore.dump"
  say "Putting back $time"
  export PGUSER=postgres PGPASSWORD="$POSTGRES_PASSWORD"
  psql -q -d postgres -v ON_ERROR_STOP=1 -c 'DROP DATABASE IF EXISTS gatepass WITH (FORCE)' -c 'CREATE DATABASE gatepass'
  pg_restore --exit-on-error -d gatepass "$state/restore.dump"
  restic restore --quiet --tag "files,$time" latest:/files --target /put-back --delete
  say "Done"
}

case $1 in
  run | once | ready | check) "$1" ;;
  list) restic snapshots --host gatepass --tag files --compact ;;
  restore) restore "$2" ;;
  healthy) [ $(($(date +%s) - $(cat "$state/success"))) -lt $((${GATEPASS_BACKUP_HOURS:-6} * 7200)) ] ;;
  *) echo "Unknown: $1" >&2; exit 1 ;;
esac
