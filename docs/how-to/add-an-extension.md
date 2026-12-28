<!-- prose:plain -->
# Add an extension (a unit of the stable tier)

Ship a named add-on with a version under `extensions/<name>/`, without editing files of the main project. A
unit can add a country pack, agent tools under the rules, HTTP routes, its own tables and secrets. It can also
add scheduled jobs, event handlers, capture from its own provider, a message transport, or a source of
accounting data. Read
[explanation/extensibility.md](../explanation/extensibility.md) first. It says why the seam is a declaration
checked when the code compiles, and what the surface promises. For a country pack, the live capability is
retention floors; the example below builds one.

An extension is its own Go module. It reaches the core only through the `backend/pkg/**` surface that carries
the allow mark.

**A `require` in `instance/go.mod` turns it on**, with a `replace` to its folder.

[Build a custom Margince](build-a-custom-margince.md) says how to mark an example for development and tests.

`extensions/openchannel` is the **reference unit**. It owns data and serves routes. It works with an outside provider through capture, a merge
key declaration and a transport that replies leave on, and it ships a screen. Copy it first. `extensions/apac`
(country packs) and `fixtures/extensions/crm-hello` (the smallest unit that runs) are the smaller shapes.

A unit can ship a frontend too. `extensions/<name>/frontend/` is a pnpm package whose
default export the web app mounts at `#/ext/<name>`. A unit that ships no screen still gets a route and a
plain card about it, on its own. A unit with a screen can also put a button on a core screen
that opens it. See
[Offer an entry on a core screen](#offer-an-entry-on-a-core-screen).

Extension paths have an entry in [CODEOWNERS](../../CODEOWNERS). That covers the units, the `backend/pkg/**`
seam, the `composition` stub and its generator. So a pull request that touches them asks the tier owner for a
review on its own.

## Create the unit

1. **Create the module folder** `extensions/<name>/`.
   The folder name is the real unit name and must match the `Name` you declare.
   It follows the rule `^[a-z0-9]+(-[a-z0-9]+)*$`, at most 32 characters.
   That is parts of small letters and digits, joined by a single hyphen.
   The name keys SQL names and URL paths, so the start refuses any other name.

2. **Add its `go.mod`**, its own module, path `github.com/margince/margince/extensions/<name>`:
   ```text
   module github.com/margince/margince/extensions/<name>

   go 1.27.5

   replace github.com/margince/margince/backend => ../../backend

   require github.com/margince/margince/backend v0.0.0-00010101000000-000000000000
   ```

   Every unit under `extensions/` carries the `replace` and `require` lines. They build the unit against the
   backend in this tree. Without them, `go mod tidy` pins a copy of the backend from the network.

3. **Write the declaration** `extensions/<name>/<name>.go`.
   Start it with the BUSL SPDX header; every hand-written `*.go` file carries it.
   Write a `New() extension.Extension` function, which returns a **value that does nothing on its own**.
   It holds no handle into the core, and registers nothing in an `init()`.

   A hyphen is not allowed in a Go name, but it is allowed in a module path.
   So when the name has a hyphen, only the Go **package name** drops it.
   `crm-hello` uses `package crmhello`, and its folder, its module path and `Extension.Name` all keep the
   hyphen:
   ```go
   // SPDX-License-Identifier: BUSL-1.1
   // SPDX-FileCopyrightText: 2026 Gradion

   package fr

   import (
   	_ "embed"

   	"github.com/margince/margince/backend/pkg/extension"
   	"github.com/margince/margince/backend/pkg/extension/compliancedocs"
   	"github.com/margince/margince/backend/pkg/extension/jurisdiction"
   	"github.com/margince/margince/backend/pkg/extension/messaging"
   	"github.com/margince/margince/backend/pkg/extension/subjectrights"
   )

   //go:embed documents/information-salaries.md
   var staffNotice []byte

   func New() extension.Extension {
   	return extension.Extension{
   		Name:          "fr",
   		Version:       "1.0.0",
   		Description:   "French jurisdiction pack: statutory retention floors, request deadlines and the staff notice.",
   		Jurisdictions: []jurisdiction.Pack{pack{}},
   		// Illustrative only: a real deadline needs its legal source cited.
   		SubjectRights: []subjectrights.Rules{{
   			Jurisdiction: "fr", Version: 1,
   			Instruments:  []messaging.Instrument{{Name: "Loi n° 78-17"}},
   			Deadlines: map[subjectrights.RequestKind]subjectrights.Deadline{
   				subjectrights.Access: {Period: jurisdiction.Period{Months: 1}},
   			},
   		}},
   		Documents: []compliancedocs.Document{{
   			Jurisdiction: "fr", ID: "information-salaries", Title: "Information des salariés",
   			Language: "fr", Audience: compliancedocs.Employee, Kind: compliancedocs.Template,
   			Body: staffNotice, MediaType: "text/markdown",
   		}},
   	}
   }

   type pack struct{}

   func (pack) Code() jurisdiction.Code { return "fr" }

   func (pack) Retention() jurisdiction.Retention { return retention{} }

   type retention struct{}

   func (retention) Classes() []jurisdiction.RetentionClass {
   	// Illustrative values only — a real pack's statutory floors and anchors
   	// must be legally verified (French correspondance commerciale ≈ 5 years,
   	// not the German figure).
   	return []jurisdiction.RetentionClass{
   		{Name: jurisdiction.CommercialCorrespondence, Keep: jurisdiction.Period{Years: 5}, Anchor: jurisdiction.AnchorOccurrence},
   	}
   }
   ```

   **You must set `Description`.** One sentence, at most 200 letters, that says what the unit is for. The
   Extensions settings page lists every unit by it. An admin who decides whether to grant a unit's rights has
   nothing else to go on. An empty one, or one worked out in code, fails `make gen` and the start, so a unit without it never
   reaches an install.

   **Import only `backend/pkg/**` packages that carry `//margince:extension-surface`**.
   [extensibility.md](../explanation/extensibility.md#2-the-public-surface-and-the-mark-that-gates-it) lists them,
   and `grep -rl margince:extension-surface backend/pkg` finds them in the tree. Any import of `internal/**`,
   `cmd/**`, a `pkg` package with no mark, the `composition` module or another extension fails the `arch` test.
   The compiler already keeps `internal/**` out of reach, and the test holds the rest.

## Stay inside the declared word lists

A country pack gives **rules, never code**: the core retention engine reads it. So the values you
declare must be ones a core engine already knows:

- **`Code`** is an `ISO 3166-1 alpha-2` code in small letters, and no other unit may use it. A code the `de` pack (or
  any other unit that is on) already holds stops the start.
- **`RetentionClassName`** comes from the **closed set**: `commercial_correspondence`, `accounting_records`.
  You give a *floor* for a class the core knows; you do not make up a class. Adding a new kind of class is a
  capability for later. A name outside the set is refused.
- **`Period`** is a length on the calendar (`{Years: 6}`), never a count of days. Every part is zero or more,
  because a floor reaches *back*, never the other way. A length that is too long is refused too
  (`Period.Validate` stops a part at about 1000 years). So a typo cannot set a date long before any real one.
- **`Anchor`** is `occurrence` (the zero value) or `calendar_year_end`. Pick `calendar_year_end` only when
  the legal rule counts from the end of the year (as German `§147(4) AO` does).

- **`SubjectRights`** and **`Messaging`** must name a code in the same unit's `Jurisdictions`. One unit
  owns everything for one code, and the start refuses a set for a code the unit carries no pack for.
- **A `Deadline`** holds a calendar `Period` or a number of `Hours`, never both. A set that declares a
  deadline must name at least one `Instrument` as its source. A kind you leave out gets the GDPR month.
- **A `Document`** has a body, an audience and a kind from the closed sets, and a media type of `text/markdown` or
  `application/pdf`. Two documents under one ID are refused.

Get the legal content right: it is legal content, not a default. Pin it with a test (below).

## Declare an operation under the rules (if you need one)

A unit may also add operations it serves. These are named verbs that `extroutes.go` mounts REST calls on. An
agent tool under the rules (`x-mcp-tool`) also serves them over MCP. `extensions/openchannel` is the worked
example from the main project; copy its shape. Every `openchannel` operation is
`x-agent-access: human-only` today: REST and UI can reach it, and MCP never can. Read
[below](#publish-http-routes-and-their-agent-tools) for which mark your own operation needs.

**The rules live in the contract.** An `extension.Tool` is a **verb and a function**, and nothing more. The
contract operation gives everything else. That is the mark that declares the verb (`x-mcp-tool` or
`x-agent-access`), the tier (or no tier), the Passport scope and the RBAC object. It is also the title, the
text, the version and both schemas (see the next section):

```go
Tools: []extension.Tool{{
	Name:   "openchannel_open", // lower snake_case; must equal an x-mcp-tool OR x-agent-access verb in THIS unit's api/ fragment
	Handle: open,               // omit for a contract-only request: declared, published, answers 501
}}
```

The handler signature carries the capability handle:

```go
func open(ctx context.Context, rt extension.Runtime, in json.RawMessage) (json.RawMessage, error)
```

`rt` is the **only** way a unit reaches the core. The core makes a new one for each call, and it stops
working the moment the handler returns (`extension.ErrRuntimeExpired`). Today it gives `rt.Secrets()`,
`rt.Tx()`, `rt.Caller()`, `rt.Ingest()` and `rt.SyncNow()`. A handler with nobody behind it also gets these system
reads. They are `rt.Deals()`, `rt.Authority()`, `rt.Directory()`, `rt.Activities()`, `rt.SetAside()`,
`rt.Companies()` and `rt.MailContent()`
(see [Read deals and colleagues from a handler](#read-deals-and-colleagues-from-a-handler)).

What the surface will serve, and what it will not:

- **`Handle` decides whether the tool runs.** Leave it out, and the declaration is a request in the manifest
  and nothing more. The route is still mounted and published, and it answers a named **501**. Set it, and the
  start registers the tool into the same registry and access gate the core tools use.

  So its tier and scope
  are checked on every call. The verb must be declared by **your own** unit's contract fragment. If you name
  another unit's verb, you get nothing from it but a 501.
- **A served 🟡 tool declares what it waits on.** `TierConfirmationRequired` is served only when the
  operation names the row its approval is about, under `x-mcp-tool.subject` (see the contract section below).
  Without it, the gate has no place to park the call it refuses. So the start refuses a 🟡 tool that has a
  handler and no subject.
- **No outbound scope on a served tool.** `ScopeSend` and `ScopeEnrich` are refused for a tool with a handler.
  In the rest of the product, outbound work is confirmed first. A 🟢 outbound verb would reach a place no one
  approved. This rule binds only the declaration. A handler is plain Go and could open a socket anyway.

  That is why the set of units is itself the edge of trust; see
  [explanation/extensibility.md](../explanation/extensibility.md). Every unit is reviewed before it is added.
- **`Title` may be left out, but never empty.** A title of only spaces, or one with spaces at either end, is
  refused by the generator. A unit that declares none is listed under its verb. Declare it as
  `x-mcp-tool.title`.
- **You must set `RequestedScope`.** The word list is the closed passport set (`read`, `draft`, `write`,
  `send`, `enrich`). A **served** tool may ask for only `read`, `draft` or `write`, since the two outbound
  scopes are refused above. The passport of a caller must hold this scope, so declare the one the act spends.

**Check arguments yourself.** The declared input schema is a guide for clients. Nothing on this seam checks a
request body against it before your handler runs. Call `extension.DecodeArgs[T]`
(`backend/pkg/extension/args.go`). `Decoder.DisallowUnknownFields` alone leaves four holes. Through each one,
a document that the published schema refuses decides what your handler stores:

| What `encoding/json` does | What the contract says |
|---|---|
| matches field names **in any case**, so `BODY` sets `Body` | `additionalProperties: false` |
| takes a member **twice** and keeps the last one | one member, once |
| takes `null` and leaves the struct at zero | an object is needed |
| reads **one value and stops**, and drops the rest | one document |

Two of those decide *which value* a change writes. Also check anything the database will turn into another type. An
id declared as a bare string reaches the `::uuid` type in PostgreSQL and answers 500. So declare the shape
(`format: uuid` plus a pattern), **and** check it before the transaction.

Count letters with
`utf8.RuneCountInString`, never `len`. JSON Schema's `maxLength` counts letters. A byte count refuses text in
any script that is not ASCII, at a length that the published schema allows.

Refuse a bad argument by returning `fmt.Errorf("%w: <what to do about it>", extension.ErrInvalid)`. The route
answers it as `422 validation_error`, with your sentence as the message. `extension.ErrForbidden`,
`ErrNotFound` and `ErrConflict` map to 403, 404 and 409 the same way. Any other error reaches the caller as a
500.

## Publish HTTP routes and their agent tools

You declare an operation in a **contract fragment** under `extensions/<name>/api/`. The **file name names the
core contract it adds to**. `api/crm.yaml` adds to `backend/api/crm.yaml`, and `api/jobs.yaml` adds to the job
contract. `api/ai-tasks.yaml` adds the unit's AI tasks (see [what an extension can use from the core](../reference/extension-capabilities.md)).
`gen-composition` merges them into `build/composition/api/`. The operator manifest, the generated
client types, the mounted routes and the docs all read the merged document.

The file `ai-task-overrides.yaml` in the same folder changes a core AI site's prompt. It is not a fragment. [How](override-a-core-ai-site.md).

Copy `extensions/openchannel/api/crm.yaml`. These rules fail you if you miss them:

- **Paths start from the `servers` URL**, which already ends in `/v1`. Write `/ext/<name>/inbound`, never
  `/v1/ext/...`. The server puts the base path back when it mounts the route. Written twice, it publishes
  `/v1/v1/ext/...` to every generated client (the `composition` tool refuses it).
- Every path must be under `/ext/<your-unit>/`. Another unit's space or a core path is refused.
- A path may name a record by its id, as in `GET /ext/<unit>/orders/{order_id}`. The part right after the
  unit is fixed, so `/ext/<unit>/{id}` is refused. Declare each id as a parameter with `in: path`,
  `required: true` and a plain schema: text, a number or true/false. The tool takes the id as an argument of
  that name, for any method, so an agent passes it the same way. The same name again in the body or query is
  refused, by `make gen` and with a 422 on a call.
- **Arguments live where the method puts them.** A served extension operation *is* a tool call under the
  rules, so the seam reads its arguments from one place. That is the request body for POST, PUT and PATCH, and
  the query for GET. If you declare them on the other side, the generator fails with a named error. The seam
  would publish that shape to every client, then drop it on every call (`gen-composition/extverbschemas.go`).
  A GET that only reads and takes no arguments is allowed, and one ships: `openchannelReadEndpoint`.
- **`x-mcp-tool` is where the rules live**: `verb`, `version`, `title`, `tier`, `scope`, `description`. The
  `verb` must equal the `Name` of one of your unit's `Tools` entries for the operation to be served. You must
  set `description` (it is the text a model picks the tool by), and `version` too.
- **Every operation declares one of `x-mcp-tool` or `x-agent-access`**, never both and never neither.
  `x-agent-access` is a word list of the core (the header of `crm.yaml` states the same rule for core
  operations). Here it is again, for the one value an extension may declare:

  ```yaml
  x-agent-access:
    access: human-only
    verb: openchannel_open      # still the registry dispatch key — REST invokes it by this name
    version: 1.0.0
    title: Open an inbound endpoint
    description: >-
      Open the calling contact's own inbound endpoint...
  ```

  REST and UI can reach a `human-only` operation, as they can reach a tool verb. Its `verb` still names the
  `Name` of one of your unit's `Tools` entries, so `Handle` still decides whether it runs. It is **never**
  open to MCP or agents. An agent (or buyer) that calls it over REST gets `403 permission_denied`.

  That
  happens before the body is read, before any approval waits, and before any limit is used. It never shows in an agent's `tools/list` or on the operator's
  `GET /v1/agent-tools` page. Use it for a capability that should stay for humans and the UI only.

  The whole surface of `openchannel` is the worked example. It opens or reads an endpoint and makes its signing
  secret. It turns the endpoint off for a time, registers where it sends, and lists messages in and out.

  `x-agent-access` carries **no** `tier`, `scope` or `subject`. Those ask for agent rights, and a human-only
  operation asks for none. So one of them next to `access: human-only` is refused.

  `x-rbac-object` and
  `x-rbac-action` apply as they do for a tool verb. They are **still needed on every method that changes
  data**. With no `RequestedScope` to key that rule on, it keys on `POST`, `PUT`, `PATCH` and `DELETE`. So a
  human-only change still needs something a role document can hold back.
- **`x-rbac-object` and `x-rbac-action`** declare the object grant the caller must hold. The object is
  registered into the RBAC word list that `/me` serves, and must be named `ext_<name>_*`. Declare both or
  neither.
- **`x-rbac-defaults`** gives each system role a starting grant on that operation's object. A unit cannot
  write a role document, so without it nobody can use the unit until an admin ticks its objects:

  ```yaml
  x-rbac-object: ext_notes_widget
  x-rbac-action: read
  x-rbac-defaults:
    admin: [read, create, update, delete]
    manager: [read, create, update]
    rep: [read, create]
    read_only: [read]
  ```

  The keys are system role keys, the values are the four object verbs, and a role with no entry gets
  nothing. The role keys are `admin` (Admin), `management` (`Management`), `manager` (Team Lead), `rep`
  (User), `read_only` (Read-only) and `ops` (Ops / Integrations).

  The start writes an entry once, for each system role whose document has none for the object, and records
  an audit row. It never touches an entry that exists, so a right an admin turned off stays off after a
  restart or an upgrade.

  A role with no entry can mean nobody has decided yet, or an admin decided to give nothing. The start
  cannot tell them apart. So a later version of your unit that adds `x-rbac-defaults` for an object that
  already exists grants those entries on the next start.

  A new installation gets the entries with its roles. Custom roles are never filled. A read seat that
  holds `create` still cannot write, because the seat's limit still applies. Operations that share an
  object may each carry the block, and the blocks must match.

  `make gen` and the start refuse a block on an operation with no `x-rbac-object`. They also refuse a key
  that is not a system role, and an action outside the four verbs.
- **A 🟡 operation declares what it waits on**, under `x-mcp-tool.subject`:

  ```yaml
  x-mcp-tool:
    verb: forget_note
    tier: confirmation_required
    scope: write
    subject:
      arg: note_id            # the argument carrying the row's id, as a uuid string
      table: ext_openchannel_inbound   # the unit table that row lives in
  ```

  A call that needs a confirm first is refused and **parked** as an approval. An approval is about a
  *thing*. The inbox shows the row, the approval rights come from it, and the user who answers must be someone
  who may see it. Core verbs answer that from the record they name.

  Your operation names nothing the core
  knows about. So you say which argument carries the id of the subject, and which of your own tables the row
  is in. `arg` must be a field your own request schema declares. `table` must be inside your unit's own space:
  a unit may put its own rows before a human, and no others.

  To decide one of your waiting calls, a user needs **the grant the operation itself is gated on**. So a 🟡
  operation must also declare `x-rbac-object` and `x-rbac-action`. If it does not, any seat that can see the
  inbox could approve it.

  A 🟡 operation with **no handler** needs no subject: it publishes a route that answers 501 and waits on
  nothing. The start refuses one that your unit *serves* without one.
- **Schemas are written out in place.** There is no `$ref`, at any level. The `composition` tool does not follow
  references. It sends out the request and response schemas it reads, as they are, as the input and output
  schemas of the MCP tool.

  A client has no document to follow a reference in. So a model would see a
  reference it cannot follow as the shape of the arguments. A field *named* `$ref`, and a `$ref` inside
  `example`, `default`, `const` or `enum`, are data, and are allowed.
- **The 200 body is your own schema.** The agent path wraps results in an envelope under the rules. The REST
  route takes the result out again, so a client gets what your `responses.200` declares. Do not declare the
  envelope. The registry wraps your schema for agents too, so a declared envelope would show the envelope to a
  model as the answer.
- **A fragment adds a node.** It never writes over one. Two units may not point at one JSONPath. A target must
  land under `$.paths`, `$.components.schemas`, `$.kinds` or `$.tasks`. The node added right under one of
  those must be a **mapping**.

  A plain value at `$.paths['/ext/u/thing']` publishes a `path item` that is a
  string. A YAML alias in any part of an `update` is refused. It points inside your fragment, and the merged
  document has no anchor to match it.

## Own tables: `migrations/`

Ship `extensions/<name>/migrations/NNNN_name.up.sql` and a matching `.down.sql`, then **embed them**:

```go
//go:embed migrations
var migrations embed.FS

func New() extension.Extension {
	return extension.Extension{
		Name:       "<name>",
		Version:    "1.0.0",
		Migrations: migrations, // ← WITHOUT THIS LINE THE SQL NEVER RUNS
	}
}
```

> ### ⚠️ The field is what runs
>
> `make check-ext-migrations` and the check for names used twice read the **folder on disk**. `cmd/migrate`
> applies the **file system inside the binary**. Without the `Migrations:` field, the SQL is checked and never applied. The
> table is then missing at the first query.
>
> The generator, `gen-composition`, **refuses** three shapes:
>
> - a unit that ships `migrations/` and declares no `Migrations` field;
> - a `Migrations` field that does not name a value at the package level;
> - a value whose `//go:embed` line does not cover `migrations/`. That includes `//go:embedmigrations`. It
>   has no space where Go needs one, so it is a plain comment that leaves the file system **empty**. It also includes
>   a line that points at some other folder.
>
> It cannot prove that the bytes reaching `cmd/migrate` are the bytes the gate applied. An embed may cover more
> than `migrations/`, and a reader of the source cannot see an `fs.FS` built at run time. So add the
> `//go:embed` line and the `Migrations:` field **in the same commit**. Confirm with `make migrate` and
> `\dt ext.*` that your table exists.

What the SQL must do. `make check-ext-migrations` holds this. It applies your migrations as a new role with
only the rights it needs, against a database it removes after. Then it reads the catalog again.

- Create tables only in the `ext` schema, named `ext_<name>_<table>`. Every installed unit shares the schema,
  so the name start keeps two units apart.
- Carry no workspace column, no row-level security and no policy. An installation holds one company, so such a
  filter would separate nothing, and the gate refuses all three.
- `GRANT SELECT, INSERT, UPDATE, DELETE ... TO margince_app`: all four on every unit table, and only those.
  No unit verb sends a `TRUNCATE`, and `REFERENCES` and `TRIGGER` are refused too. A table granted nothing would pass a check that asked only for "nothing outside the list". It would then answer
  `permission denied` at the first handler call, so the gate needs all four.
- Touch nothing in `public`. The new role holds nothing there at all, so a `REFERENCES` key out of `ext` is refused.
  A key to a core table takes a lock on core writes, and can refuse a core delete for good after that.

**Write core records through the port.** Never write them in SQL. `tx.Core()` is the way, under the rules,
to the product's own records. `tx.Core().Activities().Create(…)` files an activity through the same write path
the HTTP surface uses.

The call is checked against the live rights of the caller. A subject they cannot see gets
`ErrNotFound`. The write is audited, published as an event, and marked as your unit's.

All of that happens inside the transaction your own row is in, so the two commit together or not at all.
`backend/pkg/extension/crm` holds the shapes it takes and returns.

**Read core records through the same port.** `tx.Core().Deals()`, `Companies()`, `Signals()`,
`Activities()` and `CustomFields()` read under the rights of the user who made the call. A tick or a delivery
has no caller and gets `ErrForbidden`. The verbs, filters and caps are in
[read-core-records-from-an-extension.md](read-core-records-from-an-extension.md).

Plan for two cases where the core refuses. A scheduled job tick gets `ErrForbidden`. It runs as your unit, with no caller whose
rights a core write could be checked against (your own tables stay open to writes).

Custom fields are refused,
not dropped. Plan the grants too. Filing needs the caller to hold your unit's object and the core `activity`
one, and nothing declares that pair yet.

**Your SQL names only your own tables**, in your tests too. `rt.Tx()` runs each statement as the `ext_runtime`
database role, which holds the `ext` schema and nothing on core tables. A statement that names `contact` is
refused with `extension.ErrCoreTableRefused`. Reach core records through `tx.Core()`, the read calls and `Ingest`.

Each call takes one statement. A string of statements, such as `RESET ROLE; DELETE ...`, is refused.

The role guards against errors by trusted first-party units. It does not stop unit code that means harm. One
statement can switch back to the login role and run a query string, and the check after it does not see that.
So the static check below also refuses role changes (`SET ROLE`, `RESET ROLE`, `set_config('role', …)`) and
`DO` blocks. It refuses `EXECUTE`, `PREPARE`, `CREATE FUNCTION` and functions that run a query string, such as
`query_to_xml`.

A separate database login for each unit would make the limit hold against such code. Core has none
([issue 628](https://github.com/margince/margince/issues/628)).

`ErrCoreTableRefused` also appears when the role holds no rights on one of your own tables. That happens when a
role other than the migrate role (`margince_owner`) created the table, because only its tables get the rights
by default. A missing `ext_runtime` role shows as a different error that starts with
`unitsql: confining the unit's SQL`. Fix a missing role with `make db-init`. Fix missing rights by applying
your migrations as the migrate role.

The role is the same for every unit, so the database lets your SQL name another unit's `ext` table. Only the
static check below stops that. `TestExtensionSQLNamesOnlyTheUnitsOwnTables`
(`backend/gates/extensionsqlscope_test.go`) also tells you earlier: it reads **every `.go` file your unit ships**. It follows the string
values that a table name is written through in most cases, and refuses a table outside `ext.ext_<name>_…`.

A unit
test that seeds a core table fails the same check. Name the schema: `ext` is on no `search_path` the app
connects with. So a bare `ext_openchannel_inbound` names a *public* table you do not own.

Keep the name in a
constant. A name built at run time is a finding too, because a reader that cannot see the table cannot check
it. This guards against errors, not attacks. See `what the tier does not protect against` in
[extensibility.md](../explanation/extensibility.md).

A vendor API may take a query in its own language that reads like SQL, such as `SELECT * FROM Invoice`. That
string goes to the vendor, not to the database. Put `//margince:vendor-query <where it goes>` on its line or the
line above it, and the check skips it. A marker with no reason is a finding.

**A new migration is a new file**, even for an index. `dbmigrate` keys on the version. So a line added to an
applied `0001` runs only on installations that do not need it (a new one). It never runs on the ones that
do. `extensions/openchannel/migrations/0003_drain.up.sql` is the worked example. What it adds belongs to
tables the earlier files created, and it is still its own file.

**Index what your reads sort by.** Until an index covers that order, a list that reads the newest first and
limits the page is a full scan. It also sorts every row the unit has ever written. That is no problem at the size a
unit starts at, and it is at the size it reaches.

## Declare the personal data in your tables

Every table the unit creates needs one entry in the `Privacy` field. The core's eraser, subject export and
merge check read it. Your unit never runs an erasure of its own, and never writes the audit entry for one.

```go
Privacy: []privacy.Table{{
	Name:      "ext_<name>_note",
	Links:     []privacy.Link{{Column: "activity_id", Record: privacy.Activity}},
	Personal:  []string{"body"},
	Retention: jurisdiction.CommercialCorrespondence,
	AgeColumn: "received_at",
}},
```

| Field | What to put in it |
|---|---|
| `Links` | The columns that hold the id of a core record: `contact`, `lead`, `company` or `activity`. |
| `Personal` | The columns the core clears on erasure and serves in a subject export. See [what clearing does](#what-clearing-does). |
| `Retention` | One of the core's own classes. A unit cannot add one. A retention sweep keeps a row as long as the class requires. |
| `AgeColumn` | The `timestamptz NOT NULL` or `date NOT NULL` column a retention sweep counts from, to tell how old a row is. A table with personal columns must name one. A foreign key that names such a table, or a table its delete reaches, must be `ON DELETE CASCADE`. |

A row belongs to a subject when one of its links names the subject. Erasure and export find rows by
`contact`, `lead` or `activity`. A `company` link only feeds the merge check, so a table with personal columns
needs one of the other three.

The merge check refuses to merge away a record that a link names. Declare the same column in the unit's
`Reach` field, and the merge moves it to the record that stays instead. The merge audits each row it moves
by its id. So a table in `Reach` needs a `uuid` column named `id`, NOT NULL and unique, or the boot refuses
the unit. `fixtures/extensions/crm-hello`
declares its note table in both.

A table with no `Links` and no `Personal` columns declares that it holds no personal data. A table with
personal columns or an `AgeColumn` needs a `uuid` column named `id`.

### What clearing does

A column that can hold NULL (no value) is set to NULL. A column that must hold a value is set to the empty
value of its type:

| Column type | Cleared to |
|---|---|
| `text`, `varchar` | `''` |
| `bytea` (binary data) | an empty `bytea` |
| `jsonb` | `{}` |
| Any other type | The boot refuses it |

A `CHECK` that refuses the empty value fails the erasure. So let a personal column hold NULL.

The core, not the unit, writes the audit entry. It writes one `anonymize` entry and one event for each row it
clears.

At start-up the core compares the declaration with the migrated schema and refuses to boot on a mismatch.
Once the installation is set up, it also records a hash of the declaration against the unit's `Version`.
A changed declaration then needs a new version. `TestEveryExtensionTableHasAPrivacyDeclaration` checks the schema
half from source. [Extension privacy and
retention](../reference/extension-privacy-and-retention.md#what-core-does-with-extension-rows) says what core does with a declaration.

## Own secrets

Declare what you will use, then reach it through the `Runtime`:

```go
Secrets: []extension.SecretsRequest{{Key: "signing", Scope: extension.SecretScopeWorkspace}},
```

```go
key, err := rt.Secrets().Get(ctx, "signing") // errors.Is(err, extension.ErrSecretNotFound) when absent
```

A declaration grants and stores nothing; it is a request written in the manifest. Keys are your unit's own bare
names, and the core keeps them apart from other units. No method takes another unit's name.

## Own a screen: `frontend/`

Ship `extensions/<name>/frontend/package.json` and the module it names. The package may use only packages
the main app already ships. Each runtime or peer package must be a dependency of `frontend/` in the
tracked `pnpm-lock.yaml`. Declare it at the range the main app declares, or at its locked version.

No
license check exists yet for an extension's own packages, so the generator refuses any other package. It
also refuses `optionalDependencies`, and allows `devDependencies`. The unit installs in the generated
workspace under `build/composition-frontend/workspace/`, which `make composition` writes. Each package is
pinned there to the main app's locked version.

```json
{
  "name": "@margince-ext/<name>",
  "private": true,
  "type": "module",
  "main": "screen.tsx",
  "peerDependencies": {
    "@margince/frontend": "workspace:*",
    "@tanstack/react-query": "^5.101.4",
    "react": "^19.2.0"
  }
}
```

The generator refuses a package that breaks any of these four rules. Otherwise each one would fail at run
time, with an error that does not point at the cause:

- **`@margince-ext/<name>`, matching the folder.** One workspace holds every unit that is on. So a shared name
  is two members that claim one name, and pnpm uses the last one it reads.
- **`private: true`.** A workspace member that is not private is one `pnpm publish -r` away from a public
  registry.
- **`main` names a module inside your `frontend/`**, and its **default export** is the screen. The path must be
  relative, and the check makes sure the file is inside your folder, not only that it exists. The import gate
  scans every folder named `frontend` under `extensions/`, at any level. A `main` of `../elsewhere/screen.tsx`
  would put your shipped code outside the one check that holds the line between unit and core.
- **React, `react-dom` and `@tanstack/react-query` are peer packages.** List them as peer packages only. Each
  keeps state the host owns (the hook dispatcher of React, the `QueryClient` of `react-query`). A second copy is a
  second, empty one.

  This rule fails at *run time* if you get it wrong. Hooks then fail with a message that
  names no unit and no cause. Or the first `useQuery` reports no `QueryClient` on a page that clearly
  has one.

**Import the core only through `@margince/frontend/<subpath>`** (`design-system`, `api`, `app`), as
`frontend/package.json` publishes them in its `exports` map. That map is this side's
`//margince:extension-surface`. The Go tier gets its edge from the compiler, and a bundler gives none. So
`frontend/census/rules/ext-imports.census.ts` is the edge. It refuses a relative path that leaves your unit, and a path that `exports` does not publish. It also
refuses any bare package name your own `package.json` does not declare.

`devDependencies` count for test files only, so a screen cannot pull a test runner into the bundle.

**Name your page in one level-1 header.** The app shell makes the page's `h1` for a core screen. It *steps
back* for a unit, because the shell has no title key for a route the core does not own. So the top
`<SectionHeader …  level={1} />` of your screen is the page's heading.

Every header under it stays at the
default `2`. If you leave the top one at the default, your page ships with no heading a reader can go to.

**Your `Secrets` scope places your screen under Settings.** Your default export lives at `#/ext/<name>`. It is
the unit's setting page. No drawer row leads to it unless you also declare an app (see
[Show an app in the home side drawer](#show-an-app-in-the-home-side-drawer)). Turning on a unit gives an
installation something to set up. It is listed in Settings, on the page that already holds the kind of key you
asked for:

| Your declaration | Where the unit is listed | What the page means |
|---|---|---|
| `Scope: extension.SecretScopeUser` | Settings → Connections | one user's own account in some place; no one else sees it |
| `Scope: extension.SecretScopeWorkspace` | Settings → Integrations | the installation's shared key, kept by an operator |
| no `Secrets` at all | no page | nothing to set up, so nothing to list; `#/ext/<name>` still routes |

The unit's card under Settings, Extensions says "Ready" or "Needs setup". It needs setup while a workspace-scoped key
you declare holds no value, or while an `OAuthApps` entry has no stored client. User-scoped keys never count.
`GET /v1/extensions` names the missing items in `setup_missing`; nothing about it is stored.

This has two results. **A unit declares one scope**: secrets that cover both are refused at `make gen`. A unit
that is half one user's own account and half the installation's has no single page.

Either way of choosing
hides one half from the one who holds the other. Make two units if you need both. And **the settings row grants no
rights**: it carries no grant of its own.

Your screen still gates itself
on the object it declares. Settings → Integrations is also gated on the grants its own cards ask for.

The design-system gates scan your unit as they scan the core. The script gates run in the `fe-ds-gates` lane
(`ds-purity`, `font-lock`, `icon-lint`, `ds-spacing`, `ds-spacing-roles`, `space-tokens`). The gates that read
the AST run inside `fe-unit`: `native-controls`, `ext-imports`, and the action-row gate
(`frontend/census/rules/actionrow.census.ts`). That last gate holds a unit's rows of two or more buttons to
`gap: var(--gapActions)`, like any other.

**Copy text with `useClipboardCopy`** from `@margince/frontend/design-system`. A gate
(`frontend/census/rules/clipboard-spelling.census.ts`) refuses `navigator.clipboard` in a unit as in the core.

**Test your screen next to it.** `make fe-test-ext` runs a `*.test.tsx` under your `frontend/`, and
`make check-fe` calls it. It is a second `vitest` lane (`frontend/vitest.ext.config.ts`), separate from the core
one. A unit screen reads its text through the merged catalog, and calls routes that exist only in the merged
contract. So its tests pass only against a composed tree, and the lane composes first.

Declare `vitest`,
`@testing-library/react` and the like in your own `devDependencies`. The import gate lets a test file reach
them, and keeps shipped code from doing so.

**Ship your text with your screen.** Put one flat JSON object per language in `frontend/i18n/<locale>.json`,
keyed `ext<CamelUnit>.`, for example `extOpenchannel.endpoint.enabled`. `<CamelUnit>` starts each part between
one hyphen and the next with a capital letter. A part that starts with a number gets an `_` before it
(`crm-2-x` → `extCrm_2X.`).


So two different unit names can never give one start: `foo-1` and `foo1` would
otherwise both claim `extFoo1.`. The `composition` tool merges them into the one catalog, so `useT()` finds your
keys and the core's in the same way.

Give **every** language the installation ships (`en`, `de`, `vi`),
or the generator refuses. A reader of the missing one would get an empty screen. Keys outside your space are
refused too: your own copy never writes over core text. To change core wording, use an override, below. The steps alone are in [override-core-wording-from-an-extension.md](override-core-wording-from-an-extension.md).

### Show the screen on another origin's page

A browser extension's panel can embed your screen in an `<iframe>`. Point it at `/embed/#/ext/<name>`. On
that path the web app draws your screen and nothing around it: no menu, no command palette and no
onboarding. Any other address on `/embed/` reloads at `/`, so an `<iframe>` can never show a core screen.
A reader with no session sees a card that opens Margince in a new tab. A provider sign-in does not run
inside an `<iframe>`, so they sign in there and come back.

The web image refuses to be embedded until the operator allows an origin. Its nginx reads every
`/etc/nginx/margince/*.conf` in the `/embed/` location. One line allows one origin:

```nginx
set $embed_ancestors "chrome-extension://<extension id>";
```

In the release's Compose files, mount a folder at `/etc/nginx/margince` in the `web` service. The value
goes into that page's `frame-ancestors`. List several origins with spaces between them. Every other page
keeps `frame-ancestors 'none'` and `X-Frame-Options: DENY`.

The session cookie is `SameSite=Strict`, so a browser sends it to the `<iframe>` only when it counts the
page as same-site. Chrome does that for an extension page with host permission for the Margince origin.
A plain web page on another site gets the sign-in card each time. The `<iframe>` and its host send each
other messages with `postMessage`. Accept a message only when `event.source` is `window.parent`, and
answer to `location.ancestorOrigins[0]`.

## Override core wording

An installation can change the text of the screens without forking core, for example "Deal" becomes "Opportunity". Put one flat
JSON object per language in `frontend/i18n-overrides/<locale>.json`, in a folder of its own, apart from
`frontend/i18n/`. The keys are core keys, named as in the core catalog.

```json
{ "nav.deals": "Opportunities" }
```

| Rule | What happens |
|---|---|
| An override may cover only some languages | A language with no file keeps core's wording. |
| The files are the declaration | `make gen` reads them from every enabled unit. There is no runtime or admin editing. |
| A key that core does not have | `make gen` refuses it and names the key. |
| Two units override one key in one language | `make gen` refuses it and names both units. |
| Any core key | All can be changed: consent, erasure, approval and sign-in wording included. |

`translate()` looks in the overrides first, then the core catalog, then your own copy.

Two gates in `frontend/src/i18n/overrides.test.ts` fail the frontend test lane. One fails when an override drops a
part that core's text has, such as `{count}`. The other fails when an override gives one count form of a key
(`_one`) and not every form core has for it (`_other`).

The installation owns the wording of every key it overrides. Core does not carry its later changes into that
key. Check your overrides when you upgrade core.

Limits:

- **Grammar is yours.** A new word can need another article, case or count form. The gates check the parts and count
  forms, not whether the sentence reads right.
- **Longer text can break a layout.** Buttons and table headers do not grow without limit.
- **An override can go stale.** If core changes what a key means, your text still says the old thing.

Not covered: renaming a record type itself, AI prompts, agent tools, text the backend writes, the offline page and the
docs. An override changes frontend wording only.

## Show an app in the home side drawer

A unit with a screen can also ask for a row in the home side drawer, with its own icon and name. Declare one
`extension.App` on the `Extension`. A unit has at most one:

```go
App: &extension.App{
	Icon:   extension.IconPlug,
	Label:  "extOpenchannel.title",
	Group:  extension.AppGroupWork,
	Object: "ext_openchannel_endpoint",
	Export: "OpenchannelApp",
},
```

| Field | What it means |
|---|---|
| `Icon` | An icon from the same short list an entry uses (`extension.EntryIcons()`) |
| `Label` | A copy key from your own `frontend/i18n/` files. The generator refuses one that is missing from a language |
| `Group` | The drawer heading the row sits under: `AppGroupRecords`, `AppGroupWork` or `AppGroupIntelligence` |
| `Object` | The RBAC object a reader needs `read` on. It must be one of your own objects that one of your operations gates on |
| `Export` | The named export of your frontend package that draws the app |

Your frontend package exports the app by name, beside the default export that stays your setting page:

```tsx
export function OpenchannelApp() {
  return <OpenchannelScreen />;
}
```

The app opens at `#/app/<name>`, inside the home layout, with no Settings path above it. The setting page stays at
`#/ext/<name>`. A unit with no default export still gets the published-operations card there.

| Address | What it draws | Where it is offered |
|---|---|---|
| `#/app/<name>` | the named export `Export` | a row in the home side drawer, under `Group` |
| `#/ext/<name>` | the default export, or the card of published operations | Settings, on the page that matches your `Secrets` scope |

A reader without `read` on `Object` sees no row, and the address answers the unknown-page card. The drawer and
the route ask the same question, so they cannot disagree. The app links to its setting page, and the unit's row in
Settings links to the app. A unit that declares no app works as before. The reason the drawer may carry a
unit is in [explanation/extension-apps-in-the-drawer.md](../explanation/extension-apps-in-the-drawer.md).

## Change Home

A unit can hide, move or add a section of Home, or swap the whole screen, with a reason for each change. Declare
one `extension.Home` on the `Extension`, with the unit's changes or its one swap. The core draws each part with
its own loading and failure handling. It fences an added section or a swap by the unit's RBAC object. A hide or a move applies to every reader. The steps and the limits are in
[tailor-home-from-an-extension.md](tailor-home-from-an-extension.md).

## Offer an entry on a core screen

A unit with a screen can ask for a button on a core screen that opens it. Declare one `extension.Entry` per place:

```go
Entries: []extension.Entry{{
	Slot:   extension.SlotContactHeader,
	Label:  "extVisitLog.open",
	Icon:   extension.IconClipboardList,
	Target: "report",
	Object: "ext_visit_log_report",
}},
```

`Slot` names the place. The list is `extension.EntrySlots()` in `backend/pkg/extension/entry.go`:

| Slot | Where the entry shows |
|---|---|
| `extension.SlotLogActivity` (`log_activity`) | The Log activity form, under the fields. A form opened as Add task leaves it out. |
| `extension.SlotContactHeader` (`record_header.contact`) | The verb row of a contact page, after Log activity |
| `extension.SlotCompanyHeader` (`record_header.company`) | The verb row of a company page, after the booking verb |
| `extension.SlotDealHeader` (`record_header.deal`) | The verb row of a deal page, after Log activity |
| `extension.SlotContactMark` (`record_mark.contact`) | A small note in the verb row of a contact page, right after the unit's header buttons. Not a button. |
| `extension.SlotCompanyMark` (`record_mark.company`) | A small note in the verb row of a company page, right after the unit's header buttons. Not a button. |
| `extension.SlotDealMark` (`record_mark.deal`) | A small note in the verb row of a deal page, right after the unit's header buttons. Not a button. |

The core draws every entry in a header or form slot as the same plain button, with the icon first and then the
label. An entry in a `record_mark.*` slot is a small label instead, with the icon first, and pressing it
does nothing. Use a mark for a note. To show a value, use a custom field on the record. The unit supplies these
fields and nothing more:

- **`Label`** is a key from your own `frontend/i18n/<locale>.json`. `make gen` refuses a key outside your
  `ext<CamelUnit>.` space, or one that is missing from any of `en`, `de` and `vi`.
- **`Icon`** is one of the `extension.EntryIcons()` icons: `IconClipboardList`, `IconFileText`, `IconMapPin`,
  `IconCamera`, `IconCheckSquare`, `IconMessageSquare`, `IconPlug`.
- **`Target`** is one part of the path under your screen, or empty for the screen itself. A mark opens nothing, so
  its target only tells two marks of one slot apart.
- **`Object`** is one of your RBAC objects. The entry shows only to a reader whose role grants `read` on it. A
  mark carries only your fixed label, never a value from the record, so a reader who may not read your data never
  sees it. `make gen` and the start both refuse an object that none of your operations gates on.

Two entries in one slot must have different targets.

A press opens `#/ext/<name>/<Target>?record_type=<type>&record_id=<id>`. The type is `contact`, `company` or `deal`
on a record page. In the Log activity form it is the record the form was opened on. Read both with
`useEntryContext()` from `@margince/frontend/app` and fill in your form:

```tsx
const { view, record } = useEntryContext();
// view is "report"; record is { type: "contact", id: "…" }, or null
```

`record` is null when your screen was opened some other way, so the screen must work without it. A reader can type the query by hand. So check that the record exists, and that the reader may
see it, as for any other id.

The registry the SPA reads is generated from the enabled set, so removing the unit removes its entries. Nothing in
the core names a unit. `extensions/openchannel` declares a contact header entry.

## Declare settings an admin can change

A unit that needs a value an admin sets does not build a settings screen. Declare one `extension.Setting` per value, and the core shows it on the unit's card under Settings, Extensions:

```go
Settings: []extension.Setting{
	{Key: "live", Label: "Send for real", Hint: "Off keeps every message a draft.", Kind: extension.SettingSwitch},
	{Key: "region", Label: "Region", Kind: extension.SettingText, Initial: "eu-west"},
},
```

| Field | Meaning |
|---|---|
| `Key` | The name inside the unit: lower-case letters and digits joined by single hyphens. Two settings of one unit cannot share it. |
| `Label` | The name the admin sees. Required, one line, up to 60 characters. Shown as written, in one language. |
| `Hint` | What the setting does. Optional, one line, up to 200 characters. |
| `Kind` | `extension.SettingSwitch` holds `true` or `false` and starts `false`. `extension.SettingText` holds one line of up to 200 characters and starts empty. |
| `Initial` | The value before an admin changes it. Optional. The `Kind` must hold it; left out, a switch starts `false` and a text starts empty. |

Only an admin sees these settings, and only an admin can change them. Each change is saved with an audit row, like any installation setting. `make gen` and the start both refuse a declaration that breaks the table above, and the generated manifest lists the settings.

An admin changes them with `PUT /v1/extensions/{name}/settings`. Send `overwrites_edited_fields` and a `declared` list of `key` and `value` pairs, for example `{"overwrites_edited_fields": false, "declared": [{"key": "region", "value": "eu-west"}]}`. A setting left out of the list keeps its value. A key the unit did not declare, or a value its kind cannot hold, is a 422 and saves nothing. A switch value is the text `true` or `false`.

A saved value wins over `Initial` from then on, across restarts and new versions of the unit. A new `Initial` reaches only a setting no admin has saved.

The core stores the values and does not hand them to the unit's code. Only core code reads them.

## Declare a company type

Core gives a company a fixed list of types, such as `customer` and `supplier`. A unit that needs one more declares it, and sets it on a company. The unit's types are kept apart from core's: they come back in `extension_relationship_types`, and core's `relationship_types` stays the closed list.

```go
CompanyTypes: []extension.CompanyType{
	{Type: "reseller", Label: "Reseller"},
},
```

| Field | Meaning |
|---|---|
| `Type` | The short name: lower-case letters and digits, joined by single `_` marks. A unit cannot declare one name twice. |
| `Label` | What a screen shows for the type. Required, in English. |

The stored value is `ext:<unit>:<type>`, for example `ext:acme-pack:reseller`. The core builds it from the unit's own name, so two units can each declare `reseller` and neither can set the other's. `make gen` and the start both refuse a declaration that breaks the table above, and the generated manifest lists the types.

Set the types on a company with `Core().Companies().SetExtensionTypes(ctx, companyID, []string{"reseller"})`. Name the short types. The call replaces the types your unit holds on that company and leaves the types of other units alone. An empty list removes your own. A name you did not declare is `ErrInvalid`. It is a write, so a scheduled job gets `ErrForbidden`, and the caller needs the permission to update the company, like any other edit.

A user or an agent can also set a declared value with `PATCH /v1/companies/{id}`, in `extension_relationship_types`. A value that no unit declares is refused with a 422 on that field and the code `invalid_enum`. A company that already holds a value keeps it when its unit is later removed, and a save that does not change it is accepted. `GET /v1/company-types` lists every declared value with its label, for any signed-in user. The company list takes a declared value in `extension_relationship_type`. The `relationship_type` filter stays core's own list.

## Declare a language

Core ships German, English and Vietnamese. Each column that holds a language, such as the language of a consent notice, points at the `language` table. So a typo cannot be stored. A unit that works in another language adds it with no core migration.

```go
Languages: []extension.Language{
	{Code: "ar", Label: "Arabic"},
},
```

| Field | Meaning |
|---|---|
| `Code` | A lower-case two-letter ISO 639-1 code. A code core already ships is refused. |
| `Label` | The language's name in English. Required, at most 120 characters. |

The start writes each declared language into the table before anything serves. It refuses a bad declaration with a message that names the unit. Two units may declare the same code. The row stays when a unit is removed, because stored rows still name it.

A declared language does not change the screens. They show English for a language with no words of their own. An offer, a product text or a legal entity takes a language only if core ships it or a unit declares it.

## Declare a record kind

A unit that keeps records core does not know, such as a ledger account, can declare them as a record kind. Core then
lets a user tag the record, put it on a Shortlist and see it in the audit log. A role holds no right on a kind unless the declaration or an admin gives it. The rows stay
in your own table.

```go
RecordKinds: []extension.RecordKindDeclaration{{
	Kind:        "ledger_account",
	DisplayName: "Ledger account",
	Table:       "ext_finance_demo_ledger_account",
	Fields:      []extension.RecordKindField{{Name: "account_code", Label: "Account code"}},
	NaturalKey:  []string{"account_code"},
	Defaults:    []extension.RbacDefault{{Role: "admin", Actions: []extension.RbacAction{extension.RbacRead}}},
}},
```

| Field | Meaning |
|---|---|
| `Kind` | The short name: a lower-case letter, then lower-case letters, digits or `_`, up to 32 characters. The stored name is `ext:<unit>:<kind>`. |
| `DisplayName` | What a screen calls one record. Required, in English. |
| `Table` | Your own table, `ext_<unit>_<name>`. It needs an `id uuid` primary key and an `archived_at timestamptz` column. Give `margince_app` the same four rights as on any unit table (see the table rules above), because core reads it with that role. |
| `Fields` | The columns that make up a record, each with a label. Every one must exist in the table. A field may list `Options`, a short list of allowed values. A filter then offers them as a list of values and refuses any other value, and the boot and `make gen` refuse a blank option or one that is listed twice. |
| `NaturalKey` | The fields that name one record. The table must hold a unique index over these columns and no others, and the index must cover every row. |
| `Defaults` | Starting rights per system role. Leave it out and every role is refused until an admin ticks the kind's object. |
| `DeletePolicy` | `extension.DeleteArchiveOnly` (the default) or `extension.DeleteErasable`. |
| `View` | Optional. The name of the page under your screen that shows one record of the kind, such as `room-page`. A notice about a record of the kind opens `#/ext/<unit>/<view>`, with `record_type` and `record_id` in the query. Leave it out and the notice opens your screen itself. Read both in the screen with `useEntryContext`. |
| `OwnerColumn` | Optional. The `uuid` column that holds the member who owns a row. Core then shows a reader the rows their role's own, team or all row scope allows, as for deals, and a row with no owner to every reader. Leave it out and the `read` right on the kind shows every row. Core's readers apply the scope. Your unit's own routes read the table with your own SQL, so apply the scope in that SQL too. |

The kind is gated on the RBAC object `ext_<unit>_<kind>`. The unit's hyphens become `_` in that name. Before core links,
tags or lists a record, it checks the `read` right and a live row inside the kind's row scope. A caller without the right gets `404`. The start
refuses a declaration that breaks the table above.

Ship these indexes in the unit's migrations, because core's reads over your table use them:

| Read | Index the table must hold |
|---|---|
| Search | A text search index over the lower-cased title column: `CREATE INDEX ON ext.<table> USING gin (lower(<title>) public.gin_trgm_ops)`. The title column is the `LabelField` of the `Timeline`, or else the first `NaturalKey` field. |
| History, for each entry of `Timeline.Subjects` | An index whose first column is the subject's `Column` and whose second is the `AtColumn`: `CREATE INDEX ON ext.<table> (<column>, <at column>)`. |
| Row scope, when `OwnerColumn` is set | An index whose first column is the owner column: `CREATE INDEX ON ext.<table> (<owner column>)`. |

Each index covers every row, so give it no `WHERE`. The service reports itself unready while your table, a column,
the unique index or one of these indexes is missing. It does the same while such an index is not valid, as after a
failed `CREATE INDEX CONCURRENTLY`.
The message names the statement that adds a missing index. It does the same while `margince_app` holds fewer than the
four rights on the table.

`GET /v1/record-kinds` lists the kinds a seat may read. The reference page
[extension record kinds, links, signals and reports](../reference/extension-record-kinds-links-signals-and-reports.md#extension-record-kinds-and-link-registry)
says what core does with a kind today, and what it leaves out.

### Show a kind's rows in a record's History

Add `Timeline` to the declaration and the rows of the kind that reference a contact, company or deal show in that
record's History tab. You name three things and core builds the entry. You write no timeline code.

```go
Timeline: &extension.RecordKindTimeline{
	LabelField: "account_code",
	AtColumn:   "posted_at",
	Subjects:   []extension.TimelineSubject{{Entity: "company", Column: "company_id"}},
},
```

| Field | Meaning |
|---|---|
| `LabelField` | A declared field. Its text is the entry's title. An empty value shows the kind's `DisplayName`. |
| `AtColumn` | A `timestamptz` column in your table. It places the entry in time. A row with no value there is left out. |
| `Subjects` | One entry per core record a row can reference: `Entity` is `contact`, `company` or `deal`, and `Column` is the `uuid` column that holds that record's id. Each record kind may appear once. |

An archived row is left out. A reader sees an entry only with the `read` right on the kind, and only on a record the
reader may see. Core reads at most 50 rows per kind, newest first.

Signals of your own kinds (see [Declare a signal type](#declare-a-signal-type)) show in the same History. They need no
declaration. They must be about a contact, company or deal. A reader sees one only inside the signal row scope.
`GET /v1/extension-history` serves both; the History tab merges them with the activities in time order. The Changes cut
stays the record's own field changes.

### Find a kind in search, lists and saved views

A declared kind needs no extra code to show up in search or to be listed and filtered. Core reads your declaration.

| Where | What core does with the kind |
|---|---|
| `GET /v1/search` | Takes `ext:<unit>:<kind>` in `types`, and returns matches of that `type`. The title is the `LabelField` of the `Timeline`, or else the first `NaturalKey` field. A match carries no text from the record. A seat with no `read` right on the kind gets no match of it. An archived row is never a match. |
| `GET /v1/filters/vocabulary` and `POST /v1/filters/preview` | Take the kind as `resource`. A declared field is a text field, or a list of values when it lists `Options`. A preview shows `id` and the declared fields as columns. |
| Lists | A Shortlist or a Live List takes the kind as its `entity_type`. A member of another type is refused with `entity_type_mismatch`. |
| Saved views | Take the kind as `resource`. A kind no unit declares is refused. |
| Filters screen | Offers each kind the seat may read after the four core record types. |

`GET /v1/search` without `types` searches every kind the seat may read, yours included. The agent
search tool and the AI lookups keep to core's types.

Search takes an optional `exclude_ids` list of record ids, of any type. Those records are dropped before ranking, so a
page stays full and `types_with_more` counts only what is left. The agent tool `search_records` takes the same
argument. The list members endpoint has no such parameter. It takes `entity_id`, which keeps only the ids named.

## Declare a report count or breakdown

A unit can add a number to Reports. A count says how many live records a population holds. A breakdown splits
that count by one field.

```go
ReportCounts: []extension.ReportCount{{Name: "ledger_accounts", Label: "Ledger accounts", Population: "ledger_account"}},
ReportBreakdowns: []extension.ReportBreakdown{{Name: "by_name", Label: "Ledger accounts by name", Population: "ledger_account", By: "name"}},
```

| Field | Meaning |
|---|---|
| `Name` | The short name, written like a kind name. The wire name is `ext:<unit>:<name>`. |
| `Label` | What a screen shows. Required, in English. |
| `Population` | The short name of one of your record kinds, or the key of a core deal report such as `pipeline-current`. |
| `By` | For a breakdown only. A field your kind declares. On a core deal report, a custom field: `cf_<name>` for the deal's, `company_cf_<name>` for its company's. The field may be a multi-select. |

You write no query. Core runs it through the report engine. The seat's row scope and its mask both apply.

A group below the group floor, five records by default, is held back. So are the smallest group left and the total.
A seat that may not read your kind does not see the report.

The reference page
[extension record kinds, links, signals and reports](../reference/extension-record-kinds-links-signals-and-reports.md#extension-report-breakdowns-and-counts)
lists what each part does.

## Declare a signal type

A unit can add its own kinds of signal. Each has an evidence layout, which says what a signal of that kind may carry.

```go
SignalTypes: []extension.SignalTypeDeclaration{{
	Kind:  "ledger_loss",
	Label: "Loss reported on a ledger account",
	Evidence: []extension.SignalEvidenceField{
		{Name: "amount", Label: "Amount", Type: extension.SignalFieldNumber, Required: true, NotPersonal: true},
		{Name: "reporter", Label: "Reporter", Type: extension.SignalFieldText},
	},
}},
```

| Field | Meaning |
|---|---|
| `Kind` | The short name, written like a record kind name. The stored kind is `ext:<unit>:<kind>`. |
| `Label` | What a screen shows. It is also the summary of a signal that gives none. |
| `Evidence` | The members a signal may carry. Each has a name, a label, a type (`SignalFieldText`, `SignalFieldNumber` or `SignalFieldBool`), and two flags. |
| `Required` | A signal without the member is refused. |
| `NotPersonal` | The member holds no personal data. Every member without it is personal, and is removed when the contact the signal is about is erased or anonymized. |

File a signal from a handler with the core port:

```go
sig, created, err := tx.Core().Signals().Create(ctx, "ledger_loss",
	extension.SignalSubject{Type: "company", ID: companyID},
	extension.SignalEvidence{Fields: map[string]any{"amount": 120.5}},
	"ledger:acct-7:2026-10")
```

The subject is a deal, company, contact or project. The fingerprint is required. A second call with the same fingerprint
files nothing and answers the signal already filed, with `created` false. A feed and a colleague who report the same
event with the same fingerprint therefore leave one signal. The second call is still a read, so the row scope of the
signed-in seat applies to it.

Core adds a `provenance` member with the unit and the signed-in seat. You cannot set it. A scheduled job or a bus
delivery cannot file a signal, because no seat stands behind it.

The reference page
[extension record kinds, links, signals and reports](../reference/extension-record-kinds-links-signals-and-reports.md#extension-signal-types-with-structured-evidence)
lists what each part does.

## Draw a panel on a core page

A unit with a frontend package can draw its own part of a page inline on a core page. Declare one
`extension.Panel` per place:

```go
Panels: []extension.Panel{{
	Slot:   extension.SlotDealPanel,
	Export: "VisitsPanel",
	Object: "ext_visit_log_report",
}},
```

`Slot` names the place. The list is `extension.PanelSlots()` in `backend/pkg/extension/panel.go`:

| Slot | Where the panel shows |
|---|---|
| `extension.SlotContactPanel` (`record_panel.contact`) | The end of a contact page's **Data & tools** tab, after its lists |
| `extension.SlotCompanyPanel` (`record_panel.company`) | The end of a company page's **Contacts** tab, after the reach card |
| `extension.SlotDealPanel` (`record_panel.deal`) | The end of a deal page's **Edit details** drawer, after its lists |

- **`Export`** is a named export of your frontend package's `main` module: the function the page mounts.
  A declared export the package does not have fails the composed typecheck.
- **`Object`** is one of your RBAC objects. The panel shows only to a reader whose role grants `read` on it.
  `make gen` and the start both refuse an object that none of your operations gates on. No role holds a
  grant on a unit's object, admin included. An admin gives it in **Settings → Roles and permissions**,
  unless your unit declares `x-rbac-defaults` for the object.
- One panel per slot per unit. A unit that declares a panel and ships no `frontend/package.json` is refused.

The page hands that function the record it shows, typed by `ExtensionPanelProps` from
`@margince/frontend/app`:

```tsx
import { type ExtensionPanelProps, useT } from "@margince/frontend/app";
import { Badge, Panel, PanelBody } from "@margince/frontend/design-system";

export function VisitsPanel({ record }: ExtensionPanelProps) {
  const t = useT();
  // record is { type: "deal", id: "…" }
  return (
    <Panel title={t("extVisitLog.panel.title")} titleAction={<Badge>…</Badge>}>
      <PanelBody>…</PanelBody>
    </Panel>
  );
}
```

Draw it as a `Panel` with a `PanelBody`, both from `@margince/frontend/design-system`, as the page's own
panels are. A titled `Card` in the page's column would be a second pane, and no gate reads unit code to
catch it. Return `null` when there is nothing to say. Use `IconAction` for a verb a reader knows from its
icon, such as copy beside a link. Its one `label` is both the name a screen reader reads out and the tip a
pointer shows. A verb whose result the reader must read first keeps a worded `Button`.

The page draws every unit's panel for a slot in one group, under an **Extensions** label. So a reader can
tell an installed add-on from the page's own panels.

The page holds each panel apart. A panel that fails to draw
shows a retry card in its place. The page and the other units' panels go on. Several units fill one slot in
the order of the composed registry. A slot that no enabled unit fills draws nothing, the label included, so a
page looks as it does without the tier.

The panel calls your own routes like a screen does. A route asks core about its own caller before it serves
or acts. See [Ask what a colleague may do](#ask-what-a-colleague-may-do-canread-and-canwrite).

## Watch the process: `Instrumentation`

A unit can watch the process it runs in. It may count errors, time requests or send logs to a service.
The core names no vendor. It gives the unit places to hook in, and what the unit does there is its own
business. Declare one `extension.Instrumentation`:

```go
Instrumentation: &extension.Instrumentation{
	Start:   start,
	Browser: "instrument",
	Edge:    edge(),
},
```

Each part is optional, but a declaration with none of them is refused.

- **`Start`** runs once per process, for the api and for the worker, before it serves or runs work. It is
  handed an `extension.Process` and returns `extension.Instruments`.
- **`Browser`** is the name of an export of your frontend (see below).
- **`Edge`** is an `http.Handler` that the browser part can reach with no sign-in.

`Process` tells `Start` where it runs. `Role` is `"api"` or `"worker"`. `Version` is the release, or `"dev"`
when unknown. `Logger` is the base logger, which no unit has wrapped yet. `Process` also carries `RedactPath`.

**Redact every path.** A capability URL holds a credential in its path. Anything you take from a request
path, such as a name, a tag or a log field, must go through `Process.RedactPath` first. A gate refuses a
full request path in a log call. It cannot see what you send to other places.

`Start` returns the hooks. Every one is optional:

| Hook | The core calls it |
|---|---|
| `LogHandler` | Once, to wrap the root log handler. Every record from every package goes through it |
| `HTTP` | Once, to wrap every request. It wraps the whole router, inside the panic catch. No request id or `principal` is on the context yet, `r.RemoteAddr` is still the proxy (the real client address is settled later), and the body is not yet capped |
| `Work` | Around every job (core, extension and scheduler) and every extension delivery. It gets a `Work` (`Kind` is `"job"` or `"subscription"`, then `Name`, the River kind or the subscription's name, and `Unit`) and the `run` to call. `Unit` is set only for a subscription delivery. It is empty for every job, even one your unit owns, whose `Name` is its River kind |
| `Panic` | When the core catches a panic, at four places: a request or the worker's event handler, any job that panics out of its work, an extension job tick and an extension delivery |
| `Shutdown` | When the process exits, so the unit can send what it still holds |

Each of the four places also logs its panic at `Error` with a `panic` field. Other code logs the panics it
recovers by itself the same way, and those never reach `Panic`. So a `panic` field alone does not mean
`Panic` was told. So that you do not report one panic twice, skip a record only when its value matches a
`Panic` call.

A `Work` hook must call `run` in the call itself, not from another thread, and return what it returns. The work runs once even if the hook never calls
`run`, or panics before it does. If the work panics, the panic reaches its caller as it was, so a job fails
as it would without the unit.

**What the core guards.** A `Start` that fails or panics is logged, and the process boots without that
unit's hooks. A hook that panics is logged and skipped, and the work it wrapped goes on. A `LogHandler`
that panics on a record hands that record to the handler it wrapped.

The core cannot guard two things: a `Start` that never returns holds up boot, and an `HTTP` wrapper that
panics fails the request it serves. `Shutdown` gets 2 seconds, and then the process exits without waiting.
With several units, the first in the composed registry comes first.

### Serve an edge

The page's content security policy lets it reach only its own origin, so a browser cannot send to a vendor
directly. A unit that needs to carry something out of the browser serves an `Edge`. The core mounts it at
`/v1/public/instrument/<unit>/` and strips that prefix, so your handler sees paths that start at `/`.

- No session is needed. Any caller can reach it, so do not trust the sender.
- It takes `GET` and `POST`. Any other method gets 405.
- A body is at most 1 MiB.
- Each client address may send 600 requests a minute. Past that, the request is refused.
- A unit with no `Edge` gets a 404 at its path.

### Hook into the browser

Set `Browser` to a named export of your frontend package's `main` module, as a panel's `Export` is. It may
not be `default`. A unit that sets `Browser` must ship `frontend/package.json`, or it is refused. A unit
with only `Start` or `Edge` needs no frontend package.

```ts
import type { BrowserInstrument } from "@margince/frontend/app";

export const instrument: BrowserInstrument = ({ version, edge }) => ({
  onError(error, info) {
    // info is { componentStack?, caught }. Send it to `edge`.
  },
  onNavigate(route) {
    // route is a pattern such as "deals/:id", never the real address
  },
});
```

The page calls it once, before the first screen shows. `version` is the page's release. `edge` is the
path above. It may return nothing, or either hook.

- **`onError`** gets React errors from drawing a screen: one that nothing handled, and one that a screen's error card shows.
  `info.caught` tells them apart. A window `error` or an `unhandledrejection` is not wired. A unit that
  wants them adds its own handlers. Reporting an error changes nothing on screen.
- **`onNavigate`** gets each change of screen once. It gets the route with ids replaced, such as
  `deals/:id`. It never gets the address or the query.

The browser side is guarded too. An export that fails is logged in the browser's log, and the page goes on.

`make gen` checks the declaration. Write `Start`, `Browser` and `Edge` out in full in the declaration, as in
every other declaration. The manifest then shows them as `instrumentation`. For a small example that uses all
three, see `fixtures/extensions/crm-hello/instrumentation.go` and its `frontend/screen.tsx`.

## Link a message to a record

A unit can name the deal, company, contact or project a message belongs to. A user decides in a queue on the
Worklist, and nothing is filed until they accept. Call it from a handler that runs for a signed-in user:

```go
outcome, err := tx.Core().LinkSuggestions().Propose(ctx, extension.LinkSuggestionRequest{
	Activity: messageID,
	Target:   extension.RecordRef{Type: "deal", ID: dealID},
	Reason:   "The subject names this deal.",
	Score:    0.8,
})
```

- `Type` is `contact`, `company`, `deal` or `project`. `Reason` is one sentence of at most 200 characters, and
  `Score` is from 0 to 1.
- The answer is `LinkSuggestionCreated`, `LinkSuggestionExisting` or `LinkSuggestionExcluded`. The same target for
  the same message is `Existing`, even after a user said no to it. A target that is the message's own sender is
  `Excluded`.
- The user you act for needs the right to update the message and to link the target. A scheduled job or a bus
  delivery has no user and gets `ErrForbidden`.
- Keep no score for a user. The queue stores the message, the target, your unit's name, the reason and the score of
  the link.

The details are in the
[package overview](../reference/extension-record-kinds-links-signals-and-reports.md#suggested-link-resolver).

## Declare a link type

A unit can name a way to link two core records, such as a deal that follows up another deal. Users then link records
with it on the deal page, in the deal list filter and in Reports. Declare it as data:

```go
LinkTypes: []extension.LinkType{{
	Type:  "follow_up_of",
	Label: "Follow-up of",
	From:  []string{"deal"},
	To:    []string{"deal"},
}},
```

- `Type` is a lower-case letter, then lower-case letters, digits or `_`, up to 32 characters. It is stored as
  `ext:<unit>:<type>`, so two units can use the same word.
- `From` and `To` name the records the type may join: `deal`, `company` or `contact`. An empty list allows all three.
- The boot and `make gen` refuse a bad name, a missing label, a wrong end and a type you declare twice.
- A user links under the rights of both records. Your unit gets no extra right.
- A report may split a deal population by `link_type`.

The reference unit declares one in `extensions/finance-demo`. The details are in
[Typed links between records](../reference/record-links.md).

## Own scheduled jobs

Declare **two kinds** in `api/jobs.yaml`. One is a `dispatcher` on a clock that fans out over every workspace.
The other is a `workspace` child (`<dispatcher>_ws`) that does one tenant's work. A single kind that both runs on a clock
and carries a tenant is refused, because it cannot say whose data the tick touched. Use `queue: default`;
`queues` is not a block a fragment may add to.

Which half declares what is a rule, and the `composition` tool refuses the other forms:

- **`role` is `dispatcher` or `worker`**, nothing else. A third value would match neither side of the pair,
  and drop the kind with no error.
- **The rules belong to the dispatcher.** `tier` and `scope` go on the dispatcher and in no other place. The
  pair counts as one job under the rules, so a copy on the child would never apply.
- **`cadence` is for the dispatcher.** `max_attempts` is for the child. A `cadence` on a worker that
  runs from the queue, and a retry limit on a dispatcher, are both refused. A dispatcher's retry *is* its next
  tick.
- **Both parts share one queue**, and the child's kind is the dispatcher's name plus `_ws`. No clock ever
  reaches a worker that no dispatcher fans out to.
- **A dispatcher has one schedule**: a `cadence` such as `6h`, or `at` with a local time as `HH:MM`. Add `days`
  to run `at` only on some days, written `mon` to `sun`; without `days` it runs every day. Both a `cadence` and an
  `at`, or `days` with no `at`, are refused.

```yaml
ext_demo_report:
  job: report
  role: dispatcher
  queue: default
  timeout: 1m
  at: "07:30"
  days: [mon, tue, wed, thu, fri]
```

An `at` time counts in the company time zone an admin sets in Settings. A change of zone moves the next run within
a minute.

When the clock skips an hour, a time in that hour runs at the first minute after it. When the clock shows an hour
twice, a time in it runs once. A start of the worker never runs an `at` job by itself. If the worker was down at a
slot, the job runs once soon after the restart; otherwise it waits for its next slot.

Job health lets an `at` job wait the longest gap between two of its slots. That is one day for a daily job, and three
days for one that skips `sat` and `sun`.

```go
Jobs: []extension.Job{{Name: "heartbeat", Handle: heartbeat}},
```

A job handler takes `(ctx, rt)` and no arguments, because a tick has no caller. It cannot need a confirm first,
and it cannot ask for an outbound scope; the start refuses both.

> **Know this before you ship a `cadence`:** a tick answers as the job, with no user behind it. Its `principal`
> names your dispatcher kind, and carries the one scope your manifest declared. It holds **no rights at all**,
> so every core write under the rules is refused to it. Land records through `rt.Ingest(ctx, member, …)`. It
> reads that member's own live grants for each record. No user needs to stay signed in for your tick to run.

## Act on events

A `Subscription` names the event types the unit takes, and the function that one delivery runs:

```go
Subscriptions: []extension.Subscription{
	{Name: "withdraw_filing", Events: []string{"activity.archived"}, Handle: withdrawFiling},
},
```

```go
func withdrawFiling(ctx context.Context, rt extension.Runtime, d extension.Delivery) error
```

`Delivery` carries the event id, its type, when it happened, the record it names, and the payload bytes. Each
subscription gets its own consumer group (`cg:ext-<unit>-<subscription>`), started in the worker role. What to
plan for:

- **A delivery runs as the unit's service member.** Say the unit has a live
  [service member](declare-a-service-member.md) that holds one of its secrets. Then `rt.Caller()` names it.
  `tx.Core()` is checked against its grants and row scope, so a record it cannot read is `ErrNotFound`. With
  none, the caller is the zero `Caller` and `tx.Core()` refuses, and your own tables stay open either way. See
  [React to a new company](land-companies-and-deals-from-an-extension.md#react-to-a-new-company).
- **The bus may deliver an event twice.** The core drops the second delivery when it can see it (the same event to
  the same subscription). But that is a cache, and it cannot cover a crash between your work and the `ack`.
  Make the handler safe to run twice, keyed on `EventID`.
- **Your return value decides a second delivery.** An error leaves the entry pending, and it comes back; `nil`
  marks it as handled. So for a delivery you can never handle (a bad payload, a subject you do not know), return
  `nil` and log it. Do not fail for good on something no retry can fix.
- **The start refuses a type with no route**, so it does not register a consumer group that never delivers.
  You may name a core type, or another unit's (`ext_<namespace>.<verb>`).
- **The list is public.** It is written into `manifest.generated.json`. So a reader can see which facts of the
  installation your unit uses, without opening its source.

### Read deals and colleagues from a handler

Your SQL may touch only your own tables. So a handler reads a core deal, and the colleagues on it, through
system reads. Each takes `actAs`, your unit's service member, and answers what that member's role shows
in the app. They answer on a job tick or a bus delivery, where no user gets the answer.

In all other places the deal and directory reads, `Activities().Mail` and `SetAside` answer `extension.ErrAttendedRead`. Those places are a tool call, a route, the inbound
edge, a finance source's read and a transport's send. There the answer, or an error that quotes it, could reach a user whose
own rights hide it.

`Authority().CanRead` and `CanWrite` answer only on a route, and only about the signed-in user. On a job
tick or a bus delivery they answer `ErrAttendedRead`; ask `CanReadAs` and `CanWriteAs` there. See
[Ask what a colleague may do](#ask-what-a-colleague-may-do-canread-and-canwrite).

Each system read leaves one row in the system log: your unit, which read, the record and the time. A read whose row
cannot be written is refused.

The refusal guards the call, not your own tables. If you save what a read returned and show it later, ask
`CanReadAs` first, or `CanRead` on the route that shows it.

Declare each group of reads your unit makes:

```go
SystemReads: []extension.SystemRead{
	extension.SystemReadDeals,     // Deals().GetAs and ResponsibleAs (as actAs)
	extension.SystemReadAuthority, // Authority().CanReadAs and CanWriteAs (as actAs)
	extension.SystemReadDirectory, // Directory().EmailsAs and ByRole (as actAs)
	extension.SystemReadActivities, // Activities().Mail
	extension.SystemReadSetAside, // SetAside().Contact and Contacts
	extension.SystemReadCompanies, // Companies().Get and List (as actAs)
	extension.SystemReadMailContent, // MailContent().Get (as actAs)
	extension.SystemReadMailAttachments, // Activities().Attachments and OpenAttachment (as actAs)
},
```

A read you did not declare answers `extension.ErrUndeclaredRead`. The list goes into
`manifest.generated.json` as `system_reads`, so an admin can see which deals and colleagues' details your
unit reads without opening its source. `fixtures/extensions/crm-hello` is the smallest example: a
subscription that reads the deal its event names.

```go
deal, err := rt.Deals().GetAs(ctx, actAs, d.Entity.ID)           // extension.ErrNotFound once the deal is gone or out of the seat's scope
team, err := rt.Deals().ResponsibleAs(ctx, actAs, d.Entity.ID)   // owner first, then by email
emails, err := rt.Directory().EmailsAs(ctx, actAs, ids)          // active human members only
mail, err := rt.Activities().Mail(ctx, member, d.Entity.ID, extension.MailQuery{}) // the deal's shared emails as that member may see the deal, newest first
```

- **`Get` reads a `DealSummary`.** It holds the name, the stage's name, the status, the value and currency,
  and the expected close date. It also holds the owner, and whether the deal is archived.
- **Show the value as `AmountDisplay`** (`12,500.00 EUR`, `120,000 JPY`). Each currency shows its own number of
  digits after the point, and the core holds that table, not your unit.
- **`ResponsibleAs` names who works the deal.** That is the owner, the users on the deal, and the members of the
  teams on it. It leaves out agents, members who cannot sign in, users taken off the deal, and archived teams. It stops at
  `extension.MaxResponsible` colleagues.
- **`EmailsAs` takes at most `extension.MaxResponsible` users**, so the list `ResponsibleAs` gave always fits.
- **`ByRole` names who holds a role.** `Directory().ByRole(ctx, actAs, []string{"reviewer"})` answers the ids of the
  human members who hold at least one of the roles, named by role key. A unit uses it to file a task for each
  reviewer.

  It runs as `actAs`, the unit's service member (see the `actAs` item below). It answers only if
  that seat may read the roster the way an admin does. Another seat answers `ErrForbidden`.

  It leaves out agents and members who cannot sign in. The ids stop at `extension.MaxResponsible`, and nothing says the
  list was cut. A key that names no role adds nobody and is no error. The core logs which keys you asked for.
- **`Mail` answers the emails of one deal.** It tells a unit if a mail is sent and if a reply is in. Each
  `MailSummary` holds the id, the direction, the time, what kind of sender wrote it (empty for a human) and the
  deal id. It holds no subject, body, address or file.

  It leaves out mail kept private to its senders and
  receivers, archived mail unless you set `IncludeArchived`, and mail held back from reading. It also leaves out
  mail under a restriction of processing (Art. 18). It gives pages, newest first, of at most `extension.MaxReadPage`.

  You name the member it answers for. A deal that member cannot open answers `ErrNotFound`.
- **`SetAside` reads who put a contact aside.** A colleague can put a contact aside for up to 90 days, or for
  good. `SetAside().Contact(ctx, user, contact)` answers `none`, `until` with a date, or `permanent`. A contact
  whose time ran out answers `none`. `Contacts` takes up to `extension.MaxResponsible` contacts for one colleague
  in one call, so a nightly job does not ask once per contact.

  It answers only for a colleague who connected your unit and has not left. Any other colleague answers `ErrForbidden`.
  It gives that colleague's own answer, never another's, and nothing else about the contact. A contact that is not
  there answers `none`. It only reads: the colleague changes it through the product's own routes.
- **`Companies` reads the installation's companies.** `Get` answers a `CompanySummary`. It holds the name, legal
  name, lifecycle and owner. It also holds the source system and source id, the time of the last change, and
  whether the company is archived.

  Both run as `actAs`, the unit's service member, and show what that seat's grants, row scope and field masks
  show in the app. A field the seat's mask hides is empty. `List` gives pages in the order the app lists
  companies, at most `extension.MaxReadPage` each. It leaves out archived companies unless you set
  `IncludeArchived`. A company outside the seat's scope is left out of both. `Get` answers `ErrNotFound` for
  it, so an id cannot be used to probe.
- **`MailContent` reads what one mail says.** `MailContent().Get(ctx, actAs, mailID)` answers the subject, body,
  audience, content state, capture label, source id and time. Its `BulkMail` flag is true for a mail the sender sent to a list.
  

  It runs as `actAs`, the unit's service member, under the rule the app applies to mail content. That rule is
  the seat's grants and row scope, the audience and the hold. It answers only mail the whole workspace may
  read.

  These answer `ErrNotFound`: a mail private to its senders and receivers, and an archived one.
  So do a held one, one outside the seat's scope, and one that is not an email. So does one under a
  restriction of processing (Art. 18). A mail whose subject
  or body was taken out answers the content state `withheld` and gives neither. The body stops at
  `extension.MaxMailBody` characters, and `BodyTruncated` says so. Ask `Authority().CanReadAs` before you show a
  colleague what you kept from it.
- **`Attachments` and `OpenAttachment` read mail files.** `Activities().Attachments(ctx, actAs, mailID)`
  lists the files sent with one email, oldest first. Each `MailAttachment` holds the id, the mail id, the file
  name, the stored type, the size and the time. `Activities().OpenAttachment(ctx, actAs, attachmentID)` also gives
  the bytes, with the type the bytes show.

  Both run as `actAs` under the rule `MailContent().Get` applies to the mail. A mail that read refuses answers
  `ErrNotFound` here too. So does a file that was archived or whose bytes were withheld. A list leaves such a file
  out. Only files sent with an email are read, never a file a user uploaded.

  A file of more than `extension.MaxInboundFileBytes` bytes answers `ErrInvalid`. An open checks the file again
  after it reads the bytes. A file withheld or archived in that time answers `ErrNotFound`.

  Each list and each open writes an `export` row to the system log, which names your unit and `actAs`. An open that
  fails writes no row and does not count. A unit may open `extension.MaxAttachmentOpensPerDay` (200) files in a workspace per UTC day. The next open answers
  `extension.ErrAttachmentCapReached` until the next UTC day starts. A list does not count.
- **Name the seat: `actAs`.** `Companies`, `MailContent().Get`, the reads of mail files and `ByRole` take
  `actAs` right after `ctx`.
  It must be the unit's own service member, the one the core made for it (see
  [declare-a-service-member.md](declare-a-service-member.md)). That member must have filed one of the unit's
  user secrets.

  The core makes that member at boot for a unit that lands companies or deals. For any other unit
  an admin declares it. A call with no `actAs`, a colleague, or the service member of another unit answers
  `ErrForbidden`, or `ErrInvalid` for an empty or wrong id.

  A read is never bound to a colleague, so it does not
  stop when a colleague leaves. Each read writes one `system_log` row that names the unit, the read, the record
  and `actAs`.
- **Every deal and directory read takes `actAs`.** A deal the service member cannot open answers
  `ErrNotFound`. A value field its role masks comes back empty.
- **A private reply is not seen.** A reply that sits only in a private mailbox is not in `Mail`. So "no reply
  yet" is a reminder for a colleague to check, not a fact. Never act on it alone, for example by sending a
  message.

### Ask what a colleague may do: `CanRead` and `CanWrite`

Your unit stores and sends facts about core deals: a copy of a card, a channel, a message. Core cannot see
who reads those later. So your unit asks core what a user may do, under their own role. It asks before it
shows them anything about a deal, and before it acts on a deal for them:

```go
shown, err := rt.Authority().CanRead(ctx, user, deal, []string{"name", "amount_minor"})
writable, err := rt.Authority().CanWrite(ctx, user, deal)
```

- **`CanRead(user, record, fields)`**, on a route about the signed-in user: may `user` open the deal and read every field in `fields`? A field
  mask that hides one of them answers no. A mask counts even when users who may change the deal can see past it.
- **`CanReadAs(actAs, user, record, fields)` and `CanWriteAs(actAs, user, record)`** ask the same on a job
  tick or a bus delivery, as the service member. The member must open the deal, or the answer is
  `ErrNotFound`. A question about a colleague also needs the `user_admin` read grant, or the answer is
  `ErrForbidden`.
- **`CanWrite(user, record)`**: could `user` change the deal now? The deal is live, and they hold a full
  seat. Their role holds `read` and `update` on deals, and they may change this deal, not only open it. A
  deal shared with them read-only answers no. It takes no fields.

Name the fields the way the contract's `Deal` does. Each `DealSummary` field you show maps to one:

| `DealSummary` | Field to name |
|---|---|
| `Name` | `name` |
| `StageName` | `stage_id` |
| `Status` | `status` |
| `AmountMinor`, `AmountDisplay` | `amount_minor` and `currency` |
| `ExpectedClose` | `expected_close_date` |
| `OwnerID` | `owner_id` |

Both need `extension.SystemReadAuthority` in `SystemReads`, and both answer only for a deal
(`EntityRef{Type: "deal"}`).

**Which use case, which question.**

| You want to | Where your code runs | Ask | On no |
|---|---|---|---|
| Invite a colleague to, or send them, what you read about a deal | job tick or bus delivery | `CanReadAs(member, colleague, deal, the fields you send)` | Leave them out. |
| Serve the signed-in user something your unit stored about a deal | route | `CanRead(caller, deal, the fields you serve)` | Answer `ErrNotFound`, so no answer says which deals exist. |
| Let the signed-in user act on a deal (create, link, send) | route | `CanRead` as above, then `CanWrite(caller, deal)` | `CanRead` no: `ErrNotFound`. `CanWrite` no: `ErrForbidden`. |
| Show or hide an edit control | the route that serves the panel's data | `CanWrite(caller, deal)`, sent as a `writable` field in that answer | The panel draws no control. |
| Let the signed-in user add a colleague | route | Nothing about the colleague: store the request | Ask `CanReadAs(member, colleague, …)` on the next job tick, and leave them out on no. |

**Ask about the whole list, then cut it.** Say your provider takes some number of members at most. Ask
`CanReadAs` about each colleague in order, and keep the first ones it lets in. If you cut the list first,
colleagues it refuses can take the place of one it would let in.

**Name every field the user will see.** A route that acts asks
`CanRead` with every field your unit will later show the user, not only the name. Otherwise a user whose
role hides the value could have your unit send it to them.

**Whom you may ask about.** It depends on where your code runs.

- **On a job tick or a bus delivery**, ask about any colleague. No one is signed in, so nobody's rights limit
  the question.
- **On a call a user makes** (a route, a tool call), ask only about the signed-in human: pass
  `rt.Caller().UserID`. A question about another user answers `extension.ErrAttendedRead`. So does any call
  an agent or a connector makes, even about its own human. An agent's scopes may be narrower than its
  human's rights. Check `Caller().Type == extension.CallerHuman` and `!Caller().IsAgent` first, and
  refuse otherwise with `ErrForbidden`. Core maps `ErrAttendedRead` to no client error, so an agent would see a
  server error.

```go
caller := rt.Caller()
if caller.Type != extension.CallerHuman || caller.IsAgent {
	return nil, fmt.Errorf("%w: only a signed-in user opens this", extension.ErrForbidden)
}
user := extension.UserID(caller.UserID)
deal := extension.EntityRef{Type: "deal", ID: args.DealID}
shown, err := rt.Authority().CanRead(ctx, user, deal, cardFields)
if err != nil {
	return nil, err
}
if !shown {
	return nil, extension.ErrNotFound
}
```

**What each answers.**

| Case | `CanRead` | `CanWrite` |
|---|---|---|
| A live deal the user may open, with no named field under a mask | true | true on a full seat whose role holds `update` on deals, unless the deal was shared with them read-only |
| The same, on a read seat | true | false, whatever the role holds |
| An archived deal | true | false: an archived deal takes no new work |
| A deal no row holds, or one the user may not open | false | false |
| A field mask hides a named field | false | (takes no fields) |
| An agent seat, or a user who cannot sign in | false | false |
| Another record type, an unknown field, or an id that is no UUID (checked first) | `ErrInvalid` | `ErrInvalid` |
| A user's call about another user, or a call from an agent or a connector | `ErrAttendedRead` | `ErrAttendedRead` |
| `authority` not in `SystemReads` | `ErrUndeclaredRead` | `ErrUndeclaredRead` |

A true answer holds only at that moment. Ask again each time: a role, a mask or the deal can change between
two calls.

## Capture records from your own provider

Declare the providers you take records from. `System` is the unit's own key for the provider, and it does
not change. The core writes it into the source line of every record it lands:

```go
Ingress: []extension.IngressSource{{
	System: "relay",                                      // lower kebab, ≤32 chars, STABLE
	Lands:  []extension.RecordKind{extension.KindActivity},
	Merges: []extension.MergeKey{extension.MergeKeyEmail}, // optional; see below
}},
```

Then hand one record at a time to the core's own capture pipeline:

```go
res, err := rt.Ingest(ctx, member, rec) // res.Disposition is Accepted or Skipped
```

A source may also list `KindCompany` and `KindDeal`; see
[land-companies-and-deals-from-an-extension.md](land-companies-and-deals-from-an-extension.md).

You hand over a record, and the core decides what to do with it. Rows of your own kinds and your own signals reach a
record's History through [a timeline declaration](#show-a-kinds-rows-in-a-records-history), which core turns into
entries. These rules fail you if you miss them:

- **`Ingest` hangs off `Runtime`, not `Tx`.** The pipeline opens its own transaction. Called from inside
  yours, it takes a second connection while it holds one. When the `pool` is small, that hangs.
  `ErrNestedIngest` turns the hang into an error.
- **Only with no caller.** An ingest from a call that has a caller is refused (`ErrAttendedIngest`), because two
  sets of rights would apply. Do it from your job tick.
- **You act on a member's live rights.** The member named in `on` must hold one of your unit's secrets with user
  scope, today. Putting in a key is how a member asks you to act for them here. Say an admin takes rights away from a member
  after they connect. From the next call on, their connection can land only what the new rights allow.
- A feed that must keep running after a colleague leaves runs as a service member. An operator declares one for
  your unit, and you file the feed's secret under it. See [declare-a-service-member.md](declare-a-service-member.md).
- **`Key` must be the same on every read.** It is the key that stops copies. Make it from the provider's own id,
  never from a time, a place in a page or your own row id. If you do not, every read writes a second copy, and
  **nothing reports an error**.
- **Both answers move your `cursor` on.** `Skipped` means the core decided to keep nothing, and logged why (a
  message that stayed inside the company). If you count it as a failure, you retry a planned drop for good.
- **`Merges` lists the keys your source stands behind**, and it is empty by default. Declare `MergeKeyEmail`
  only if your provider's address for a contact is the right one. That is a list your admin keeps, not a string
  the user typed in. It lets an address that comes with a chat account be *matched*. So a
  colleague already captured from mail is matched, and does not become a second contact. Without the declaration,
  the gate refuses a record that carries both.

Give every field your provider gives you, and decide nothing about who a contact is. The core decides which
fields its matching ladder may use, from your declaration. What each field must hold, and what breaks when it
does not, is the connector contract in
[explanation/ingress-gate-and-auto-capture.md](../explanation/ingress-gate-and-auto-capture.md).

### A member-owned chat source

A chat account belongs to one member. Pin a posture on the source to say so:

```go
Ingress: []extension.IngressSource{{
	System:        "relay",
	Lands:         []extension.RecordKind{extension.KindActivity},
	PinnedPosture: extension.PostureClassified, // or PostureHeld; never wider
}},
```

The member puts in the connection as a user-scoped secret for their own account. Your unit has no `channel_connection` row.
A member asks you for something on your own HTTP route. The route stores the request in your own table and calls
`rt.SyncNow`. Your job ingests it later, because a call with a caller never ingests.

A chat message is kind `message`, with a counterparty named by an account on your own channel. It goes through the
function every chat network shares. The pin is written as the import's `posture_at_import`. So the audience of the
message and the check for private threads work as they do for mail in a member's mailbox. The pin replaces the posture
derived from the member's mailboxes.

A source with a pin lands chat messages only. Any other record answers `DispositionUnrepresentable`.

Four things are new on this path:

- **`Record.ChosenSubject`** names a contact or a lead that the member picked (`extension.ChosenSubject`). The core
  checks it on the member's live rights. The message is linked to it directly, and nothing matches its counterparty by
  identity. A subject the member cannot see answers `DispositionSubjectNotFound`, the same as one that does not exist.
  It stores nothing, and the other records of the batch go on. Your cursor moves past it like past any answer.
- **`Record.OccurredPrecision`** is `PrecisionInstant` (the default), `PrecisionDay` or `PrecisionUnknown`. The core
  stores a day as a date with no time of day. With an unknown time you may leave `Activity.OccurredAt` zero.
  The core then dates the record on the day it takes it in, as a day. The timeline has no separate stored "unknown", so it reads like a
  day. The time the core takes a record in is never one you state.
- **`Record.Parts` and `Record.PartDrops`** carry files, within `MaxInboundFiles`, `MaxInboundFileBytes` and
  `MaxInboundMessageBytes`. The core reads each type again from the bytes. A retry keeps one copy of a file, as for
  mail, and an erasure removes it.
- **One saved place per member.** `rt.MemberIngestPosition(ctx, member, source)` answers the member's `MemberPosition`.
  `rt.IngestMemberBatch(ctx, member, source, recs, position, version)` lands the records, then saves the place only
  if `version` is still the one you read. A stale writer gets `ErrPositionConflict`, which is also an `ErrConflict`,
  and reads the place again.

Two members of one source never see each other's place. A source with a pin keeps a place per member, so `IngestBatch`
and `IngestPosition` refuse it with `ErrInvalid`. They stay as they were for a source with no pin.

## Carry replies: give a transport

A `Channel` declares a message provider your unit can carry messages on. So a rep's reply to a chat you
captured leaves through your unit, not through a surface of your own:

```go
Channels: []extension.Channel{{
	Provider: "relay", CredentialModel: extension.CredentialPerMember,
	Send: send, Live: live,
}},
```

**You must set `CredentialModel`.** It has no default. Say `extension.CredentialPerMember` when each member
puts in their own key for their own account. Say `extension.CredentialWorkspaceBot` when one key serves the
whole installation: a bot, a company account, anything an admin binds once for every member. Leave it out,
and the generator refuses the unit and names both values.

**It sets how a captured message is held.** `CredentialPerMember` puts a chat on the mailbox path. The
workspace mail sharing floor, the seat's own holds on the other party and the private mark of a sender all reach it.
The member gets the `capture_import` row those holds are recorded on. Messages over `CredentialWorkspaceBot` stay
open to the whole workspace. There is no member such a message could be held for, and a hold on it would leave a
row no human can open.

A wrong value fails in one of two ways, and neither shows itself. A member's own account read as the company's
publishes one colleague's private chats to their colleagues. A company account read as a member's own hands a
shared inbox to the one who connected it. Both make a row that looks right to the one who should never see it.

A unit that declares `CredentialPerMember` must always ingest for a member. The ingress already needs that,
since a member with no key on file is refused. A capture that reaches the store, names a per-member transport
and names no member is refused, and the error names the transport.

```go
func send(ctx context.Context, rt extension.Runtime, msg extension.OutboundMessage) (extension.Receipt, error)
func live(ctx context.Context, rt extension.Runtime, member extension.UserID) (bool, error)
```

**Your unit never sends on its own**: it declares a transport, and the core calls it. A human stages the
message through the reply field on the timeline, and the seat gate reads them again. The dispatcher then hands
you an `OutboundMessage`. It holds the member to send as, and the address on that channel of the contact it goes to.
It also holds the body, what it replies to, a key that stops copies, and the `ActivityID` of the timeline entry.

If your unit keeps a record of its sends, keep the `ActivityID` and declare it as a link to `privacy.Activity`.
Do not keep the address. The activity already says who the message was sent to, and core's erasure and export
reach your row through it.

Return a `Receipt` that names the provider's own message id.
The outbound rules of the tier still apply: you may not spend an outbound scope from a tool or a job tick.

- **`Provider` is `snake_case`**, with the rule of `channel_provider` (`^[a-z][a-z0-9_]*$`, at most 32 characters).
  The ingress system uses `kebab-case` instead. `deal-room` is a legal ingress system, and not a legal provider.
- **You must set `Live` when `Send` is set.** For one member, and *without spending the key*, it answers
  whether the connection still works. Answer `false` for a sure "no", and the delivery parks where a human can
  see it. Return an **error** when you could not tell, and it is tried again. If you answer both the same way, a
  message either waits for good or goes out twice.
- **A `nil` `Send` means capture only.** A reply try gets the install fact as its answer, not an error.
- **You name the transport, never the activity kind.** A message you file lands as `message`, with your provider
  in the transport column. The kind belongs to the core.
- **You cannot replace a core provider.** Declaring `telegram` stops the start. Otherwise every
  Telegram reply would leave on your member's own key, not the workspace's bot, and on screen the two look the
  same.

Set `Activity.ChannelProvider` on the records you capture on that transport. A message with no transport cannot
be replied to on anything, and the gate refuses it.

## Read an accounting system: give a finance source

A `FinanceSource` lets the finance card on a company page show what your accounting system invoiced and
was paid. The core ships no source of its own. `extensions/finance-demo` is the demo source and the
smallest one to copy:

```go
FinanceSources: []extension.FinanceSource{{
	Provider: "books", DisplayName: "Books", Check: check, Customers: customers, InvoicesFor: invoicesFor,
}},
Secrets: []extension.SecretsRequest{{Key: "books_token", Scope: extension.SecretScopeWorkspace}},
```

```go
func check(ctx context.Context, rt extension.Runtime, conn accounting.Connection) error
func customers(ctx context.Context, rt extension.Runtime, conn accounting.Connection) ([]accounting.Customer, error)
func invoicesFor(ctx context.Context, rt extension.Runtime, conn accounting.Connection, customerID string) (accounting.Ledger, error)
```

`DisplayName` is the name a reader sees on the finance card ("From Books"). Without it, the page says
"your accounting system", and never shows the `Provider` key.

The core does the rest. An admin connects your source on **Settings → Integrations**, and the core
calls `Check` first. An error there refuses the connect and stores nothing. The sync then reads
`Customers`, and the admin links each customer to a company. Every six hours, and when the admin asks,
the sync reads `InvoicesFor` for each linked customer. It writes only what changed.

- **Report only what the vendor said.** `accounting.Invoice` has no status field.
  "Overdue" depends on today, and the mirror works it out on read. Send the dates and money values as
  the vendor holds them.
- **Send `DunningLevel`** if the vendor has it: how many reminders the vendor sent for an invoice,
  from 0 to 99. Leave it unset when the vendor does not say. The company page shows the top one.
- **Give the same answer for the same data.** The sync compares a hash of each record. A field that
  moves on its own, such as a time you read from the clock, writes the row again on every pass.
- **Keep the credential in your own secrets.** Ask for a `workspace` key, read it with
  `rt.Secrets().Get`, and store a new token with `Put` when the vendor hands one back. Each call gets a
  new `Runtime` that ends when the call returns, so do not keep one.
- **Read every page.** `Customers` returns the whole list, and `InvoicesFor` the whole ledger of one
  customer. Follow the vendor's paging until it says there is no more.
- **Return an error when you could not read.** The sync then marks the connection as failed, keeps what it
  read last time, and tries again on the next pass. Nothing is half written.
- **Mark a vendor outage.** Your own retries may end with no usable answer: a transport failure, a
  timeout, a server error or a rate limit. Then wrap `extension.ErrVendorUnreachable`:
  `fmt.Errorf("%w: the API answered %d", extension.ErrVendorUnreachable, status)`. The sync job then
  records the failure as the vendor's outage. The core cannot name the cause of any other error.
- **Never write to the accounting system.** The surface has no way to, and the unit must not add one.
- **`Provider` is `snake_case`**, with the rule a `Channel` provider follows. Two units cannot declare the
  same provider: the boot refuses it.
- **Offer each invoice's PDF.** If the vendor has one, set the optional `InvoiceDocument`. The core
  calls it with the `ExternalID` your ledger gave the invoice when a reader opens that invoice, and
  serves what it returns. It must be an `application/pdf` of at most 20 MiB whose bytes start with
  `%PDF-`, or the reader gets an error. The core stores nothing. Without it, the card shows plain invoice numbers.

Test the three functions against answers you recorded from the vendor's own API docs, so the test needs
no network. A check against the live vendor runs on a schedule, outside the merge gate.

## Sign an admin in to your vendor: declare an OAuth app

When your unit reads a vendor's API for the company, an admin must agree at the vendor first. Declare the
vendor's OAuth app, and the core runs the sign-in for you:

```go
OAuthApps: []extension.OAuthApp{{
	Provider: "books", Title: "Books ledger",
	AuthURL:  "https://auth.ledgerly.example/authorize",
	TokenURL: "https://auth.ledgerly.example/token",
	Scopes:   []string{"ledger.read"},
	OnGrant:  keepCompany,
}},
```

What the core does:

1. **Settings → Sign-in and security** shows a card for the app, named by its `Title`. An admin stores the
   client ID and secret there, and registers the redirect URI the card shows at the vendor.
2. Your screen starts the sign-in with `POST /v1/ext-oauth/books/connect`, and sends the browser to the
   `authorize_url` it gets back. Only a user who may add an integration can start it.
3. The vendor sends the admin back to `/v1/ext-oauth/books/callback`. The core gets the tokens, keeps them
   sealed for the workspace, and calls `OnGrant`.
4. The admin lands on your screen at `#/ext/<unit>?oauth=<outcome>&provider=books`. Read it with
   `useOAuthReturn()` from `@margince/frontend/app`.

Then, before each call to the vendor:

```go
token, err := rt.OAuthAccessToken(ctx, "books")
// errors.Is(err, extension.ErrOAuthNotConnected) or extension.ErrOAuthRevoked: an admin must connect again
```

The rules:

- **Ask for the token each time.** Keep none. The core gets a new one from the vendor when the old one ends,
  and keeps the new refresh token if the vendor sends one.
- **Never log a token**, and never put one in an error.
- **Keep vendor extras yourself.** Some vendors send the company the admin picked as a query value on the
  return. `OnGrant` gets these values in `OAuthGrant.Params`; keep what you need in your own `Secrets`. If
  `OnGrant` returns an error, the core drops the tokens and the admin sees a failure.
- **`Provider` is `snake_case`**, at most 32 characters, unique in the build, and never a core name such as
  `google` or `microsoft`. `AuthURL` and `TokenURL` must use `https`.
- `rt.OAuthDisconnect(ctx, "books")` drops the tokens. It does not end the grant at the vendor.

## Call your provider

Build each request with `extension.NewRequest`. It names the installation to your provider in the
`User-Agent` header, with the one name the core declares for units. A gate fails a unit that builds a bare
`net/http` request, or writes its own `User-Agent`.

Build the HTTP client you call your provider with from `extension.OutboundClient()`. It checks each address
after the name resolves. It refuses one that is not public, so a host a member typed cannot reach the
installation's own network. If you need your own client settings, set `extension.RefuseNonPublic` as the
`Control` of your `net.Dialer` instead. Never write your own list of ranges or your own `Control`: a gate
fails a unit that does.

Under `MARGINCE_ENV=dev`, a client from `OutboundClient()` or `OutboundTransport()` also reaches loopback
(`127.0.0.0/8` and `::1`). So a stand-in for your provider on your own machine answers. Private ranges stay
refused under every value, and so does loopback under any value but `dev`. The core sets this once at
start. Never call `extension.BindEgress` from a unit; the same gate fails that too.

## Use the core's models and object store

Declare the capability first. `rt.Models()` and `rt.Objects()` return `extension.ErrNotDeclared` until
`Extension.Needs` lists them, and the admin who installs the unit reads each reason on its card:

```go
Needs: []extension.Need{
    {Capability: extension.CapabilityModels, Reason: "Writes a one-line summary of a deal's changes."},
    {Capability: extension.CapabilityObjects, Reason: "Keeps the summaries it wrote."},
},
```

Ask a model with `rt.Models().Complete`, for a task the unit declares in its `api/ai-tasks.yaml` as
`ext_<unit>_<task>`. Each such task has its own routing, budget and certification case. Name the core
records the text was built from in `About`, or say in `NoContactData` why it holds none of a contact's data:

```go
text, err := rt.Models().Complete(ctx, "ext_books_summarise", extension.CompleteRequest{
    System:   "Summarise the change in one sentence.",
    Messages: []extension.Message{{Role: "user", Text: change}},
    About:    []extension.EntityRef{{Type: "deal", ID: dealID}},
})
```

Keep a file with `rt.Objects().Put(ctx, "summary-2026-11.txt", body)`. Read it back with `Get` and remove it with
`Delete`. The name is flat: lower-case letters, digits, `.`, `-` and `_`. The core finds the content type from the
bytes. Removing the unit from the build deletes its objects at the next boot.

The limits, the refusals and the audit rows are in
[extension-capabilities.md](../reference/extension-capabilities.md).

## File documents in a corpus

A unit that reads documents from its provider files them with `rt.Knowledge().UpsertDocument`. The core keeps one
corpus for such a unit, listed by unit name in `extensionCorpora` (`backend/internal/compose/extknowledge.go`). Any
other unit gets `extension.ErrNoKnowledge`. `ExternalIDs` and `DeleteDocument` let a sync remove what its source no
longer offers.

`Meta` is what the source states about a document, shown beside a citation. Its `audience` field narrows an ask only
when the caller names that audience. It decides no access. Every reader of the corpus can ask with no audience, list
every document and download it. So do not file a document whose source limits who may read it.

## Write the unit's own test

Each unit is its own Go module, so the `./...` of the backend never reaches it. It carries its own tests, which
`make test-extensions` runs on the composed workspace. Its Go files are under the same craftsmanship and license
header gates as `backend/`. `make craft-static`, which `make check` runs, scans `extensions/`. Pin the legal
content, so a changed length or class name is a planned, reviewed edit (copy the shape from
`extensions/eu/de_test.go`):

```go
func TestNewDeclaresTheFloors(t *testing.T) {
	e := New()
	if e.Name != "fr" {
		t.Fatalf("Name = %q, want fr", e.Name)
	}
	// … assert the pack code, class names, and calendar spans.
}
```

Check the floors, not only that `New()` returns. A test with no check proves nothing (`P3`, `tests-as-spec`).

A unit that declares record kinds, link types or signal types checks them with `backend/pkg/extension/extensiontest`.
Each check runs the rule core's start runs, and fails the test with the start's own message. The shape is in
`extensions/finance-demo/financedemo_test.go`.

| Check | What it fails |
|---|---|
| `extensiontest.Check(t, ext)` | A record kind, link type or signal type the start refuses, and a name the unit declares twice. |
| `extensiontest.CheckLink(t, ext, linkType, from, to)` | A link type the unit does not declare, or one that does not join a `from` record to a `to` record. |
| `extensiontest.CheckSignal(t, ext, kind, fields)` | A signal type the unit does not declare, or evidence its layout refuses. |

The kit does not see other units, so a conflict between two units still shows only when the set is composed.

## Compose and check

Add the unit to `instance/go.mod`, then run `make composition` again and run the gates. Do not run `go mod tidy`
on `instance/`: it marks the unit `// indirect`, and `make composition` skips it then:

```text
require github.com/margince/margince/extensions/<name> v0.0.0
replace github.com/margince/margince/extensions/<name> => ../extensions/<name>
```

1. **`make composition`** builds `build/composition/` again from the units `instance/go.mod` requires.
   Your unit now shows in the generated `Extensions()`.
   A `manifest.generated.json` lands next to your unit.
   The manifest is the record, read from the code, of the **risk tiers** it asks for.
   Those are the 🟢 and 🟡 operations and scopes an operator must approve.
   A unit that is only a country pack asks for none, so its list is empty.

   The manifest also records what the unit **reaches**. That is its `secrets`, its `subscriptions`, its
   `ingress` (with the keys the source stands behind), its `channels` (with `supplies_transport`), its
   `finance_sources` and its `entries`.

   Commit the manifest with the unit. The drift gate fails one that is old or edited by hand. The manifest is
   read from the AST of your `New()`. The returned `extension.Extension` value, and every field it reads,
   must be plain values or the published `extension` values (`extension.TierAutoExecute`, `extension.ScopeRead`,
   `extension.MergeKeyEmail`, …). A value worked out in code, or a field the generator does not know, fails the generator
   with the file and line.

   So a connector writes its provider string twice, once in `Ingress` and once in `Channels`. It does not share
   a constant the reader cannot follow. Pin the two equal with a test. Every build and test lane depends on this
   target, so `make check` runs it for you. Run it yourself to look at the output.
2. **`make check`** builds the composed workspace and runs the tests for the extension tier.
   Those are the import edge, where the mark is, and the `composition` wiring.
   It also runs `make test-extensions` (your unit's own tests).
   And it runs `make check-composition`: a new build from nothing must give `composition.json` again, byte for
   byte.
3. **Start a role.** Run `make dev`, then confirm that the start does not stop.
   `RegisterExtensions` finds a code used twice, a class the core does not know, or a bad `Period`.
   It finds them in its check step, *before* any surface serves, and the error names the unit that failed.

   `make dev` runs the **composed** stack on both sides. It builds `build/composition/`, and builds the API and
   worker against the composed `GOWORK`. It starts Vite with `MARGINCE_COMPOSITION_FRONTEND` pointing at the
   composed frontend registry. A unit's routes, its agent tools *and* `#/ext/<name>` are all live on the one port
   that `make dev` prints.

Mark the PR ready only once `make check` is **green** (finished, not still running). The plain stub check keeps passing,
because it is keyed on the *empty* `extensions/` tree. Your unit changes only the composed output, never the
committed `composition/` stub.

## Ship it

**`.gitignore` ignores the folder of a new unit.** It ignores `/extensions/*`, but not a list of allowed ones
(`!/extensions/eu`, …). So a unit from the main project that you mean to ship in the plain tree **must add its
own line**, `!/extensions/<name>`. If it does not, the pull request opens with no extension files, and git also
ignores files you add to the unit later. `git add -f` stages the files once, but leaves the folder ignored. So
it does not take the place of the line.

A unit for one installation only belongs in that installation's own `go.mod`
([install-extensions-as-go-modules.md](install-extensions-as-go-modules.md)), not in `instance/go.mod`. A folder of
it kept under `extensions/` should stay ignored. List its name in `extensions/operator-units`, one per
line, so `TestEveryEnabledExtensionIsTracked` lets it stay ignored. Keep that file ignored too.

Commit **the whole unit folder**: every source and test file, plus its module files (`go.mod`, and `go.sum` if it
uses outside packages). Commit it together with the `.gitignore` line and its lines in `instance/go.mod`. Do **not** commit `build/composition/`,
which is generated and ignored. Leave the tracked `composition/` stub as it is, unless you are changing the plain
baseline. Then follow the normal pull request loop in [CONTRIBUTING.md](../../CONTRIBUTING.md), and merge only when
the gates are green.

## Remove a unit

For a unit this repository ships, remove its `require` and `replace` from `instance/go.mod` and its
`!/extensions/<name>` line from `.gitignore`, then its folder:

```bash
git rm -r extensions/<name>
rm -rf extensions/<name>   # the ignored install output git rm leaves behind
make check-q
```

Use `git rm`, never `mv` or a plain `rm`. `make drift` compares the working tree against the index. So a
`manifest.generated.json` that you delete but do not stage fails the gate, and a moved folder is still a folder
under `extensions/`. Run the `rm -rf` after it. `git rm` takes the tracked files and leaves `node_modules` behind.

A unit for one installation only is not in git. Remove it from that installation's `go.mod`, and its name from
`extensions/operator-units`. Then delete its folder under `extensions/`; there is nothing to stage.

At the next boot the core deletes the objects the removed unit kept with `rt.Objects()`.

No other core file or core test needs an edit. Removing it *turns the unit off* (routes answer 404, the list leaves
the unit out, migrations skip it), but it does **not erase**. The unit's tables and rows, its `extension_secret`
rows and any grants of its RBAC objects inside `role.permissions` all stay. There is no tool to erase them.

Lists, saved views and reports over the unit's record kinds stay, and nothing else breaks:

- A list over one of its kinds reads as health `unavailable`, with no count, no members and no filter. Its
  export answers 422. The Live List check stores it as `invalid` and pauses the rules that watch it as
  `list_unavailable`. It keeps the list's last members, so no one is recorded as having left.
- A saved view over one of its kinds keeps its row. A change to its filter answers 422.
- Its reports leave the report directory, because they are no longer registered.

All of these come back when the unit is composed again. The paused rules stay paused until someone
resumes them. A member who may not read a kind is told nothing about its lists: the library leaves them
out, and a direct read answers 403. A new list, saved view or search over a kind answers the same 422
whether the unit was removed or the caller may not read it.
