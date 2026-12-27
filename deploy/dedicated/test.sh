#!/bin/sh
# Installs an example customer on this machine, updates it, and looks at the result from
# outside. For CI: it leaves everything running. Not for a server that has a real customer.
set -eu
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
if [ -n "$(docker volume ls -q -f name=^gatepass-dedicated_)" ]; then
  echo "There is an installation on this machine already." >&2
  exit 1
fi
folder=$(mktemp -d)
port=8443
sed -e 's/visits\.example\.com/visits.localhost/' -e 's/^GATEPASS_TLS=.*/GATEPASS_TLS=internal/' \
  -e 's/^GATEPASS_ADMIN_NAME=/&Meera Rao/' -e 's/^GATEPASS_ADMIN_EMAIL=/&meera@example.com/' \
  -e 's/^GATEPASS_BACKUP_TO=/&\/repository/' -e "s|^GATEPASS_BACKUP_FOLDER=|&$folder/elsewhere|" \
  -e 's/^GATEPASS_ALERTS_TO=/&oncall@example.com/' \
  "$here/settings.env.example" > "$folder/settings.env"
mkdir "$folder/elsewhere"
# On another machine it belongs to somebody else.
[ "$(id -u)" != 0 ] || chown 1000 "$folder" "$folder/elsewhere"
printf 'GATEPASS_HTTP_PORT=8880\nGATEPASS_HTTPS_PORT=%s\n' $port >> "$folder/settings.env"

"$here/install.sh" "$folder"
before=$(sha256sum "$folder/secrets.env")
"$here/install.sh" "$folder"
[ "$before" = "$(sha256sum "$folder/secrets.env")" ] || { echo "An update changed the secrets." >&2; exit 1; }
[ -s "$(ls "$folder"/before-update/*.dump)" ] || { echo "The update saved no database." >&2; exit 1; }
[ "$(stat -c %a "$folder/secrets.env")" = 600 ] || { echo "Others can read the secrets." >&2; exit 1; }

authority() { docker cp -q gatepass-dedicated-proxy-1:/data/caddy/pki/authorities/local/root.crt "$folder/ca.crt"; }
authority
get() {
  host=$1.visits.localhost
  [ "$1" = visitor ] && host=visits.localhost
  shift
  path=$1
  shift
  curl -sS --max-time 20 --cacert "$folder/ca.crt" --resolve "$host:$port:127.0.0.1" "$@" "https://$host:$port$path"
}
# Speaks to the storage with the key that the programs use.
signed() {
  get files "$@" --aws-sigv4 aws:amz:us-east-1:s3 --user "gatepass:$(sed -n 's/^GATEPASS_STORAGE_SECRET_KEY=//p' "$folder/secrets.env")"
}
sql() { docker exec gatepass-dedicated-postgres-1 psql -U postgres -d gatepass -Atc "$1"; }
expect() { [ "$2" = "$3" ] || { echo "$1: got \"$2\", expected \"$3\"" >&2; exit 1; }; }
status="-o /dev/null -w %{http_code}"

for app in admin reception visitor; do
  # shellcheck disable=SC2086
  expect "$app page" "$(get $app / $status)" 200
  script=$(get $app / | grep -o '/_next/static/[^"]*\.js' | head -1)
  # shellcheck disable=SC2086
  expect "$app script" "$(get $app "$script" $status)" 200
done
get visitor /api/v1/public/example/config | grep -q '"Example Industries"' || { echo "The booking page does not know the organization." >&2; exit 1; }
# shellcheck disable=SC2086
expect "API for phones" "$(get api /api/v1/auth/me $status)" 401
# shellcheck disable=SC2086
expect "other paths of the API" "$(get api /readyz $status)" 404
# shellcheck disable=SC2086
expect "files without a signature" "$(get files /gatepass/x $status)" 403
get files /gatepass/x -X OPTIONS -D - -o /dev/null -H 'Origin: https://visits.localhost' -H 'Access-Control-Request-Method: PUT' \
  | grep -qi '^access-control-allow-origin: https://visits.localhost' || { echo "Visitors cannot upload." >&2; exit 1; }

# Rate limits and the audit log need the address of the caller, and not one that they invent.
get admin /api/v1/auth/login -o /dev/null -H 'Content-Type: application/json' -H 'X-GatePass-Client: web' -H 'X-Forwarded-For: 203.0.113.9' \
  -d '{"tenant":"example","identifier":"meera@example.com","password":"wrong-password-1","client_type":"web"}'
address=$(sql "SELECT host(ip_address) FROM audit_logs WHERE action = 'auth.login_failed'")
case $address in '' | 203.*) echo "The audit log has the address \"$address\"." >&2; exit 1 ;; esac
echo "Callers from this machine have the address $address."

expect "organizations" "$(sql "SELECT count(*) || deployment_mode FROM tenants GROUP BY deployment_mode")" 1dedicated

# A second customer on the same server, with a plan.
customer() { "$here/customer.sh" "$folder" "$@"; }
customer plans "$here/../../backend/cmd/provision/plans.example.json"
customer add -slug=acme -name="Acme Tools" -admin-name="Asha Menon" -admin-email=asha@acme.example -plan=starter
if customer add -slug=acme -name="Another" -admin-name="X Y" -admin-email=x@acme.example -plan=starter 2> /dev/null; then echo "Two customers have the same ID." >&2; exit 1; fi
if customer add -slug=free -name="No plan" -admin-name="X Y" -admin-email=x@free.example 2> /dev/null; then echo "A customer was added without a plan." >&2; exit 1; fi
customer subscription -slug=acme -until=2099-12-31 -set=max_gates=3
customer list | tee "$folder/list"
expect "the second customer" "$(grep '^acme' "$folder/list" | cut -f 2-4 | tr '\t' ' ')" "Starter active 2099-12-31"
expect "the first customer" "$(grep '^example' "$folder/list" | cut -f 2-3 | tr '\t' ' ')" "- unlimited"
get visitor /api/v1/public/acme/config | grep -q '"Acme Tools"' || { echo "The booking page does not know the second customer." >&2; exit 1; }

expect "restarts of the worker" "$(docker inspect -f '{{.RestartCount}}' gatepass-dedicated-worker-1)" 0
docker logs gatepass-dedicated-worker-1 2>&1 | grep -q '"worker started"' || { echo "The worker has not started." >&2; exit 1; }
tries=0
until [ "$(docker inspect -f '{{.State.Health.Status}}' gatepass-dedicated-scanner-1)" = healthy ]; do
  tries=$((tries + 1))
  [ $tries -lt 100 ] || { echo "The scanner does not start." >&2; exit 1; }
  sleep 3
done

# Everything is watched, and nothing raises an alarm.
prometheus() { docker exec gatepass-dedicated-prometheus-1 wget -qO - "http://127.0.0.1:9090/api/v1/$1"; }
tries=0
until [ "$(prometheus 'query?query=sum(up)' | grep -o '"[0-9]*"\]' | tr -dc 0-9)" = 4 ]; do
  tries=$((tries + 1))
  [ $tries -lt 40 ] || { echo "Not all programs are measured:" >&2; prometheus targets >&2; exit 1; }
  sleep 3
done
expect "alarms" "$(prometheus alerts | grep -o '"state":"firing"' | wc -l | tr -d ' ')" 0
prometheus alertmanagers | grep -q '"activeAlertmanagers":\[{"url"' || { echo "Nobody would hear of an alarm." >&2; exit 1; }
docker exec gatepass-dedicated-alertmanager-1 wget -qO - http://127.0.0.1:9093/-/ready
curl -sSf --retry 20 --retry-all-errors --retry-delay 2 -u "admin:$(sed -n 's/^GATEPASS_GRAFANA_PASSWORD=//p' "$folder/secrets.env")" http://127.0.0.1:3030/api/dashboards/uid/gatepass \
  | grep -q '"title":"GatePass"' || { echo "There is no dashboard." >&2; exit 1; }

echo "Losing the server, and putting the backup back on a new one"
backup() { docker exec gatepass-dedicated-backup-1 sh /backup.sh "$@"; }
echo "a passport" > "$folder/file"
signed /gatepass/tenant/probe.pdf -T "$folder/file" -H 'Content-Type: application/pdf'
# The one that runs by itself may be at work, and somebody starts two more.
backup once &
other=$!
backup once
wait $other
backup check
docker exec gatepass-dedicated-backup-1 sh -c '[ "$(find /repository/data -type f | wc -l)" -gt 1 ]' || { echo "There is no backup in the folder." >&2; exit 1; }
if docker exec gatepass-dedicated-backup-1 grep -rq "a passport" /repository; then echo "The backup can be read by anybody." >&2; exit 1; fi
sql "UPDATE tenants SET name = 'After the backup'"
docker exec gatepass-dedicated-backup-1 wget -qO - http://127.0.0.1:9101/metrics | grep -q '^gatepass_backup_last_check_timestamp_seconds [0-9]' \
  || { echo "The backup says nothing about itself." >&2; exit 1; }
people=$(sql "SELECT string_agg(id::text, ' ') FROM users")
# The server is lost while it works on the backups, so its lock stays there.
docker exec gatepass-dedicated-backup-1 sh -c 'exec 9> /state/lock; flock 9
  until [ -n "$(ls /repository/locks)" ]; do
    restic check --quiet --read-data > /dev/null 2>&1 &
    while [ -z "$(ls /repository/locks)" ] && kill -0 $! 2> /dev/null; do :; done
    kill -9 $! 2> /dev/null || true
    wait $! 2> /dev/null || true
  done'
docker compose -p gatepass-dedicated --profile backup --profile monitoring down -v 2> /dev/null
"$here/restore.sh" --yes "$folder"
authority
expect "organization after the restore" "$(sql "SELECT string_agg(name, ', ' ORDER BY slug) FROM tenants")" "Acme Tools, Example Industries"
expect "people after the restore" "$(sql "SELECT string_agg(id::text, ' ') FROM users")" "$people"
expect "file after the restore" "$(signed /gatepass/tenant/probe.pdf -w ' %{content_type}')" "a passport
 application/pdf"
get visitor /api/v1/public/example/config | grep -q '"Example Industries"' || { echo "The booking page does not work after the restore." >&2; exit 1; }
# Otherwise it takes half an hour until the lock counts as left behind.
docker exec gatepass-dedicated-backup-1 restic unlock --quiet --remove-all
backup once
echo "The installation works."
