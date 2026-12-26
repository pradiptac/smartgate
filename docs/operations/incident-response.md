# Incident response

For anything that may have exposed, changed or lost data, or that stops gates. Fill in the names before
the first customer; an empty table is an open risk.

| Role | Does | Who | Reach |
| --- | --- | --- | --- |
| Lead | Decides, keeps the times | | |
| Technical | Stops it, finds out | | |
| Contact | Customers, authorities, press | | |
| Legal | What has to be reported, to whom, by when | | |

## Always

1. **People first.** If gates or alerts are affected, tell reception and security to use paper ([emergency.md](emergency.md)).
2. Open a record: what, when, who noticed. Write down every step with its time.
3. **Keep traces before you change anything**: copy logs and a backup to a place that nobody else can change.
4. Stop it, with the table below.
5. Find out what was reached: the audit log says who opened which document, exported what, and signed in from where.
6. Tell customers what is known, what is not, and what they should do. Legal decides about authorities.
   Periods can be short, some only hours, so call them at once.
7. Repair, watch for a week, and write down what would have prevented it.

## First steps

| What happened | Stop it |
| --- | --- |
| Somebody else uses an account | People: suspend or sign out the account, reset two-step verification. That ends its sessions at once |
| A phone at the gate is lost | Devices: revoke it. Its session ends at once |
| A pass or link is in the wrong hands | Reception: withdraw or replace the pass, or cancel the visit |
| All records were taken out by a stolen account | Suspend the account. The audit log names the export and the download |
| An app version has a hole | Release the repaired version, then set `GATEPASS_MINIMUM_APPS` and restart the API |
| A signing key leaked (`GATEPASS_JWT_KEYS`) | Replace it and remove the old one at once. Apps renew their sessions by themselves |
| The database was copied | Contacts are encrypted and tokens are hashed. Names, visits and comments are readable: treat them as exposed |
| Database **and** `GATEPASS_LOOKUP_KEY` or `GATEPASS_ENCRYPTION_KEYS` | Contacts, links and codes of passes are exposed as well. Change the keys. Withdraw all passes that are still good |
| A database or storage password leaked | Change it at the service and in the settings, restart. For a dedicated server: edit `secrets.env`, change `postgres` with `ALTER ROLE`, run `install.sh` |
| The server was broken into | Cut it off the network and keep the disk. New server, new secrets, restore a backup from before |
| Data of one customer was seen by another | Turn the API off if the way is not known. This is the worst case: `isolation_test.go` and `sweep_test.go` must first show it, then pass |
| A known fault in a library | CI names it every Monday. Update, release. If it can be reached from outside, treat it as an incident |

Changing `GATEPASS_LOOKUP_KEY` breaks links in messages that were sent, and visitors are no longer found by
their number. Nothing re-encrypts contacts with a new key yet.

## Support access

Nobody at the provider can see visitor data through GatePass: the login for operations (`gatepass_platform`)
creates tenants and changes subscriptions, and the database refuses it all records of visitors. If a problem needs a look at
real data:

1. The customer asks for it in writing, says what for, and until when.
2. Best: the customer shares the screen, or creates an account with the smallest role for the time and
   deactivates it afterwards. Everything is then in their audit log.
3. Only if that is not enough: the owner login of the database, used by two people together, with
   every query written into the record. This passes tenant isolation, and the audit log does not see it.
4. Copy nothing. Tell the customer what was looked at.

On a dedicated server the customer decides who may sign in to it. Use personal logins with keys, and remove them
after the work.

## Practise

Once a year, play one through: a lost administrator account is a good start. Check that the numbers above are right.
