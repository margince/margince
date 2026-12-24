<!-- prose:plain -->
<!-- describes: backend/api/crm.yaml backend/api/ai-tasks.yaml backend/tools/contract-overlay backend/tools/gen-stubs backend/tools/gen-agentpolicy backend/tools/gen-aitasks backend/tools/gen-queryenums backend/tools/split-contract backend/tools/contract-imports backend/Makefile -->
# Contract-first

What the product exposes is set by `backend/api/crm.yaml` and the Go code
generated from it. No separate document comes before them. The order of
authority is in [the record is the code](../principles/the-record-is-the-code.md).
Below: how that contract becomes Go, and why drift blocks a merge.

## The contract decides

`backend/api/crm.yaml` (OpenAPI 3.1) is the API surface that decides.
Nothing is exposed that is not in it, and everything in it exists at
runtime from the first day:

1. `make gen` turns the 3.1 contract into a 3.0 copy (`tools/contract-overlay`)
   and runs `oapi-codegen` over it.
   That builds the request and response types and the `chi` `ServerInterface`.
   `tools/split-contract` then splits that output by tag, as the next section says.
   All of it lives in `internal/contracts/`, generated and never edited by hand.
2. `tools/gen-stubs` derives one **501 stub** per contract operation
   (`internal/compose/stubs_gen.go`). Nothing embeds it. `Server` implements
   the whole interface itself, so an operation with no handler fails the build.
   A module handler that cannot serve yet answers a clear 501, never a silent 404.
3. `tools/gen-agentpolicy` derives the agent access table from the contract's
   `x-mcp-tool` and `x-agent-access` notes. It **fails the generate step** for any
   operation that changes data and carries neither. So an endpoint with no
   tier cannot ship.
4. `tools/gen-aitasks` builds the **AI task contract**
   (`backend/api/ai-tasks.yaml`, the task, tier and ladder table) into
   `internal/modules/ai/tasks_gen.go`. `tools/gen-config` reads the tier
   names from there into the routing shape in `config/margince.schema.json`.
   So the runtime's task registry and the operator's config check both derive
   from that contract.
5. `tools/gen-queryenums` lists every query parameter, on any method, that the
   contract closes to a string enum. It also lists each whole-number one with a
   lowest value (`internal/compose/queryenums_gen.go`). The server answers 422
   for a value outside the enum or below that floor. It also lists every parameter an
   operation declares (`internal/compose/queryguard/declared_gen.go`), and the server
   answers 422 for a key outside that list. No handler needs its own check.

## One package per tag

The generated code is split so that a change to one tag builds again only the code
that uses it. `internal/contracts` keeps the router and the `ServerInterface`, and only
`internal/compose` imports it. Each tag's models go in their own package below it:
Deals in `internal/contracts/deals` as `dealsapi`. A model that more than one tag
uses goes in `internal/contracts/common`, with everything it uses.

Platform code may import only `common` and `events`, because every module imports
`storekit`. A schema platform code needs carries `x-shared-model: true`, which pins it
to `common`. `go-arch-lint` keeps modules off the server package, and
`gates/contractlayers_test.go` keeps platform code off the tag packages.

A contract change can move a model, for example when a second tag starts to use it.
So `make gen` runs `tools/contract-imports` after it generates the contract, and the
callers follow the model to its new package.

## Drift is merge-blocking

`make drift` generates everything again and fails on any change. It runs
`git diff --exit-code` over `*_gen.go`, `internal/contracts/` and
`config/margince.schema.json`. That gate is part of `make check`, so:

- editing a generated file by hand fails the build;
- changing the contract without generating again fails the build;
- changing what a generate tool writes, even in one place, shows in review.

## Changing the surface

The order is always **contract first, then code**. Edit `crm.yaml`, generate again (`make gen`), and
write the handler in the module that owns the operation, in place of the generated stub. Then let
`make check` prove that the contract, the generated files and the code agree. The step-by-step list is a
how-to: **[how-to/add-an-endpoint.md](../how-to/add-an-endpoint.md)**.
