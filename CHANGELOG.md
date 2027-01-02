# Changelog

What changed in each release, newest first. The website and the notes on each GitHub release are made from this file.

Versions follow [Semantic Versioning](https://semver.org). Within version 1:
- **The last number** is for fixes.
- **The middle number** is for new features, and for any change to a rule. A changed rule can change an answer, so each one is listed under Rules.
- **The first number** changes only when a command, a report field, an HTTP call or a name in the Go library is removed or works differently.

## Unreleased

### Rules
- The vaccine list, states and local government areas now come from Nigeria Core 0.1.0. Only one entry is new: the day a mosquito net was given (`IMMZ.Z.DE30`). It was rejected as an unknown vaccine. It is now accepted, with no lot number or expiry date asked for.
- An expired vaccine or medicine is now rejected when the day it was given shows only a month or a year, if all of that time is after the expiry date (`NG-VAX-002`, `NG-MED-002`). It was accepted.
- Someone turning 120 today is no longer flagged as over 120 (`NG-DATE-002`). Thanks to @aayushprsingh.

### Added
- [Insights](https://harmattan-fhir.github.io/harmattan/insights), a page of articles on the website. The first says what is built, what is tested and what comes next. Anyone can [propose an article](https://github.com/harmattan-fhir/harmattan/blob/main/CONTRIBUTING.md#write-an-article).

### Changed
- Invented patients, the exercises, the demo clinic and records made from a spreadsheet now follow Nigeria Core, the national guide that covers immunisation. They followed the older NPHCDA immunisation guide 0.9.0. A record that names the older guide is still checked against it.
- The first steps in the README, on the website and in the guides download Harmattan with one command. There is nothing to build.
- The installers and `harmattan update` show the download as it arrives: dust settles into the Harmattan logo, with how much has come and how long is left. A script, a small window or `NO_COLOR` gets plain lines.
- `harmattan`, `serve`, `demo` and the practice server open with the logo in a terminal. The container's log starts with it too, as plain text. The log of `harmattan live` is the same as before.

### Fixed
- A vial whose label prints only a month and a year, such as `Dec-26`, now keeps that month and year and no day. Excel stores the first of that month behind the label, so a dose given later in the month was rejected as expired (`NG-VAX-002`).
- The five area names that two states share, such as `Surulere`, stay in `district` when the state does not have that area, so `Kano` with `Surulere` is rejected as a place that is not in that state (`NG-PLACE-003`); other areas in the wrong state were already rejected. It was dropped into the free text, where no rule looked. An area named with no state still goes there, since the name alone does not say which state's area it is.
- A table with a patient or vaccine heading that Harmattan cannot read now stops a folder check instead of being left out. Date-format, sex and NIN details in brackets are ignored; other parenthetical text stays distinct, and vaccine dose numbers remain meaningful.
- Files from two clinics that both have a `Patient/1` no longer mix up their children. A right dose could be rejected, and a dose dated before birth could be let through.
- A patient summary inside a search result is no longer accepted without the Nigerian rules having read it. It is now "not checked".
- A copy made with `go install` shows the release it came from, such as 1.1.0. It showed 1.1.0-dev, and `harmattan update` refused to update it.
- Closing the window during an install no longer leaves a hidden folder behind.

## 1.1.0 - 2026-12-30

### Rules
- Care for a patient with no name, one name or no ID is as usable as the patient's own record. A blood test, prescription or claim that named Nigeria Core was rejected for such a patient, and so was a vaccine dose when the patient's record named their clinic.
- A vaccine row that says one dose in the name and another beside it, such as OPV 1 and dose 2, is no longer read as the first. It is rejected until the row says which was given.

### Changed
- The website is at [harmattan-fhir.github.io/harmattan](https://harmattan-fhir.github.io/harmattan/), and the installers come from there.
- `harmattan test` and `harmattan simulate` connect directly, without a proxy, when they sign in to a system over plain http. If your system is behind a proxy, give its https address.
- The README, the website and every guide are written in plain English, so that people who are not technical can follow them. Each page opens with what it is and who it is for, and [What is Harmattan?](https://harmattan-fhir.github.io/harmattan/docs/what-is-harmattan) explains the words we use.

### Fixed
- Two registers checked together no longer share patients. A child in one could be judged by the birth date of a child in the other.
- When a link is rejected because the patient doesn't meet a guide, the answer names the part of the patient to look at.
- Removing Harmattan also removes the copy an update kept and the usage counts.
- Every page starts in light colours. The button at the top changes to dark, or to the same as your device, and other open pages follow.
- An answer in the checker fades as soon as the record changes, until you check again. **Tidy up** checks the record again, and keeps every digit and repeated field.
- The practice exchange keeps the fault you choose until you switch it off, and has a traffic log whose lines open to show what happened. A new request no longer loses your click.
- The practice exchange's log names medicines, claims, referrals and other common records, and shows which were flagged.
- Excel files with a cell or row number twice are refused, and FHIR XML with an attribute FHIR does not have is refused instead of read without it.
- **Tidy up** leaves broken JSON as it was. It could close a gap inside a number and so change it.
- **Disagree with this answer?**, under each answer in the checker, writes a report and leads to the GitHub form to post it on. `harmattan wrong` prints the same link.
- A file that can't be read no longer clears the record you had in the checker, and a record that holds another keeps all its marked lines.
- Links for reporting something open the right GitHub form, and error messages say what to do next.
- Removing Harmattan leaves another program of the same name alone.
- The checker page no longer scrolls past its end, and tables in the documentation no longer push a phone's screen sideways.
- `harmattan check --github` shows a file it could not read on the run itself. GitHub said only that a command failed.

### Added
- **Team**, on a shared install, shows managers who did what, the most common problems and who may sign in. They can filter it and download it for a spreadsheet. The checker says who is signed in and what the team's server keeps.
- `--wait 2m` for `harmattan test` and `harmattan simulate` gives a system that is still starting time to answer. The GitHub and GitLab files use it.
- `harmattan demo` opens a [demo clinic](https://harmattan-fhir.github.io/harmattan/docs/demo-clinic) that uses Harmattan the way real software would. It plays 28 scenarios, all 46 situations and invented patients, and `--check` says whether each went as expected. The installer offers to open it, and the checker links to it. **Play** runs an ordinary day at the clinic, so you can watch records reach the exchange, until you pause it.
- The checker opens on your own data. Every record in a file gets its own answer, and choosing one shows only its problems. Examples are beside it.
- The practice exchange takes records from the demo clinic and from your own app. Each has its own traffic log, notes and sign-in help.
- `harmattan demo --in-front-of <address> --test-system` sends the clinic's patients on to a test server of yours.
- Search and Ask AI in the checker. Ask AI opens beside your record, so you do not lose it.
- The checker and `harmattan check` read FHIR XML, and patient and vaccine registers in CSV or Excel. Problems point to the line or row, and any column that could not be read is named. See [file types](https://harmattan-fhir.github.io/harmattan/docs/files).
- `POST /api/read` turns those files into FHIR JSON.
- Copy buttons for the record and the answer in the checker.

## 1.0.0 - 2026-12-29

The first version. It was not published, so 1.1.0 is the first one you can install.

### Rules
- Records are checked against FHIR R4 and 42 Nigerian rules for patients, places, vaccines, medicines, insurance, diagnoses and lab results.
- Nigeria Core 0.1.0, of 20 December 2026, is built in and works offline. It covers 45 kinds of record, from referrals and laboratory results to claims and devices.
- Unnamed newborns, single names and patients with no ID are flagged and never refused.
- 46 invented situations show every rule at work, and each rule has its own page with its source.
- Programmes and states can add rules of their own as data. A rules ID lets anyone repeat a result with exactly the same rules.

### Checking
- The checker marks the exact line that caused each answer, with the reason and the fix.
- `harmattan check` reads files and folders, warns when a record looks like a real patient's, and writes reports for people and pipelines.
- `harmattan compare` shows what changed between two saved reports, and `harmattan guides` between two versions of a FHIR guide.
- `harmattan ready` compares saved reports with 24 things Nigeria asks of health software. It shows what is proved, what failed, what to do next and what is coming. It gives no score and no certificate.
- `harmattan check --known` fails a build only on new problems, and still counts the old ones.
- Reports never repeat what a record says, and that includes field names a sender made up. Those are found by their line.
- Files built to use up memory are refused before they are read.
- `harmattan wrong` writes up a rule that looks wrong, with an invented example.

### Testing systems
- `harmattan test` tries a FHIR test server with invented patients.
- `harmattan simulate` plays nine clinic situations: power cuts, repeated uploads and late offline edits.
- `harmattan practice` is a mock national exchange with seven faults and sign-in. Only software on your machine or private network can reach it.
- `harmattan receive` tests software that only sends records.
- `harmattan live` checks records passing between two systems, and keeps none of them.

### Connecting
- Ready files for GitHub, GitLab and Jenkins.
- A local MCP server with six tools for AI agents.
- An HTTP service described in OpenAPI 3.1, and a library for Go programs.

### Installing and updating
- One-line installers for Linux, macOS and Windows, which check what they download and also work offline.
- One page for a team, with sign-in, roles, history and backup, on a Linux server, Docker Compose, Kubernetes, Render or Google Cloud Run.
- The Kubernetes file and the Linux services block outgoing traffic.
- `harmattan doctor` finds install problems and repairs what it safely can.
- `harmattan update` moves to a newer release and `harmattan update --back` returns to the one before. It looks only when you ask.

### Learning
- Eight exercises with answers, and documentation with search and examples you can run.
