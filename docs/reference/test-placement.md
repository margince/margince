<!-- prose:plain -->
<!-- describes: backend/Makefile scripts/check-rls-store-path.sh .github/workflows/ci.yml -->
# Backend test placement

Test each rule once, in the lowest layer that can see it.

| What must hold | Where to test it |
|---|---|
| Code that works on inputs alone, including parsing, decisions and formatting | A unit test next to the code. |
| Store SQL, transactions, rules the database holds, and the write that records the audit and outbox rows | An integration test on real Postgres. A fake transaction answers with the rows or errors its author set. It cannot show what Postgres does with the SQL, its rules or its locks. |
| A rule about source files, including the path through `database.WithTx` | A gate. The transaction path is checked by [the store-path script](../../scripts/check-rls-store-path.sh). |
| Migrations and data tasks | Their real-Postgres integration suites, using the real migration or task runner. |
| Outbox delivery and relay | The event integration suite with the real outbox and relay. |
| HTTP and MCP contracts | A test through the composed handler for what crosses the wire. A source gate owns parity when two declarations must carry the same value. |
| A benchmark budget | The benchmark and its verdict check. |
| A claim about size, volume or latency, including the plan Postgres picks at volume | A benchmark: a `*_bench_test.go` file tagged `integration && bench`, run by a `make bench-*` target. The gate keeps a small test of the same rule. |
| Wiring from the request to the store | The composed-handler integration suite. Use `live-boot` when the assertion needs the real binary, or a paid lane when it needs a real model. |

A unit or integration test proves that a rule holds, at the smallest size that shows it. To cross a
production cap, it lowers the cap, or copies one written row past it, rather than writing the cap's
real number of rows. One cheap test keeps each cap's real value.

A test sets the time where code takes a
[`clock.Clock`](../../backend/internal/shared/kernel/clock/clock.go) or a `func() time.Time`. New code
that depends on the time takes one of them and does not call `time.Now` itself.

Add a `// integration: <why>` line to an integration test that needs no database. Name the
boundary it crosses that a unit test cannot see.

A unit test inside a package that `internal/compose` imports carries `//go:build !integration`, or
goes in the external `_test` package. Otherwise the integration build compiles `compose` again for
that package's test binary, about 20 seconds of CPU on every build. The integration build fails
such a file (`lane_recompiled_copies` in `scripts/lib-lanebinaries.sh`).

A unit test file in the `internal/compose` package itself carries `//go:build !integration` unless an
integration test uses something it declares. The integration build compiles every untagged test
file of `compose` but never runs its tests.
`TestComposeUnitTestsStayOutOfTheIntegrationBuild` fails such a file.
