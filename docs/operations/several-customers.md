# Several customers on your own server

GatePass as a service for many customers, on one virtual machine with Ubuntu that the internet can reach. It is the
[dedicated installation](dedicated.md) with more than one organization on it. Each customer has other people, visitors,
settings and a plan, and the database keeps them apart ([ADR-0002](../decisions/ADR-0002-tenant-isolation.md)).

**CI installs this, adds a second customer, and brings both back from a backup, for every pull request. No real customer
uses it yet.**

## Is this server enough?

4 processors and 8 GB are the least, and enough to begin. The programs are quick; the malware scanner takes about 2 GB,
and building an update takes memory too, so give the server 4 GB of swap (below). Add memory before customers fill it.

Everything is on one machine. If it stops, all customers wait, and their gates use [paper](emergency.md). When that is no
longer acceptable, move to the setup in [deployment.md](deployment.md) with two of everything.

## 1. Before you begin

- **A domain name.** Any name you own. The first name below is for you, the others for everybody. Create five DNS records of
  type A that lead to the public address of the server:

  | Name, for example | For |
  | --- | --- |
  | `admin.gatepass.example` | Administration |
  | `reception.gatepass.example` | Reception and the gate |
  | `visit.gatepass.example` | Visitors. Each customer has a page of its own there, such as `/acme` |
  | `files.gatepass.example` | Photographs and documents |
  | `api.gatepass.example` | The phone apps |

  All customers share these names. People say at the sign-in which organization they belong to.
- **A mail service** that sends for this domain, with TLS on port 587. Many hosting companies block port 25, which is not
  needed. Set up SPF and DKIM as the service says, or invitations land in spam.
- **A place for backups on another machine**, such as a bucket with a key of its own.

## 2. Prepare Ubuntu

```sh
sudo apt update && sudo apt upgrade -y
sudo apt install -y docker.io docker-compose-v2 docker-buildx git openssl
sudo fallocate -l 4G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile
echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab
```

Open the ports 80 and 443 to everybody and SSH only to yourself, **in the firewall of your hosting company**. Docker goes
past the firewall of Ubuntu (`ufw`), so that one alone does not protect. GatePass itself opens no other port to the
outside. Sign in to the server with a key and not with a password.

The disk should be encrypted. Many hosting companies do that in the settings of the disk; it cannot be added later without
moving the data.

## 3. Install

```sh
sudo git clone https://github.com/pradiptac/smartgate.git /opt/gatepass
sudo mkdir -m 700 /etc/gatepass
sudo cp /opt/gatepass/deploy/dedicated/settings.env.example /etc/gatepass/settings.env
sudo nano /etc/gatepass/settings.env
sudo /opt/gatepass/deploy/dedicated/install.sh /etc/gatepass
```

If the repository becomes private, the server also needs a deploy key of GitHub that may only read.

In the settings, the organization is **your own company**. It has no limits and is a good place to try everything before a
customer does. `GATEPASS_TLS` is your email address; the server then gets its certificates by itself, as soon as the
five names lead to it.

**Copy `/etc/gatepass/secrets.env` to a safe place away from the server.** Without it no backup can be read.

## 4. Decide your plans

```sh
sudo cp /opt/gatepass/backend/cmd/provision/plans.example.json /etc/gatepass/plans.json
sudo nano /etc/gatepass/plans.json
sudo /opt/gatepass/deploy/dedicated/customer.sh /etc/gatepass plans /etc/gatepass/plans.json
```

The numbers in the example are invented. `null` means no limit. Run it again after a change; it counts for everybody with that
plan at once.

## 5. Add a customer

```sh
cd /opt/gatepass/deploy/dedicated
sudo ./customer.sh /etc/gatepass add -slug=acme -name="Acme Tools" \
  -admin-name="Meera Rao" -admin-email=meera@acme.example -plan=business -trial-days=30
```

Their administrator gets an invitation by email, and chooses the password and two-step verification. `acme` is the
organization ID: people enter it when they sign in, and visitors book at `https://visit.gatepass.example/acme`. It cannot be
changed later.

Then the customer adds the location, employees, gates and a privacy notice in the administration.

| Later | Command, after `sudo ./customer.sh /etc/gatepass` |
| --- | --- |
| They have paid until a day | `subscription -slug=acme -status=active -until=2027-12-31` |
| Another plan | `subscription -slug=acme -plan=enterprise` |
| An exception for one customer | `subscription -slug=acme -set=max_gates=12` |
| A bill is overdue | `subscription -slug=acme -status=past_due` |
| Everybody, with plan, last day and use | `list` |

After the last day there are 14 days of grace. Then nothing new can be booked or added, but people with a pass still come in and
leave ([ADR-0015](../decisions/ADR-0015-subscriptions-and-dedicated.md)). Nothing is ever deleted by itself.

## 6. Before the first real customer

- Fill in `GATEPASS_BACKUP_TO` and `GATEPASS_ALERTS_TO` in the settings and run `install.sh` again. Then
  [try a restore](backup-recovery.md) on another machine.
- Go through the [release checklist](release.md) and the [known limitations](../product/known-limitations.md). A penetration test
  and a legal review are still open. You hold the personal data of your customers' visitors, so you also need a contract with each
  customer about that.

## Update

```sh
cd /opt/gatepass && sudo git pull
sudo deploy/dedicated/install.sh /etc/gatepass
```

It updates all customers at once. The database is saved first, and people cannot sign in for some seconds.

## Limits

- Backups hold all customers together. One customer alone cannot be put back to yesterday.
- Prices, payments and invoices are not in GatePass. You write the bill, and enter the day until which it is paid.
- Customers are added with a command. There is no page for that, and customers cannot sign up by themselves.
- Mail for all customers comes from the same address, and phone numbers without a country code count as those of one country.
