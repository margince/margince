<!-- prose:plain -->
# REST API

The rules every call to the Margince REST API follows, for a script or another system that holds a
passport. The operations themselves are in the OpenAPI document; to make a passport, see
[how-to/mint-a-passport.md](../how-to/mint-a-passport.md). The contract that decides all of this is
`backend/api/crm.yaml`.

## Address and sign-in

| What | Value |
|---|---|
| Base URL | The install's API address with `/v1`. `GET /v1/passports` answers it as `api_base_url`; [configuration.md](programs.md#public-base-url) says where it comes from. |
| Credential | `Authorization: Bearer mgp_…`, a passport. The web app signs in with the `crm_session` cookie instead. |
| A bad or revoked passport | `401`. Every call checks the passport again, so a revoke takes effect on the next call. |
| An operation only a human may call | `403 permission_denied`. These operations are left out of the OpenAPI document. |

## The OpenAPI document

`GET /v1/openapi.json` answers an OpenAPI 3.1 document of every operation a passport can call, with
`servers` set to this install's base URL. A passport or a session can read it.

```sh
curl -H "Authorization: Bearer $MARGINCE_PASSPORT" https://crm.example.com/v1/openapi.json -o margince.json
```

Load the saved file in an OpenAPI viewer or a client generator. `backend/tools/gen-agentcontract` cuts
one agent contract from `crm.yaml`. The server sends it here as JSON, and as `openapi.yaml` in the
skill ZIP (`GET /v1/agent-bundle`).
[explanation/agent-surface.md](../explanation/agent-surface.md#the-margince-skill-the-contract-an-ai-tool-reads)
says what the cut keeps.

## Lists

A list takes `cursor` and `limit` as query parameters, and some lists also take `sort`; each
operation in the OpenAPI document shows which. A list answers `{ "data": [...], "page": {...} }`.

| Part | Rule |
|---|---|
| `limit` | 1 to 200, and 50 when left out, unless the operation sets its own bounds. |
| `page.next_cursor` | Pass it as `cursor` for the next page. `null` on the last page, where `page.has_more` is `false`. |
| `page.total` | How many rows match, when the list counts them. A list that leaves it out does not count. |
| `sort` | One field, with `-` in front to sort from high to low, such as `-updated_at`. The default is `-created_at,id`. |
| A changed `sort` mid-walk | `422 validation_error`, with `cursor_param_mismatch` as the code of the `cursor` entry in `details.errors`. Start again without `cursor`. |
| A changed filter mid-walk | Not checked. Start again without `cursor`, or the next pages answer the new filter. |

## Errors

An error answers `application/problem+json` (RFC 7807) with a machine `code` to branch on. A file
route that a browser tab opens answers its 404 or 403 as a short `text/html` page instead, and the
contract declares it there:

```json
{"type": "https://errors.gradion.com/version_skew", "title": "Conflict", "status": 409,
 "code": "version_skew", "detail": "This record changed after you opened it. ..."}
```

`detail` is a sentence for a human to read. `details` carries structured context when there is
some: an `errors` array of `{field, code, message}` on a `422`, or `existing_id` on a duplicate. The
statuses each operation can answer are listed with its responses in the OpenAPI document.

An `errors` entry with the code `too_long` also carries `max`, the limit in characters, so a client
can name the number in its reader's language. `httperr.TooLong` and `httperr.RequireWithin` write
it, and `backend/gates/toolongcarriesmax_test.go` fails a `too_long` refusal that leaves it out.

A path, query or header parameter whose value does not parse, or that is missing, answers
`422 validation_error`, with `invalid_parameter` as the code of its entry. Every operation that can
answer this declares the `422`: `backend/internal/compose/paramrefusaldeclared_test.go` sends each
operation a bad value for each parameter and checks.

## Nothing there yet

Some reads have a normal empty state: no brief run yet, no saved draft, no check recorded. By
default such a read answers `404`. A client that sends `Prefer: absent=204` (RFC 7240) gets
`204 No Content` instead, with `Preference-Applied: absent=204`.

| What | Value |
|---|---|
| Which operations | Each GET that takes the `Prefer` header (`PreferAbsent` in `crm.yaml`) and declares the `204` `NothingYet` response. `backend/gates/contractabsentpreference_test.go` holds the two together. |
| What `204` means | The record you asked about is one you may read, and the thing it holds does not exist yet. |
| What stays `404` | An id that does not exist, or a row outside your row scope. The preference never changes that answer. |
| The header | The token is matched without case, a quoted value is accepted, and other preferences in the header are ignored. Every other operation ignores the preference. |
| Caches | Every answer of these operations carries `Vary: Prefer`. |

The web client sends the preference on every read, so an empty page logs no failed request.

## Safe retries and concurrent edits

| Header | Rule |
|---|---|
| `Idempotency-Key` | Once the first request has finished, a retry with the same key within 24 hours answers its status and body. The key is held per caller and path, and the same key with another body answers `409 idempotency_key_conflict`. `POST /v1/contacts` and `POST /v1/contacts/quick-capture` count as one path, so a key spent on one answers the other with that `409`. While the first request is still running, a retry answers `409 idempotency_key_in_progress` with a `Retry-After` header; send it again after the wait until it answers with the recorded result. If the first request failed after it had started, a retry answers `409 idempotency_key_failed`: check whether it had an effect before using a new key. On an operation that runs an agent tool, the key is held per caller and tool, and the same key with other arguments answers `409 conflict`. Only an operation that lists the header in the OpenAPI document reads it. |
| `If-Match` | The record `version` you last read. If the record changed since, the write answers `409 version_skew`. Read it again and retry. |

A request has 30 seconds to answer (`httpserver.ResponseDeadline`), and a route that waits on a model has
longer. The work stops two seconds before that limit, so there is time to answer. A request stopped there
answers `503 request_timed_out` with a `Retry-After` header. If it saved nothing, its `Idempotency-Key` is
free again, so send the same request after the wait. If it saved before it stopped, a retry answers
`409 idempotency_key_failed`. A read that waits 15 seconds for a free read slot
(`database.WithReadAdmission`) gives up and answers the same `503 request_timed_out`.

The `Retry-After` header is declared in `crm.yaml` as an optional header typed by the
`RetryAfterSeconds` schema, in whole seconds. Each operation that takes `Idempotency-Key` declares
its `409` and `503` with that header, so a generated client can read the wait.
`backend/gates/contractretryafter_test.go` fails a response whose text names `Retry-After` but
which does not declare the header.

## Changes that wait for a human

A client must get human approval before sending; a direct instruction to send counts.
Standing send permission alone is not approval of an unattended message. The API cannot
verify the conversation outside Margince.

A passport's change runs at once or waits for a human, per the operation's tier
([explanation/authorization.md](../explanation/authorization.md#autonomy-tiers--how-agent-actions-are-governed---)).

1. A change that waits answers `403 approval_required`. Its `detail` text names the approval id;
   no other field carries it.
2. A human decides it in the app ([handbook/approvals.md](../handbook/approvals.md)). The passport
   can follow it with `GET /v1/approvals/{id}`.
3. Send the same request again with `X-Approval-Token: <approval id>`, within 15 minutes of the
   approval. Before the decision it answers `403 approval_required` again; do not stage a second one.

The repeated request can still be refused:

| Answer | Cause |
|---|---|
| `403 approval_token_invalid` | A different body, a rejected approval, one past its 15 minutes, or a second use. |
| `409 version_skew` | The record changed after the approval. |

## What the server sets

The server stamps `captured_by` from the passport and ignores it in a request body. `source`, which
says what produced the record (such as `api`), is yours to set; `source_system` names your system
when you import. A record is archived, not deleted: an archive operation sets `archived_at`, and the
record stays readable by id. A few operations remove a part of a record, such as
`removeOfferLineItem`.

## Archived records

Every `DELETE` in the contract states `x-archives`. With `true`, it archives the row its path names,
such as a contact on a project or a document in a deal room. The rows below follow.

| Request on an archived record | Answer |
|---|---|
| The archive operation again | The same status as the first archive. Nothing changes, and no event is sent. `If-Match` is not checked, so a retry with the version you sent first gets the same answer. |
| The archive of a part, such as a document in a room, when the record above it in the path is archived | `409 record_archived`, also when the part was archived before. This answer comes before the one for the archive operation again. |
| A change, such as `PATCH`, or a write that adds to the record | `409 record_archived`. `details.restorable` says whether the kind has a restore. If it is `true`, restore the record first: use the kind's restore operation, or restore it in the app. If it is `false`, the record stays as it is. |
| A change you may not make on a live record either | `403`, the same answer as on a live record. Your permission is checked before the archived state. |
| A handoff of an archived lead or contact | `409 record_archived`. |
| Any request on a record you cannot read | `404`, whether it is archived or not. |

Every archived record answers with the code `record_archived`, a report's snapshot and schedule
included.

An archived tag is the one exception: it still takes a `PATCH`. A live tag may have taken its name since
it was archived, so you can rename it before you restore it. `backend/internal/compose/integration/archivedrecordanswer_integration_test.go`
reads every archive operation in the contract and fails one that answers otherwise.

On a deal, an offer, a project and a signal, `source` is one of the values the contract lists for
that field. A program that calls the API sends `api`. Any other value is refused with
`422 invalid_source`. A signal that a job or an extension wrote names it in `source_system`, which
only the server sets.

## An id from your system

A contact, company, deal or project can keep `source_id`, its id in your system. You set it on
create, next to `source_system`. The reasons are in [outside-ids.md](../explanation/outside-ids.md).

| Create request | Answer |
|---|---|
| `source_id` with no `source_system` | `422` |
| An empty `source_id` | `422` |
| `source_system` or `source_id` over 128 characters | `422` |
| A `source_system` that starts with `mirror:`, from a caller that is not a declared importer | `422` |
| The same pair as a record of the same kind, whether or not you may read it | `409` |

Only `listCompanies` and `listDeals` can look a record up by it. Send both query parameters to find
the one record. Each also works alone. `source_system` lists every record from that system, and
`source_id` matches that id in any system. An empty value, or one over 128 characters, is also `422`
on the parameters.

## Company types from an extension

A company has core's `relationship_types`, a closed list. An installed extension can add types of its own,
as `ext:<unit>:<type>`. They come back in the separate field `extension_relationship_types`, so the closed list
never holds a value your client does not know.

| Request | Answer |
|---|---|
| `PATCH /v1/companies/{id}` with `extension_relationship_types` | Replaces the extension types of the company. An empty array clears them. Leaving the field out changes nothing. |
| A value no installed extension declares | `422` on `extension_relationship_types`, code `invalid_enum`. |
| `GET /v1/company-types` | Every declared value with its `label` and `unit`, for any signed-in user. |
| `GET /v1/companies?extension_relationship_type=ext:acme:reseller` | The companies that carry it. A value no extension declares is `422`. |
| `GET /v1/companies?relationship_type=...` | Takes core types only, as before. An extension value is `422`. |

A company keeps a value when its extension is later removed. A save that leaves it unchanged is still accepted.
The steps for the extension's side are in [how-to/add-an-extension.md](../how-to/add-an-extension.md#declare-a-company-type).

## Record kinds from extensions

`GET /v1/record-kinds` lists the kinds of record installed extensions add, each named `ext:<unit>:<kind>`. A signed-in
seat sees only the kinds it may read. Each entry carries the `display_name`, the `fields`, the `natural_key`, the
`delete_policy` and the `actions` the seat holds. The list is empty when no extension declares a kind or the seat may read none.
The steps for the extension's side are in [how-to/add-an-extension.md](../how-to/add-an-extension.md#declare-a-record-kind).

## Reports from extensions

`GET /v1/extension-reports` answers the counts installed extensions add, whole or split by a field, to Reports and Home, each named
`ext:<unit>:<name>`. Each entry carries the `label`, the `kind` (`count` or `breakdown`), the `population`, the `by`
field of a breakdown, the `groups` and the `total`. Row scope, the mask and the group floor apply as for a core report.

| Field | Meaning |
|---|---|
| `groups` | One entry per group, or one for a count. A hidden group has `withheld: true` and no key or count. |
| `withheld` | The floor hides a group. `total` is then `null`. |
| `excluded_by_permission` | Visible rows a mask hides. `null` when no mask applied. |

A report the seat may not read is left out. So is one whose custom field this installation has not set up. The list is
empty when no extension declares one. The steps for the extension's side are in
[how-to/add-an-extension.md](../how-to/add-an-extension.md#declare-a-report-count-or-breakdown).

## Events out

Margince sends events to your system as signed webhooks. To register one, see
[how-to/register-a-webhook.md](../how-to/register-a-webhook.md).
