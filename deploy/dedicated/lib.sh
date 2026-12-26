# Shared by install.sh and restore.sh, which set "folder" and "here".
# shellcheck shell=sh disable=SC2154,SC2034
settings=$folder/settings.env
secrets=$folder/secrets.env

setting() { sed -n "s/^$1=//p" "$settings" | tail -1; }
secret() { sed -n "s/^$1=//p" "$secrets" | tail -1; }

compose() {
  profiles=
  [ -z "$(setting GATEPASS_BACKUP_TO)" ] || profiles="$profiles --profile backup"
  [ -z "$(setting GATEPASS_ALERTS_TO)" ] || profiles="$profiles --profile monitoring"
  # shellcheck disable=SC2086
  docker compose -f "$here/compose.yaml" ${GATEPASS_COMPOSE_EXTRA:+-f "$GATEPASS_COMPOSE_EXTRA"} \
    --env-file "$settings" --env-file "$secrets" $profiles "$@"
}
has() { [ -n "$(docker volume ls -q -f "name=^gatepass-dedicated_$1\$")" ]; }
