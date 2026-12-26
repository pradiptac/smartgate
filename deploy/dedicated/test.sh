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
  "$here/settings.env.example" > "$folder/settings.env"
printf 'GATEPASS_HTTP_PORT=8880\nGATEPASS_HTTPS_PORT=%s\n' $port >> "$folder/settings.env"

"$here/install.sh" "$folder"
before=$(sha256sum "$folder/secrets.env")
"$here/install.sh" "$folder"
[ "$before" = "$(sha256sum "$folder/secrets.env")" ] || { echo "An update changed the secrets." >&2; exit 1; }
[ -s "$(ls "$folder"/before-update/*.dump)" ] || { echo "The update saved no database." >&2; exit 1; }
[ "$(stat -c %a "$folder/secrets.env")" = 600 ] || { echo "Others can read the secrets." >&2; exit 1; }

docker cp gatepass-dedicated-proxy-1:/data/caddy/pki/authorities/local/root.crt "$folder/ca.crt"
get() {
  host=$1.visits.localhost
  [ "$1" = visitor ] && host=visits.localhost
  shift
  path=$1
  shift
  curl -sS --max-time 20 --cacert "$folder/ca.crt" --resolve "$host:$port:127.0.0.1" "$@" "https://$host:$port$path"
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
expect "restarts of the worker" "$(docker inspect -f '{{.RestartCount}}' gatepass-dedicated-worker-1)" 0
docker logs gatepass-dedicated-worker-1 2>&1 | grep -q '"worker started"' || { echo "The worker has not started." >&2; exit 1; }
tries=0
until [ "$(docker inspect -f '{{.State.Health.Status}}' gatepass-dedicated-scanner-1)" = healthy ]; do
  tries=$((tries + 1))
  [ $tries -lt 100 ] || { echo "The scanner does not start." >&2; exit 1; }
  sleep 3
done
echo "The installation works."
