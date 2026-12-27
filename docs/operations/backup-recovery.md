# Backup and recovery

| Installation | How | At most lost (RPO) | Back within (RTO) |
| --- | --- | --- | --- |
| Dedicated server | `backup` container, every 6 hours, encrypted, to another place | 6 hours, or `GATEPASS_BACKUP_HOURS` | 4 hours, with a server at hand |
| Shared service | The database provider's continuous backup, and copies of the bucket. **Not set up: no hosting has been chosen** | Target 5 minutes | Target 1 hour |

The dedicated times are targets for our operation, not promises to a customer. A contract names its own, for
each plan. CI restores a small installation for every pull request; a full one takes longer because of its files.

## What is needed to come back

1. The **backup**: database and files.
2. **`secrets.env`**. It has the password of the backup and the keys for contacts and links. Without it a
   backup is of no use.
3. `settings.env`, and the version of the source code that was installed.

Keep 2 and 3 in a password manager or safe, **never next to the backup**: whoever has both can read
everything. Renew the copy when `install.sh` says that it added a secret.

## Dedicated: switch it on

Fill in `GATEPASS_BACKUP_TO` in `settings.env` and run `install.sh` again. The place has to be on another
machine, better in another building. Give it a login that is used for nothing else.

- Everything is encrypted before it leaves the server ([restic](https://restic.net)).
- The program that makes backups reads the database with its own login and can change nothing in it.
- Kept: all of the last 2 days, one a day for 14 days, one a week for 5 weeks. Deleted visitor details
  therefore live on for up to 5 weeks. Tell people who ask for deletion.
- Once a week it reads the last backup back and checks it.

An attacker on the server could delete the backups with the server's login. To prevent it, use a place that
refuses to delete, such as a bucket with object lock or `rest-server --append-only`, set
`GATEPASS_BACKUP_CLEAN_UP=no`, and delete old backups from another machine.

One backup or check runs at a time. One that you start by hand waits for the one that is running.

```sh
docker compose -p gatepass-dedicated exec backup sh /backup.sh list    # what there is
docker compose -p gatepass-dedicated exec backup sh /backup.sh once    # one more now
docker compose -p gatepass-dedicated logs backup
```

## Dedicated: restore

On a new server, install Docker, fetch the same version of the source code, and put `settings.env` and
`secrets.env` into `/etc/gatepass`. Then, on the new or the old server:

```sh
deploy/dedicated/restore.sh /etc/gatepass                      # the last one
deploy/dedicated/restore.sh /etc/gatepass 20270104T060000Z     # one from the list
```

It checks the backup before it deletes anything, then replaces the database and all files and starts
GatePass. Everything entered after the backup is lost.

If the old server was lost during a backup, its lock is still in the place. Restoring ignores it. New backups fail until
the lock is half an hour old, and then go on by themselves. If no other machine uses the place, remove it at once:
`docker compose -p gatepass-dedicated exec backup restic unlock --remove-all`.

Afterwards:

1. Tell reception and security the time of the backup. Passes that were withdrawn after it **work again**,
   and passes that were used after it can be used again. Withdraw them again, or cancel the visits.
2. People who came or left since then are listed wrongly. Compare with the paper forms
   ([emergency.md](emergency.md)); a supervisor records exits.
3. Repeat what was changed since then: people who left the company, blocked visitors, lost phones.
4. Delete visitors again who had asked for it. Keep such requests in a list outside GatePass.
5. If the server was broken into, change all secrets first ([incident-response.md](incident-response.md)).

## Shared service

For whoever sets up hosting. None of this exists yet.

- PostgreSQL with point-in-time recovery for 14 days or more, and a daily copy in another account.
- Turn off versioning of the bucket, or let old versions expire within days: otherwise deleted identity documents
  live on. Copy the bucket to another account with the same expiry.
- Keys in a secret manager, with a copy that the database administrators cannot read.
- One customer's records cannot be put back alone. Restore into a new database, and copy the records by hand.
- A customer can take out their own records at any time under Plan
  ([ADR-0015](../decisions/ADR-0015-subscriptions-and-dedicated.md)).

## Practise

A backup counts only once it has been restored. Every three months, and before the first customer: restore the last backup
on another server, sign in, find a visitor, open a document, scan a pass. Write down how long it took.

| Date | Installation | Backup of | Time needed | By | Problems |
| --- | --- | --- | --- | --- | --- |
| Every push | CI, example customer | Just before | About 2 minutes | Automatic | None |
