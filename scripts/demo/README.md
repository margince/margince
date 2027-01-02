# Rehearse with fictional records

Run `make demo-check` for the offline checks. Set `DEMO_BASE` to a local Git ref to
compare with a different branch. The impact report suggests groups to exercise and
flags shared or unfamiliar areas for manual review. The report cannot detect a
changed buying decision inside an existing feature.

For the guide alone run `make demo-guide` after installing frontend dependencies
and Playwright Chromium. Open `.tmp/demo/en/index.html`, `.tmp/demo/de/index.html`
or `.tmp/demo/vi/index.html`. The static guide has no links to a running app.
Use Python 3.9 or later with time zone data.

## Load a clean local edition

Use a separate worktree with the default local development services. Leave
provider credentials, external mail, calendar and enrichment connections unset.
Use the development composition with offline accounting. Never attach a personal
mailbox. See [the development commands](../../docs/reference/make-targets.md).

```sh
export DEV_SLUG=fictional-demo-de-first
make dev-fresh
make demo-seed
make demo-verify
```

The loader pauses the default lead task rule while it imports lead history.
It restores the rule for new enquiries. If the process stops mid-import, resume
with the same slug so the loader can restore the original setting.

Use a new slug. The fresh start clears that stack’s database and event queue.
Start the editions one at a time. Each copies the compiled app into its own
state directory and runs Vite preview. Restart the edition to pick up UI changes.
Choose en, de or vi in the slug and a new suffix for each clean build. Keep
the worker running for the ledger. The loader uses the local API, records
returned identifiers and refuses an occupied stack without its checkpoint.
The local setup restores the original dates of the fictional inquiries and cancels outstanding status checks for imported history before model activation. It installs local artwork through the company logo store.
The printed directory holds the guide, evidence and verification screenshots.
It survives a normal stop. To restart the same database use the same slug with
`make dev` and `make demo-verify`. Use a new slug for a fresh edition.
Keep these files local. Login sessions and database backups do not belong in Git.

The loader sets the installation's base language to the edition's language before
it writes a record, so shared AI text uses it. Text already stored is not translated.
Load a fresh stack to change the language.

The Vietnamese edition has Vietnamese names, business-type-first company names and
amounts in VND, with VND as the base currency. The German and English editions use
EUR. Its company names are invented. Check them against the business registry
before you present them outside your team.

The administrator has four deals and six leads. Today in the Worklist shows
two overdue tasks and seven due today. Another four fall on later dates.

Sign in with the normal development password as `seat0@lattice.example` to
inspect the quiet proposal and its two contacts. Open the card and transcript
in the guide. The third contact stays absent until the exercise. Use
`seat10@lattice.example` to inspect the two forecast deals and the offer.
Open the printed guide in Chromium. Its Home link and records use a separate
localhost name per language, so switching languages keeps each sign-in.
Use separate browser profiles for two sellers or stacks in the same language.
Each story title opens its lead or deal. For an activity, the link opens
the linked lead, deal or contact where you can inspect its history.
The last seat starts at setup.

A clean build uses the edition's local date. German uses Berlin. English and
Vietnamese use Ho Chi Minh City. A resumed load requires the same generator version, local date
and administrator identity. On a failed write, check the last record before
retrying. A server can commit a write even when the connection drops before
the checkpoint. For an ambiguous write, start a new stack. Stop a finished
stack with `make dev-stop` under the same slug.

## Reading the evidence

The guide distinguishes the input record and the expected outcome. An ID opens
a starting point. Some exercises require further actions, permissions, policy
or an integration. Only the checks in `verified.json` were exercised by the
browser run. Additional tasks created by product automation are excluded from
the imported task count. Accounting includes credit notes.

The seed contains no Home recommendations. The browser checks the source
records without requesting a review. For a sales rehearsal, first finish the
offline load. Set the Gemini key in the local environment, restart the same
stack with `make dev` and check that the app reports a configured provider.
Sign in to each presenter account and request its review from Home. This step
uses the normal model budget. The search index has no content from the offline load.
Before a demo, run `make demo-verify` again. It rebuilds the index and waits until that
is done, for up to 30 minutes, so the banner asking for it is gone. You can also rebuild
from Settings and wait there. Only the rebuild needs an embeddings model. The verify run
also checks that all three presenters have personal reviews. A missing review fails this live check.
The first action depends on the model and on the activity history.

A converted lead keeps the same identity. Its messages move to the new
contact. Cold outreach has no invented buyer response. The older imports
intentionally have no correspondence so a presenter can show reactivation.

Imported activity history alone
does not exercise mailbox capture, prediction quality, calendar delivery or
an assistant client. Test those separately before presenting them. Do not
describe an expected result as a live model decision.

Add each example to `checks.txt` with its ID, starting record key and three
translations separated by vertical bars. Extend the inputs, expected outcomes
and tests in the same change. Keep new identities synthetic, use reserved
addresses and derive all dates from the edition day. Never use copied mail.
