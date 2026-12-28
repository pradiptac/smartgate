# Dedicated installation

One customer on one server, with everything on it. For more than one: [several-customers.md](several-customers.md). The reasons are in
[ADR-0015](../decisions/ADR-0015-subscriptions-and-dedicated.md).

**CI installs, updates, deletes and restores this for every pull request. No customer runs it yet.**

## What it needs

- Linux with Docker Engine and Compose, 4 CPUs, 8 GB of memory, and an encrypted disk with room for
  documents. The malware scanner alone takes about 2 GB of memory.
- Ports 80 and 443 open for those who use it.
- Five names that lead to the server: administration, reception, visitors, files, and the API for
  the mobile apps.
- A mail server with TLS. There is no SMS provider yet.
- A place on another machine for backups, and an email address for alerts.
- A way out to the internet for the mail server, virus signatures, and push messages and
  [company accounts](deployment.md#company-accounts) if used.

## Install

```sh
git clone <repository> /opt/gatepass
mkdir -m 700 /etc/gatepass
cp /opt/gatepass/deploy/dedicated/settings.env.example /etc/gatepass/settings.env
# Fill it in. Then:
/opt/gatepass/deploy/dedicated/install.sh /etc/gatepass
```

The script builds the programs, makes the secrets, applies the migrations, creates one database login
for each program, and creates the organization. The administrator gets an invitation by
email.

**Copy `/etc/gatepass/secrets.env` to a safe place away from the server and its backups.** Without
it, backups cannot be read, contacts of visitors neither, and visitors cannot be found by their number. The script refuses to make
new secrets when there is data.

With `GATEPASS_TLS=internal` the server signs its own certificates. Every computer and phone then
has to trust its root certificate, which is in the volume `gatepass-dedicated_certificates` under
`caddy/pki/authorities/local/root.crt`.

## Update, or change a setting

```sh
cd /opt/gatepass && git fetch && git checkout <version>
deploy/dedicated/install.sh /etc/gatepass
```

It keeps all data and secrets, and saves the database to `/etc/gatepass/before-update` first. The last
three of these copies stay. They hold personal data and are no backup, because they are on the same
disk. People cannot sign in for some seconds while the programs restart.

## Backups and alerts

Both are off until you fill in `GATEPASS_BACKUP_TO` and `GATEPASS_ALERTS_TO`, and the installer warns about it. See
[backup-recovery.md](backup-recovery.md), also for coming back on a new server, and [monitoring.md](monitoring.md).

## Look after it

```sh
docker compose -p gatepass-dedicated ps
docker compose -p gatepass-dedicated logs --since 1h api worker
```

The volumes `gatepass-dedicated_postgres` and `gatepass-dedicated_files` hold the data.
`docker compose down -v` deletes them.

## Limits

- One server: when it is down, use the paper register ([emergency.md](emergency.md)).
- The programs share one key for the file storage, which holds nothing but this bucket.
