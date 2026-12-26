#!/bin/sh
# Writes the settings of Alertmanager from the environment and starts it.
set -eu
umask 077
quoted() { printf "'%s'" "$(printf %s "$1" | sed "s/'/''/g")"; }
printf %s "$GATEPASS_SMTP_PASSWORD" > /tmp/password
{
  echo "global:"
  echo "  smtp_smarthost: $(quoted "$GATEPASS_SMTP_ADDRESS")"
  echo "  smtp_from: $(quoted "$GATEPASS_SMTP_FROM")"
  if [ -n "$GATEPASS_SMTP_USERNAME" ]; then
    echo "  smtp_auth_username: $(quoted "$GATEPASS_SMTP_USERNAME")"
    echo "  smtp_auth_password_file: /tmp/password"
  fi
  echo "route:"
  echo "  receiver: people"
  echo "  group_by: [alertname]"
  echo "  repeat_interval: 1d"
  echo "  routes: [{ receiver: people, matchers: ['severity = page'], group_wait: 10s, repeat_interval: 4h }]"
  echo "receivers:"
  echo "  - name: people"
  echo "    email_configs: [{ to: $(quoted "$GATEPASS_ALERTS_TO"), send_resolved: true }]"
} > /tmp/alertmanager.yaml
exec /bin/alertmanager --config.file=/tmp/alertmanager.yaml --storage.path=/alertmanager --cluster.listen-address= "$@"
