# User acceptance test

With people who will use it, on staging with invented people, at a real gate. Each line needs a person, a device and a
result. Automatic tests cover the logic already; look here for what is unclear, slow or awkward.

Preparation: one organization with two locations, a gate each, two hosts, a receptionist, two guards, a supervisor, an
administrator. A phone for every guard and one host. A real printer.

| # | Who | Does | Expected | Result |
| --- | --- | --- | --- | --- |
| 1 | Administrator | Opens the invitation, sets a password and two-step verification | Signed in | |
| 2 | Administrator | Adds a location, a gate, a department; imports ten employees | They appear; errors in the file are explained | |
| 3 | Administrator | Invites a host, a receptionist, a guard and a supervisor | Each gets a message and sees only their part | |
| 4 | Visitor | Books on their own phone with a mobile number | Code arrives, request sent (needs an SMS provider) | |
| 5 | Visitor | Books with an email address, takes a photo of an ID | Request sent, status page opens | |
| 6 | Host | Gets the message, approves in the app | Visitor is told | |
| 7 | Host | Declines another, with a reason; moves a third | Visitor sees the reason, and the new time | |
| 8 | Reception | Compares the ID and verifies it; rejects a bad picture | Pass appears; the visitor can send a new picture | |
| 9 | Visitor | Opens the pass, adds it to the home screen, dims the screen | Code is still read at the gate | |
| 10 | Guard | Registers the phone; the supervisor approves it | Scanning works at this gate only | |
| 11 | Guard | Scans in sunlight, at night, a printed card, a cracked screen | Read within two seconds, face matches | |
| 12 | Guard | Scans the same pass again, and one for another location | Refused, and the reason is clear | |
| 13 | Guard | Scans the exit | The visit is completed | |
| 14 | Reception | Registers somebody without a booking, and a group of three | Everybody gets a pass of their own | |
| 15 | Reception | Registers a visitor without email, one without mobile, one without both | Works as the rules of the organization say | |
| 16 | Reception | Prints a card | Fits the holder, the code is read | |
| 17 | Administrator | Blocks a visitor, who then tries to book and to come in | Refused at both, without saying why | |
| 18 | Reception | Withdraws a pass; the visitor comes to the gate | Refused | |
| 19 | Guard | Switches off the network, scans, switches it on | Says that nothing was recorded; works again | |
| 20 | Supervisor | Lets somebody in whose phone is broken, with a reason | Shown in the history with the name | |
| 21 | Supervisor | **Evacuation drill**: sends an alert, opens and prints the register | Everybody is told; the list matches who is there | |
| 22 | All | The same with GatePass switched off | The paper procedure works ([emergency.md](../operations/emergency.md)) | |
| 23 | HR | Deactivates a host who has visits ahead | They cannot sign in; an administrator can answer open requests | |
| 24 | Administrator | Reads a report, exports it, opens it in Excel | Numbers match the day | |
| 25 | Administrator | Deletes a visitor's details on request | Gone from the register; past visits say "Deleted visitor" | |
| 26 | Somebody with a screen reader | Books a visit and opens the pass | Possible without help | |
| 27 | Somebody aged 60 or more, without instructions | Books a visit | Possible without help | |
| 28 | Visitor, guard | Two people who read Hindi and not English book a visit and work a gate for an hour | They need no help; odd words are written down | |

Accepted by, date, open points:
