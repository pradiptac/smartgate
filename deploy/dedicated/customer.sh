#!/bin/sh
# Looks after several customers on one server that install.sh has set up. Each is an
# organization of its own: other people, visitors, settings and plan.
#   customer.sh /etc/gatepass plans plans.json
#   customer.sh /etc/gatepass add -slug=acme -name="Acme Tools" -admin-name="Meera Rao" -admin-email=meera@acme.example -plan=business
#   customer.sh /etc/gatepass subscription -slug=acme -until=2027-12-31
#   customer.sh /etc/gatepass list
# docs/operations/several-customers.md explains them.
set -eu
folder=${1:?Usage: customer.sh FOLDER plans FILE | add ... | subscription ... | list}
command=${2:?Say what to do: plans FILE, add, subscription or list}
shift 2
here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
# shellcheck source=deploy/dedicated/lib.sh
. "$here/lib.sh"
has postgres || { echo "GatePass is not installed on this server. Run install.sh first." >&2; exit 1; }

provision() { compose run --rm --no-deps -T organization /provision "$@"; }
case $command in
  plans) provision plans - < "${1:?Name the file with the plans, see plans.example.json}" ;;
  add) provision tenant "$@" < /dev/null ;;
  subscription) provision subscription "$@" < /dev/null ;;
  list) provision usage < /dev/null ;;
  *) echo "customer.sh does not know \"$command\". It knows plans, add, subscription and list." >&2; exit 1 ;;
esac
