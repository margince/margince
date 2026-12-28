<!-- prose:plain -->
# Deploy Margince on your own servers

Keep deployment domains, secrets and platform manifests in the repository that holds your deployment.
For a Linux server without containers, use [install-on-a-server.md](install-on-a-server.md); for every role on one host, use [run-with-docker-compose.md](run-with-docker-compose.md).
For what each container image expects, use [run-from-container-images.md](run-from-container-images.md); to watch it once it runs, use [watch-an-installation](../operations/observability.md).
See [self-hosting](../explanation/self-hosting.md) for the role layout and [configuration](../reference/configuration.md) for settings.

## The least production needs

- `MARGINCE_DSN` and `MARGINCE_OWNER_DSN`: the app role and the owner role of one database.
- `MARGINCE_REDIS`, `MARGINCE_PUBLIC_BASE_URL`, and `MARGINCE_LICENSE` (the setting `license.token`) or
  `license.token_file`.
- `MARGINCE_KEYVAULT_ROOT_KEY` on the api, the worker and `margince-migrate`, made once with `openssl rand -base64 32`.
  The first setup screen stops without it, because it seals the AI provider key and every other
  secret the app stores. Store it apart from the data: [back-up-an-installation.md](back-up-an-installation.md).
- For the first boot, `MARGINCE_CONFIG` names a `margince.yaml` with `workspace` and
  `bootstrap_admin`, and `MARGINCE_ADMIN_PASSWORD` holds the first admin's password.

## What ships in this repo

| File | Purpose |
|---|---|
| `Dockerfile` (target `api`) | `cmd/api` (HTTP) + bundled `cmd/migrate`; applies migrations at boot |
| `Dockerfile` (target `worker`) | `cmd/worker`. Outbox relay, retention, the scheduled agents of Margince AI (no HTTP) |
| `Dockerfile` (target `web`) | the Vite SPA behind nginx-unprivileged |
| `scripts/deploy/api-entrypoint.sh` | migrate as owner, then serve the API as app |
| `scripts/deploy/worker-entrypoint.sh` | start the worker as app (no owner credential) |
| `scripts/deploy/db-bootstrap.sql` | one-time DB role + database + extension setup |
| `frontend/nginx.conf` | SPA static serving (listens on 8080, non-root) |
| `scripts/deploy/server/` | the systemd units and nginx files of a server bundle |

## Pull a release

Each `v*` tag pushes `ghcr.io/margince/<role>:<version>` for `api`, `worker` and `web`, on `linux/amd64` and
`linux/arm64`. The version is the tag without its `v`: `v1.0.0` pushes `1.0.0`. Pull each by the hash that `images.txt` on
the release page names, so all three roles come from one release. The release page gives the `cosign verify`
command that checks each one.

## Build the images

The three roles live in the one root `Dockerfile`, each as a build target of the same name sharing a
common Go builder base. Every image builds with the **repo root** as context. The Go build folds in
the `extensions/*` packs via `gen-composition`, and `docker buildx bake` builds all three through
`docker-bake.hcl`.

Stamp every role with one release identifier and one commit. Every role builds both in, so neither can be set when the image runs. A missing or `dev` identifier turns the [release guard](../explanation/self-hosting.md#every-role-runs-at-one-release) off, and About Margince shows "Development build". A missing commit leaves About Margince without one, and the api cannot report a web build from another commit.

Set `MY_BUILD_ID` first, as one word of letters, digits, `.`, `_` and `-`, such as a build number. Run these lines as a script from the repository root, so `scripts/release-version-stamped.sh` stops the build on an empty or `dev` value. Build only what is committed, because a changed tree is labelled with a commit it does not match.

```bash
set -euo pipefail
MY_BUILD_ID="$(./scripts/release-version-stamped.sh "${MY_BUILD_ID:-}")"
MY_REVISION="$(bash scripts/build-revision.sh)"
docker build --target api    --build-arg MARGINCE_RELEASE_VERSION="$MY_BUILD_ID" --build-arg MARGINCE_BUILD_REVISION="$MY_REVISION" -t margince-api:local .
docker build --target worker --build-arg MARGINCE_RELEASE_VERSION="$MY_BUILD_ID" --build-arg MARGINCE_BUILD_REVISION="$MY_REVISION" -t margince-worker:local .
docker build --target web    --build-arg MARGINCE_RELEASE_VERSION="$MY_BUILD_ID" --build-arg MARGINCE_BUILD_REVISION="$MY_REVISION" -t margince-web:local .
```

`scripts/build-revision.sh` reads `.git`, or `REVISION` in a source download. Give every role the same identifier, because a role at another release refuses to start.

## Bootstrap the database once

Margince needs two Postgres roles that serve and migrate, and a third that only limits extension SQL.
None may be a superuser or hold `BYPASSRLS`: the api refuses to serve on an exempt runtime role.

- **`margince_owner`** owns the database + tables, runs migrations (DDL) and the custom-fields runtime-DDL pool.
- **`margince_app`** is the runtime role the api + worker connect as. The `0001_baseline` migration grants
  its tables only if the role exists, so create the role *before* the first migration runs.
- **`ext_runtime`** (`NOLOGIN`) runs an extension's SQL and holds only the `ext` schema. An older database
  needs it once: [Add `ext_runtime` to an older database](install-on-a-server.md#add-ext_runtime-to-an-older-database).

Create the roles + database + extensions **once**, as a Postgres superuser. pgvector is not a "trusted" extension,
so a non-superuser cannot install it from a migration:

```bash
# Pass the passwords RAW (not pre-quoted) — the script quotes/escapes them.
psql "postgres://postgres:…@<host>:5432/postgres" \
  -v owner_pw="$OWNER_PW" -v app_pw="$APP_PW" \
  -f scripts/deploy/db-bootstrap.sql
```

It is idempotent. The app containers then hold only the two non-superuser DSNs.

The worker does not schedule River's nightly index rebuild, which needs the index owner. If queue fetches slow
down, rebuild the index as `margince_owner`, for example `REINDEX INDEX CONCURRENTLY river_job_prioritized_fetching_index`.

## Get a license token

Outside `dev` and `test` mode, an installation with no license token runs for 14 days, counted from
the day its oldest workspace was created. Then it stops
working until a token is set up ([what it still does](../reference/storage-secrets-and-license.md#the-trial)).
A `dev` stack has no such limit, because it is for working on the code and not for real use. To get a token:

- Ask the Margince team, from **Talk to the Margince team** in the app. They give more time or
  issue a license.
- For prices, see [margince.com](https://margince.com).
- To host Margince for other companies, you need a hosting partner contract with Gradion.

To give the token to Margince, do one of these on both `cmd/api` and `cmd/worker`:

- Mount it as a secret file. In the `margince.yaml` each one reads, set `license.token` to
  `${file:/run/secrets/margince-license}`.
- Set `MARGINCE_LICENSE`. A container that sets it needs no `license:` block.

After the first boot, the api's `/metrics`, read with the `--metrics-token` bearer credential, reports
`margince_license_posture{state="valid"} 1`. What each posture does at boot is in
[License](../reference/storage-secrets-and-license.md#license).

## Set the environment

The images bake in **no** instance configuration. All settings come from the runtime environment, and every setting
has a variable, while only some have a flag. Most variables start with `MARGINCE_`, and the AI provider keys keep
their vendor names, such as `ANTHROPIC_API_KEY`. Set at least the [least production
needs](#the-least-production-needs). The entrypoint reads the two DSNs and the admin password itself; see [What the
image entrypoint reads](../reference/programs.md#what-the-image-entrypoint-reads-api-and-worker).

The annotated env template is [`.env.example`](../../.env.example). To check the configuration before a rollout, and
to see which settings the app shows as locked, read [change-a-setting.md](change-a-setting.md). Check it with the api
and the worker: each checks only the settings it reads.

Do **not** set `MARGINCE_ENV=dev` in a deployed environment. It decides which license authorities are honoured, and
lets the installation run with no license (see [License](../reference/storage-secrets-and-license.md#license)).

## Write the first-boot config

On the first boot against an empty database the api bootstraps the company + admin from the file
`MARGINCE_CONFIG` points to. A missing config file just boots an existing installation.

1. Mount your own `margince.yaml` at that path, starting from
   [`config/margince.example.yaml`](../../config/margince.example.yaml).
2. Set its `password_file` to `secrets/admin-password`, where the entrypoint writes the password.
3. Set `MARGINCE_ADMIN_PASSWORD`. The example config's default path differs, so step 2 matters.
4. To enable AI, declare the binding under `seeds.ai_routing`; a file in
   [`config/presets/`](../../config/presets/README.md) is a binding to copy. Put each provider's key
   in under Settings → AI → AI models → Providers.
5. Add an `mcp` block only if you serve the MCP connector. It then needs
   `MARGINCE_PUBLIC_BASE_URL`, or the api refuses to boot.
6. Leave `operations:` out, as the example does.
7. Decide the retention posture before first boot, if the installation must keep everything (below).
8. Choose the country: set `workspace.country` (below).

The path in step 2 is `/app/secrets/admin-password`, because the api's working dir is `/app`.

The AI binding in `seeds.ai_routing` is consumed at first boot, and the database is authoritative
afterwards. An installation already running is rebound under Settings → AI instead. The conventional
key variable (`GEMINI_API_KEY`, …) sets that key at boot and locks it in Settings. There is
no routing file to mount for the api and the worker's serving role.

The DB-less lanes still read one explicitly (`worker siteread`, `worker aitask` and the certification
runner). So a deployment that runs those mounts a file for them and for nothing else.

The example config declares the MCP connector (`mcp.connector_enabled: true`) so a local stack works
unedited. A deployment that mounts it as-is therefore serves `/mcp` and `/oauth/*`. Remove the `mcp`
block to keep the connector off; the code default is off, so an absent block exposes nothing.

Uncommenting `operations.allow_data_reset` arms `POST /v1/admin/reset-data`. It purges this
installation's tenant data back to its first-boot state, and shows the "Reset data" button to every
admin seat. A deployed installation leaves it off.

### Choose the country

`workspace.country` names the country whose legal rules the installation follows, as a two-letter
code in small letters (`de`, `vn`). The build must carry a pack for it: `extensions/eu` holds the 27 EU
member states, `extensions/apac` holds 14 codes from `au` to `vn`, and `extensions/us` holds `us`. The api and the worker both refuse to boot on a code with no
pack, and the log names the codes the build carries.

The country sets three things:

- how long business mail is kept before anything may delete it (the retention floor);
- the due date of a data-subject request;
- the rules for sales mail.

```yaml
workspace:
  country: de
```

Leave it out, and the admin who claims the installation picks it on the setup screen. Until a
country is set, Margince keeps mail for the longest time any built-in pack asks for. A request is
then due in one calendar month. The admin changes it later on the Jurisdiction settings page, which
also lists the documents the pack ships, such as the German employee notices.

A change to a country with a shorter floor keeps the old floor for mail already held, until that
mail's window closes. A change needs both the installation-settings and the retention-policy grant.

### Keep everything, if you must

By default the shipped storage-limitation ladder runs, which supports the storage-limitation
obligation of `Art. 5(1)(e)`. No policy in it deletes a record because it is old. Each one archives,
and you can restore an archived record. Or it erases a second copy, or data built from a record. The
stored copy of each message goes after 90 days, AI call payloads after 365 days and the daily
deal-risk rows after 90 days.

Transcripts and contacts with no consent and no deal start with no rule; an admin authors one where
the installation needs it. Whether a period is right is each installation's call, and the rules are editable. The
full list is in the [retention handbook page](../handbook/retention-exports-and-deletion.md).

An unconverted lead is archived after a year (taken off every list, kept restorable). Author
`anonymize` for that policy where the lead's identity must not be kept. The [compliance
handbook](../handbook/compliance.md) lists what an installation reading employee mailboxes still owes,
none of which this product checks. An installation under a contractual or statutory keep-everything
obligation sets

```yaml
seeds:
  retention:
    default_policy: retain_only
```

which plants the same policy rows and suppresses every destructive action: no anonymize, no erase,
whatever a policy says. Archive still runs, because archiving retains. The posture is a first-boot
value only. An admin changes it afterwards on the privacy settings screen, and it survives restarts
and upgrades because it is stored, not re-read from this file. Setting it here rather than in the UI
closes a window: the time between bootstrap planting the rows and the first admin sign-in. In that
window the nightly pass could otherwise fire.

## Route one host to two services

Both services sit behind one reverse proxy / ingress, under **one host**:

| path | service |
| --- | --- |
| `/v1`, `/setup/status`, `/setup/claim`, `/healthz`, `/readyz`, `/metrics`; `/.well-known/security.txt` when [`web.security_txt`](../reference/feature-settings.md#securitytxt) is set; the Zalo domain check, `^/zalo_verifier[A-Za-z0-9_-]+\.html$` | api |
| `/webhooks/gmail`, `/webhooks/graph` | api (present only where that receiver's own token is set, a separate switch from whether the connector itself is configured) |
| `/oauth/`, `/mcp`, `/.well-known/oauth-authorization-server`, `/.well-known/oauth-protected-resource` (and its `/mcp`-suffixed form) | api (present only with the MCP connector declared) |
| everything else, `/` included | web (the SPA, port 8080) |

Route the OAuth metadata documents and `security.txt` by those full paths. Do not use a `/.well-known/*` prefix. They
are the only things the api serves under `/.well-known`, and a prefix rule takes `/.well-known/acme-challenge/…` away
from whatever answers your certificate challenges. The webhook row is the api's because the caller is the provider.
Each handler verifies its own push, so the SPA cannot stand in for it.

Set [`MARGINCE_TRUSTED_PROXIES`](../reference/configuration.md) on the api to your proxies' own addresses. Left unset, every
per-client limit, sign-in and `/mcp` included, is one limit all callers share. A caller inside a listed range is read as a
proxy and can pick its own limit. Each proxy must add its peer to `X-Forwarded-For` (nginx `$proxy_add_x_forwarded_for`).

Why a split host breaks the app, MCP discovery and the consent flow is in
[One host](../explanation/self-hosting.md#one-host).

## Point the health checks

- `/healthz` is liveness: a dumb 200 (a DB outage must not restart-loop the api).
- `/readyz` is readiness: 200 when every dependency (Postgres, Redis, and any
  configured object store / vault / AI) is up, else 503 naming the unready one.
- `/v1/status` is reachability: anonymous, fixed `200 {"status":"ok"}`, no work.

Point liveness at `/healthz`, readiness at `/readyz`, uptime monitors at `/v1/status`. A `/readyz`
of 503 during a rollout can be the [schema check](../explanation/self-hosting.md#readiness-waits-for-the-schema),
which clears on its own.

Custom-field creation also needs the API's owner-role schema pool. The image entrypoint supplies it
automatically from `MARGINCE_OWNER_DSN`; `make dev` supplies the selected stack's owner connection.
For a direct binary launch, set `MARGINCE_SCHEMA_DSN` explicitly. Keep it on the same database as the
app connection, and keep `MARGINCE_DSN` on the restricted app role.

During installation acceptance:

1. Confirm the startup log says `api custom-field schema changes enabled (schema pool configured)`.
2. Check readiness.
3. Exercise a custom-field create/value/readback on rehearsal data.

A missing optional pool does not fail readiness, so a 200 alone cannot prove field creation works.
Configuration and the 501 troubleshooting procedure are in
[Custom-field schema pool](../reference/storage-secrets-and-license.md#custom-field-schema-pool-api--runtime-ddl).

## Alert on the agent bound, do not drain on it

Two gauges tell you when agent reads are refusing.
`margince_agent_volume_bound` is 1 where the role composed a bound, and 0 where it declared it serves
no agent surface. `margince_agent_volume_answerable` is 0 where the bound could not read its store on
its last attempt. Alert on `bound == 1 and answerable == 0`, and say this in the alert text:

> Agent reads are refusing on this role. Draining the pod does not fix it.
> Restore Redis.

On a split role (`--inline-relay=false`), human traffic is unaffected and the pod stays ready. On
the default api, the inline relay probes the same Redis, so `/readyz` fails and the pod drains anyway.

Every role renders both gauges, including one that composed no meter, so an absent series means
nobody is scraping. The signal follows the last attempt in both directions and clears on its own. Why this is an alert and not a readiness check is in
[The agent bound fails closed](../explanation/self-hosting.md#the-agent-bound-fails-closed).

## Roll out in this order

Before an upgrade, allow the Margince Redis user to run `EVAL` and `XADD`. Stop every old API and worker before you start either at the new release. An older relay can claim rows without taking the new lock and send events out of order.

1. Bootstrap the database once (`db-bootstrap.sql`, as superuser).
2. Deploy the **api**. Its entrypoint runs `migrate up` (owner) then serves.
3. Deploy the **worker** and **web**, at the same release as the api.
4. Finish every api rollout, and every rollback, before you leave it.

On a cold database the worker may restart a few times until the api has migrated; this is expected.
Say a worker keeps restarting *after* the api is serving, with a release mismatch in its log. That is a torn pull, not a slow start.

Before you roll back to a release from before a sync read missed mail again by itself, stop every api and worker. Then run `DELETE FROM capture_backfill WHERE window_months IS NULL;` as the owner role. Those rows are history imports with no window, which that release cannot read: its list of connections fails for the mailbox owner. A later sync at the newer release asks for them again.

Do not leave api replicas from two releases running. The recorded release is last writer wins. So an old replica that restarts puts the record back, and every new worker then refuses to start
([why](../explanation/self-hosting.md#every-role-runs-at-one-release)). If that happened, restart the
api at the intended release to restore the record.

### Change mail thread locks

Before changing the thread locks, set `MARGINCE_CAPTURE_HISTORY_HOLD=true` on the api and worker.
Let running pages finish, then stop every api and worker that can write mail or its metadata.
Start every writer at the same release before clearing the hold. Mail sent by a user and privacy
writes still run while history is held. Older writers do not share every lock used when many threads join.

Keep queued runs, cursors and pending jobs. Resume one history run at a time while measuring load.
A rollback also stops and restarts all writers; keep additive schema and finish derived work
with a release that can read it. The [capture settings](../reference/configuration.md) list the controls.

## After the first boot

When a new workspace starts over stored settings, the stored name, time zone and base currency win. The API logs the skipped keys under `discarded_keys`. Change these values in Settings.

**Retire the bootstrap credential.** Remove the `bootstrap_admin` section from `margince.yaml` and
unset `MARGINCE_ADMIN_PASSWORD`. Bootstrap values are read once, on the first boot; restarts never
reconcile them into an existing company. Past that point the credential grants nothing and only sits
at rest. The entrypoint stops writing the file once a company exists and says so on stderr if the variable is still set.

**Set the country after an upgrade.** An upgrade seeds `workspace.country` from `margince.yaml`
once, when the installation has no stored country. A stored country is kept, even when the file
has none. With no country in either place, it stays unset: the longest built-in floor and the one-month request deadline apply. Choose the country on the
Jurisdiction settings page. Editing the file afterwards changes nothing.

**Set up outbound mail.** It needs the worker and an SMTP relay. `cmd/worker` transmits what the api
stages. Mail the installation writes itself (privacy notice, confirm links, password reset,
invitations) needs the `email:` relay and never uses a rep's mailbox:
[set-up-outbound-mail.md](set-up-outbound-mail.md).

**Onboard without outbound mail.** An invited member has no password, so Settings → Users & roles
offers a per-member **"Get set-password link"**. It is a single-use link the admin delivers out of
band. It needs `--public-base-url`, since a credential-bearing link is never derived from a request
`Host`.

**Break the glass on an admin lockout.** Run `margince-migrate reset-password --dsn <owner> --email
<admin-email>`, which reads the new password from stdin. It is also how you change an existing user's
password. It will set a password on a member who has none, so it *can* onboard. It needs the owner
DSN and a shell, though, so prefer the set-password link for that.

**Restart the api after a missed MCP view.** If the api booted while the web tier was down, it logs
the views it is without. Restart it once the web tier is up. The setting that removes this dependency,
and its cost, is in [MCP App views read at boot](../explanation/self-hosting.md#mcp-app-views-read-at-boot).

## Data tasks

After an upgrade, the worker seeds and runs the release's data tasks. Watch Settings → System health
or run `margince-migrate data-tasks status --dsn "$DSN"`. A paused or failed correction holds later
tasks; review its status before resuming or retrying. Data tasks do not run on API startup. See [Background data corrections](../explanation/data-tasks.md).
