<!-- prose:plain -->
# Storage, secrets and the license

Where attachment bytes, sealed credentials, custom-field columns and the license token come from,
and what each program does when one is missing.

## Object storage (api, worker): attachments and company logos

Set by env only, and shared by both roles; secrets never show on the command line, because any user
on the machine can read argv. There are two providers: an `S3`-compatible service
(`MARGINCE_BLOBSTORE_ENDPOINT`) or a local folder (`MARGINCE_BLOBSTORE_PATH`). Leave both unset, and
the `/attachments` endpoints answer 501. Set one of them to turn the endpoints on. With both set,
the endpoint wins, because it may already hold objects this installation wrote. To pick an empty
local folder in its place would make the attachments that are already there go missing.

- **The path provider** is for an installation with local storage and no object storage service.
  That is a deployment on one machine.
- Attachments, company logos and CSV import bodies all go through the same `Store` seam, so all of
  them work on both providers.
- The path provider is not a store shared by many machines. It keeps no copies, no versions and no
  signed URLs, and it holds bytes only for the machine it runs on. More than one api replica needs
  the endpoint provider, because two machines cannot share a folder they do not both mount.
- **Company logos** use the same store. With no store set up, the logo lane returns before it gets
  anything. So no logo object is written, and `GET /companies/{id}/logo` answers 404; every
  company shows its fixed letter mark. The 501 on that route is more narrow: a record that names an
  object on a deployment whose store no longer exists.
- Attachment rows may exist (uploaded while a store was set up) when the process that erases has no
  store. Then an Article 17 erase **fails and changes nothing**, and does not leave the bytes
  behind. It can be run again until a store is set up.
- The bucket is created on first connect, and the store waits for a backend that is still starting,
  with a limited retry.
- `MARGINCE_BLOBSTORE_REGION` is required when an endpoint is set, and has no default, because it
  decides where a bucket that holds attachments is created. For MinIO any value works. A missing
  endpoint, bucket and region are reported in one error.
- `MARGINCE_BLOBSTORE_USE_SSL` is read by `strconv.ParseBool`: `1`, `t`, `T`, `true`, `TRUE`,
  `True`, and the same forms of false. Any other value stops the boot, and is never read as off.
- The path provider creates the folder owner-only (`0700`). Bytes land under `<path>/blob/<key>`
  and their content type under `<path>/meta/<key>`. Each is written to a short-lived file and then
  renamed, so a stopped write never leaves a cut-off attachment a row still points at.


## Secret vault (api, worker): connector credentials

Set by env only, and shared by both roles. The root key never shows in any log or error, or on the
command line, where any user on the machine can read argv.

- A connector credential is sealed with `AES-256-GCM` under this key, and stored as ciphertext in
  the `vault_secret` table. The `connector_connection` row carries only a `credential_ref` that
  tells nothing and is scoped to the workspace, never the credential bytes.
- A credential no row names any more waits in `vault_secret_retired` until the vault confirms its
  delete. The hourly `channel_credential_reap` job retries each waiting delete.
- Leave `MARGINCE_KEYVAULT_ROOT_KEY` unset on an installation that has sealed nothing, and there is
  no vault. Then the connect path of every connector refuses with a clear error, and does not store
  a credential in plain text. Gmail, gcal, graph and IMAP all connect through the same operation,
  which seals to the vault.
- Set it, and the api gets the `/readyz` keyvault probe and the path through the vault. At boot the
  worker also moves any old `auth` bytea rows into the vault; to run that twice does no harm.
- `MARGINCE_KEYVAULT_ROOT_KEY` is 32 bytes in standard base64; `openssl rand -base64 32` makes one.
- A key that is set but is not 32 bytes (once read as base64) is a boot error. So is an unset key on
  an installation that already holds sealed ciphertext. A new deployment that dropped the variable
  is refused, not run in a weaker mode (see below).

### Keys derived from the root key

Three more keys are derived from the root key with `HKDF-SHA256`, each under its own label. None is
stored anywhere, and none needs a setting of its own.

- **The erasure list key.** The erasure list, the address hashes the `anonymize` action keeps, and
  the address hash of a failed login are each an HMAC under it. Each row records the key's id
  (`key_id`, `address_key_id`, `anonymized_address_key_id`, `email_key_id`).
- **The preference link key.** A preference link names its row and carries an HMAC under it, so
  the database holds no link that works.
- **The return link key.** The link an erased subject confirms to be stored again carries the
  request and an HMAC under it. Without a root key, no such link is mailed or accepted.

The data task `core/1794125373_keyed_privacy_identifiers` moves rows written before the key to the
keyed form, and hashes the preference links stored before it. Until it reaches a row, the row's
older form still matches, so no erased address is let back in and no mailed link stops working.

What this means for the root key:

- **Without a root key**, the hashes have no key and preference links are stored as they are sent.
  Set the root key, and they get one. The data task then re-keys the rows it has not finished, and
  the rows a finished task left are still matched in their older form.
- **A different or missing root key** on an installation that holds keyed rows **refuses to boot**,
  in the api, the worker and `margince-migrate data-tasks`. Under another key every keyed row would
  match nothing, and an erased address would be stored again. Signed preference links stop opening
  too.
- **A new root key** also changes the derived keys. No run re-hashes the rows yet; the recorded key
  ids are there so one can re-hash each row under the new key. Do not change the root key on an
  installation that holds keyed rows.
- **A lost root key** cannot be restored from the data, and the erasure list cannot be rebuilt without it. Back
  it up as the [backup page](../how-to/back-up-an-installation.md) says.


### The vault may hold copies of the two deployment credentials

The deployment declares the **outbound relay password** (`email.smtp.password`) and the **license
token** (`license.token`). Margince reads each where it is declared, and never seals a declared
value into the vault.

An earlier release sealed each declared value into the vault, and recorded where. Such a copy stays.
While the deployment declares the credential, the declaration wins and the copy is not read. Once
nothing declares it, the copy is the answer. So an installation that removed its declaration
after that release keeps starting.

**Delete the declaration and its source together.** Say you drop the variable, or remove the file,
while the `license:` block or the `password:` line is still in `margince.yaml`. Then the boot fails
while it loads its settings, before Margince looks at the vault. A `${file:…}` that no longer
exists cannot be read. A `${env:…}` that is unset is a named source that gave nothing, which is an
error.

**Remove the relay password with `${none}`.** To delete the `password:` line does not switch the
installation to a relay with no password: a sealed copy keeps answering. Write the line as
`password: ${none}` instead. That is the case for a relay that takes no credential, and for a relay
password that is no longer secret. On the next boot, the api and the worker each do three things:

- They delete the sealed copy from the vault, and then the record of where it was. This happens
  even when `email.enabled` is false.
- With mail on, they send with no login, even if `username:` is still set.
- They log this line once, on the boot that removed it:

```
removed a sealed deployment credential on this boot; the deployment declares it absent
  credential_name="the outbound-mail password" declared_at=email.smtp.password
```

Keep `${none}` in the file for as long as the relay takes no password. A later boot that finds
nothing sealed does nothing and logs nothing. If the delete fails, the boot logs an error, sends
without a password anyway, and tries again on the next boot.

`${none}` is not a password. Each secret field refuses a literal value, so it cannot be one.
`email.smtp.password` is the only field that takes it, in `margince.yaml` or as the value of
`MARGINCE_SMTP_PASSWORD`. `license.token` and `bootstrap_admin.password` refuse it at boot,
and so does `email.smtp.password` next to `password_file`. A `${env:…}` or `${file:…}` reference
whose target holds the text `${none}` is refused as well. A removal is always written where the
setting is declared.

This does not matter for the license. An installation that removes its license has stopped paying,
and production use after the first trial needs a license.

**A declaration does not replace the copy.** No part of the product changes either credential, and
no role Margince ships with holds the grant to write one. A declaration that differs from the copy
wins, and the copy is left in place. To remove it would let one bad boot, with an old variable or a
broken pipeline, delete for good a credential nobody picked to replace.

**A vault that cannot be opened says so**, in two places. There are two ways it can fail, and each
needs its own words.

*The root key is missing.* An installation that holds sealed ciphertext with
`MARGINCE_KEYVAULT_ROOT_KEY` unset **refuses to boot**, and names the variable. Margince checks this
once, where it builds the vault, not in each reader. The loss covers every credential the
installation holds at once, connector tokens included. An installation that has sealed nothing has
no problem, and starts with no vault. Nobody can get the key back from the ciphertext, or from us:
restore the one this installation sealed with.

*The root key is wrong.* A sealed reference that will not open stops the boot, and names the vault
and the root key. It does not report an installation that has a license as having none, which would
call someone out about another problem.

One result for the **worker**: its license check runs after its database pool, because a sealed
token lives in a table. It still runs before the worker does any work. So an operator error never
leaves a worker running on a license the api refuses to boot on.

## Custom-field schema pool (api) — runtime DDL

`--schema-dsn`/`MARGINCE_SCHEMA_DSN` is the owner-role DSN, for the api only, behind
`createCustomField` and `updateCustomFieldOptions`. It is the one chokepoint of the customfields
engine for an `ALTER TABLE` at runtime.

- Unset, both operations answer `501` (`ErrSchemaChangesUnavailable`), and do not touch a pool that
  was never opened. `renameCustomField`, `retireCustomField`, and `listCustomFields` need no schema
  pool, and always work.
- Set, the api opens a second pgxpool with `pool_max_conns=3`, unless the DSN already sets
  `pool_max_conns` itself. That follows the rule of `database.NewPool`: the DSN wins over the
  default. The app pool has `MaxConns=16` by default.
- Each schema change waits in line behind an advisory lock for one transaction, keyed on the target
  table. So this pool never runs more than one `ALTER` against the same table at a time. `ALTER`
  statements against separate tables do not wait for each other.
- The transaction runs the DDL and the catalog and audit write as the owner role. So the credential
  this DSN names must be the same owner role `cmd/migrate` uses. It does not need to be a member of
  `margince_app`: the transaction never switches role.
- When it is set up, the api also gets the `customfields-schema-pool` probe on `/readyz`.

### Turning on custom fields on an installation

`make dev` gives the owner DSN of the stack it picked to the schema pool of the API. In a linked
worktree, that DSN has the separate database name. The normal API pool still uses the app role; the
schema credential does not go to the worker or the frontend. Set up the dev database through
`OWNER_DSN`/`APP_DSN`, or their environment fallbacks, and do not set the schema database yourself.

The container API entrypoint sets `MARGINCE_SCHEMA_DSN` to `MARGINCE_OWNER_DSN` by default. An API
started by hand skips both launchers, and must set `MARGINCE_SCHEMA_DSN` itself. Use the owner role
for the same database as the app connection. The setting, with notes, is in
[`.env.example`](../../.env.example).

Adding a field may report
`operation custom-field schema changes is specified but not yet implemented`. That means the API was
started without this pool. Set it up and start the API again; you do not need to empty the database
or pick a new field name. The start-up log confirms
`api custom-field schema changes enabled (schema pool configured)`.

Then check `/readyz`. On a test installation, create a picklist through Settings, store a value, and
read it back. The normal ready answer alone does not prove that the pool is set up. An optional part
nobody set up has no ready probe. A pool that is set up is checked, and makes the ready check fail
if its connection fails.

## License

Gradion issues the license token.
[Get a license token](../how-to/deploy-margince.md#get-a-license-token) says how to ask for one.

The `license:` block points at the license token of the installation. Margince checks it
**offline**, in the process, against the license check WebAssembly module bundled at
`backend/internal/platform/licensecheck/module/`. It makes no call out of any kind. So an
installation with no network proves its license the same way a connected one does. The tools of
the publisher install the module, its pin and its digest together, and nobody edits them by hand.

The `VERSION` file names the release tag on its first line and, on its second, the digest of the
blob that tag was written for. A blob that stops matching its recorded digest, or a `VERSION`
written for another blob, fails `make check`.

| field | default | what it does |
|---|---|---|
| `token` | *(none)* | The token as a reference: `${file:/run/secrets/margince-license}` or `${env:SOME_VAR}`. The form Margince asks for, and the one it points to when it refuses. An inline value is refused when the file is read. |
| `token_file` | *(none)* | The older form, still accepted, so a deployment that has it starts with no change. A path to a file that holds the license token. A **file reference, never an inline value**, because it is a credential, and this file gets copied into support threads. A `MARGINCE_LICENSE` that is not empty wins over it. The license module itself reads that variable, so a container that already sets the license needs no `license:` block. |

There are three postures. This is what each one does at boot:

| posture | boot | reported as |
|---|---|---|
| **no token set up** | starts. In production it runs on its [trial](#the-trial); under `MARGINCE_ENV` `dev` or `test` it runs with no license and no trial, with a warning | `margince_license_posture{state="absent"} 1` |
| **token checked and good** | starts. Past its end date it starts **read-only** for 10 days, then **locked**, as an ended trial is | `margince_license_posture{state="valid"} 1`, plus `margince_license_seats` when the license grants a seat count |
| **token refused** | starts **locked** (api and worker both), and logs an error with the own reason of the module and the setting to fix | `margince_license_posture{state="rejected"} 1` |

Margince reads the token where it is declared, and never seals it. A token an earlier release sealed
in the key vault is read only when nothing declares one. See
[the vault may hold copies of the two deployment credentials](#the-vault-may-hold-copies-of-the-two-deployment-credentials).
It also covers the boot error that a vault Margince cannot reach causes, in place of an `absent`
posture.

### The trial

A production installation with no token runs on the first 14-day trial granted by
[LICENSE](../../LICENSE). `MARGINCE_ENV` fails closed, so
an installation that names nothing is production. The trial starts when the installation's
workspace is created: the earliest `created_at` in `workspace`, archived rows included. There is no
grace period. Nothing about the trial is signed and nothing calls out: a changed date or changed
code breaks the license terms, not a check (`installtrial.Trial`,
`licensecheck.TrialLength`).

While the trial runs, everything works and seats are not capped. A seat with `license:read` sees how
many days are left in the shell and in **Settings → Seats and license**.

When the trial ends, the installation stops working until a token is set up:

- the api refuses every change with `403 trial_ended`. Sign-in, a seat's own password, MFA and
  sessions, `/installation/license*`, `POST /exports` and `/data-subject-requests*` stay open, and
  so does every read. A signed-in member can still end access, and an agent cannot:
  `POST /users/{id}/deactivate`, `DELETE /users/{id}/sessions/{sessionId}`, `DELETE /passports/{id}`,
  `POST /deal-rooms/{id}/participants/{participantId}/revoke` and `DELETE /forecast/shares/{id}`;
- every agent tool call is refused with `trial_ended`;
- no role does background work, except the retention sweeps. A job is snoozed, an event lane
  stops reading, and the outbox relay stops shipping. Events wait in the outbox, so nothing is
  lost. The inline relay and webhook lane in the api stop the same way. While it waits, the worker
  reads the token again every 5 minutes;
- the job kinds that [`api/jobs.yaml`](../../backend/api/jobs.yaml) marks `retention: true` run
  under every lock, this one included. Each only deletes or erases data past its retention window. So capture
  traces still go after 24 hours, and held messages after 7 days (`pendingforward.Window`);
- `/me` answers `trial_ended: true`, and the app shows every seat the screen that says so.

To end the lock, set up the token and start the api and the worker again. A token in
`MARGINCE_LICENSE` reaches a role only when it starts. Or replace a token file and click
**Check now** on the lock screen, which a seat that may change installation settings sees. That
check reads the file in the api process that answers it. Any other api process keeps the lock until
it starts again or makes its daily check. The worker reads the file within 5 minutes, and a
snoozed job asks again within 10 minutes of that.

A refused license locks the installation in *every* posture, the same way an ended trial does.
Changes and agent calls answer `license_lapsed`, and background work waits except the retention
sweeps. `/me` answers `license_lapsed: true`, so every seat sees the screen that says so.

A license past its end date first leaves the installation read-only for 10 days, counted from
`expiry` (`licensecheck.ReadOnlyLength`):

- the api refuses every change with `403 license_lapsed`, and leaves open what an ended trial leaves
  open, every read included;
- an agent tool that only reads answers, and every other tool call is refused with
  `license_lapsed`;
- the job kinds that `api/jobs.yaml` marks `inbound_capture` keep running: the mail and calendar
  sync, its dispatcher, the push watches and the import of past mail. The retention sweeps run
  too, as under every lock. One of them deletes a held message after 7 days, and Margince keeps no
  other copy. Read-only refuses the change that files it on a record, so file it before the license
  ends. Every other job, the event lanes and the outbox relay wait, so nothing sends mail.
  Outside Margince, only the retention sweeps change data: they delete files that nothing uses
  from the object store;
- `/me` answers `license_lapsed: true` and `license_read_only_until`, the first moment of the
  lock. The app opens for every seat with a banner that names that day, and a change control says
  why it is refused.

From `license_read_only_until` on, the installation is locked as a refused license is. Each request
judges the period on the clock, so it starts at `expiry` and ends 10 days later with no check in
between. A new token ends it at once, through **Check now** or a start.

The installation is read-only for 10 days from `expiry`. If the module's grace period ends first,
the license is refused from `grace_until` on, and the installation locks then. The renewal notice opens as long before the end date as the
module's grace period runs after it. Both dates, `expiry` and `grace_until`, come from the module
(`licenseentitlement.Holder`). With no grace end after `expiry`, the notice shows at once.
To name yourself as not production does not let you run a license the module has refused.

**What Margince refuses.** A signature it does not trust, the wrong issuer, or no grant for this
product at this generation. It also refuses a license whose end date is past the grace time the
module carries. A module that cannot run at all refuses the boot instead, because that is a package
error. To read it as no license would lower the installation without a word.

A `token_file` that is
set but cannot be read, or is empty, is also a boot error. So a wrong path does not count as a wish
to run with no license. Margince reads a `token_file` with the same size limit as a `${file:…}`
reference, and drops the spaces and empty lines around the token.

A license refused while the process runs locks it at the next check. A license that reaches its
end date needs no check: the read-only period and the lock follow from `expiry`. The api and the
worker each check again daily. The api also checks at once on **Check now**, and the worker every 5
minutes while it is locked. From that
check on, the installation is locked as above. The data stays, and reads still answer.

Each daily check reads the token file again: the file a `token: ${file:…}` reference names, or the
`token_file` path. So a token replaced in that file applies within a day, without starting the
process again. A token from the environment (`MARGINCE_LICENSE`, or `token: ${env:…}`) cannot
change while the process runs, because a process's environment is fixed when it starts. A token
changed there applies at the next start.

**Check now.** Settings → Seats has a **Check now** button for admin and ops. It runs the same
check at once, through `POST /installation/license/check`, and shows the result. It needs
`installation_settings` update and `license` read. It reads what the daily check reads: a token
replaced in the token file, and not a changed environment variable. It writes nothing, and nobody
can type a token into the app.

Check now checks only the api process that answers the request. The worker and any other api
process keep their daily check. A request that comes while a check runs waits for that check and shows its result. A token that cannot be read, or a module that cannot run, answers
`503`. The process then keeps its last result, and the server log says why.

Some results are not a result about the license: a token it cannot read, or a module that failed to
run. Those keep the posture the process last worked out, and are logged as what they are. None of
them is evidence about the license.

**Seat counts apply at first use.** The granted seat count applies where a seat comes into use.

- Once every licensed full seat is in use, Margince refuses to add a member, and refuses to turn a
  turned-off full seat back on. It answers `403 seat_limit_reached`, with the granted and used
  counts.
- Nothing already in use is touched: no seat is moved down, and no session ends. A license that runs
  out mid-month refuses the next seat, and leaves the ones colleagues are working in.
- Read seats have no limit, and nobody counts them. A suspended or turned-off seat frees its own,
  so an admin at the limit can make room.
- A license that carries no seat count limits nothing, and the same goes for a dev installation with
  no license.
- Margince reads the limit live. A license replaced in place raises it on the next daily check,
  or at once on **Check now**, without starting the process again. The number an admin is refused against is the number the
  license screen and `margince_license_seats` report.

**Which authority a license must come from.** A production installation accepts one:
`margince-license-authority`. Our licensers for test installs sign with keys the bundled keyset
carries. So the issuer is what keeps a license made for a test from licensing a customer.

An installation with `MARGINCE_ENV` set to `dev` or `test` also accepts
`margince-license-authority-test` and `margince-license-authority-dev`. That is how a developer runs
the product on a test license. A `MARGINCE_ENV` that is not set, or that Margince does not know, is
production. So an installation gets the narrow set unless someone picked another. The boot line
names the authority each time it is not the production one.

Margince reads a token up to 64 KiB. A file over that size is a boot error. A path that points at
something that is not a license (a log, an image) is an error to report. And everything after this
step copies the token whole.

Every dev and CI process in this repository runs with no license. That is why a missing license is
a posture Margince supports, and Margince does not refuse it.
