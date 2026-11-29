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
| Wiring from the request to the store | The composed-handler integration suite. Use `live-boot` when the assertion needs the real binary, or a paid lane when it needs a real model. |

Add a `// integration: <why>` line to an integration test that needs no database. Name the
boundary it crosses that a unit test cannot see.
