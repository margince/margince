# API compatibility and deprecation

Margince versions the HTTP API through its path prefix, such as `/v1`.
The public contract is [crm.yaml](../../backend/api/crm.yaml). Generated Go and
TypeScript types follow that contract.

## Changes a client must handle

A change breaks compatibility when a request or response that worked before
cannot be used in the same way. Examples include removing or renaming an operation
or field, changing a field's type, making an optional request field required,
removing an accepted request value, or tightening a validation rule.

Adding an optional response field or a new operation does not remove existing
behaviour. Clients should ignore unknown response fields. The compatibility gate
still checks changes to response enums because a strict generated client may
reject a new value.

[check-contract-breaking.sh](../../scripts/check-contract-breaking.sh) checks the
contract against its merge base. An approved compatibility exception does not skip the operation notice
and removal checks.

## The notice window

A deprecated API keeps its callable behaviour and remains in the contract for
at least 3 calendar months from the release that announces its deprecation.
The clock starts at that release's publication
instant. It starts neither at the implementation commit nor when an installation
upgrades. Dates use UTC. A month that lacks the starting day ends on its last day.

Patch releases never remove an API. A removal needs a known stable non-patch
release version, the full notice window, and any later published sunset date.
An unknown release format cannot authorize removal. The ordinary compatibility
gate must also approve the change; the end of the window does not remove an API
or grant an exception by itself.

The current CI lane supplies no removal release version, so whole operations
remain in the contract. A supported non-patch release lane must be added before
removing an operation or retiring its callable behaviour. Deprecation alone
does not authorize replacing callable behaviour with a refusal before these
conditions hold.

A maintainer may ratify removing a named operation without a notice, for an
operation no stable release ever served. Each one is a line in
[contract-ratified-removals.txt](../../scripts/contract-ratified-removals.txt)
with its method, path and reason. The notice check and the compatibility check
both let that one operation go. Every operation not on the list keeps the rules
above.

The shared rules are in
[notice.go](../../backend/internal/platform/apideprecation/notice.go).
The check refuses a removal without a recorded announcement and prevents changes
that backdate a published notice or bring its sunset forward.

## A retired operation

An operation whose behaviour is already gone stays in the contract, still
deprecated, and declares the shared `Retired` response. Calls that pass the
route's authentication and parameter checks answer `410 Gone` with the problem
code `endpoint_retired`. A malformed path parameter receives the parameter
error response instead. A client can act on the declared refusal.

This records an existing retirement; it does not authorize removing more
behaviour before the notice window ends or outside a supported non-patch
release lane. The operation leaves the contract only under the removal rules
above.

A deprecated operation that does not declare `Retired` stays callable. The test
`TestEveryRetiredOperationAnswersItsDeclaredRefusal` in
[retiredroutes_test.go](../../backend/internal/compose/retiredroutes/retiredroutes_test.go)
reads the deprecated operations from the contract. It sends each retired one
through the route table and expects the `410`. It fails when a handler answers
`endpoint_retired` for an operation the contract does not declare retired.

## Mark an operation

Set `deprecated: true` on the operation in `crm.yaml`. Where another operation replaces it,
name that one in the description, in a sentence such as "Use `GET /worklist` instead." Until its
announcing release is published, leave `x-deprecation` absent. The mark publishes a `Link` header pointing
to the API document and this policy. The operation keeps its callable behaviour
unless it already declares `Retired`. The absence
of a publication date gives no permission to remove the operation.

`make api-deprecations` prints each deprecated operation without a notice as Markdown for
the release notes: its route, its operationId, whether it still works and the replacement
the description names. Whoever [cuts the release](../how-to/cut-a-release.md#write-the-notes)
pastes that list into the notes, with its heading, and keeps the start of each line as printed.

After publication, `make api-notice RELEASE=v1.1.0` records the announcing release and its
publication time in `x-deprecation`. It dates an operation when both hold:

- The contract at the release's tag already marked the operation `deprecated`.
- A line under the heading "Deprecated API operations" in the release notes starts as
  `make api-deprecations` prints it, character for character:
  ``- `METHOD /v1/path` (`operationId`)``. Text may follow.

The heading has one to six `#`. Its section ends at the next heading of the same or a higher level,
at a line of only `-` or only `=`, or where the generated half of the notes starts. The command does
not read Markdown. It refuses the release and changes nothing when the mark of a fenced code block or
an HTML comment stands above the section or in it, because the mark can hide a line from a reader.
A mark after the section is fine. It also refuses a second heading with the same text.

The command names every other pending operation and leaves it without a notice. Notes without
that heading date nothing. The command also refuses a draft and a pre-release. A pre-release page
holds only the generated list of changes, so it announces no deprecation. Run `make gen` after
any change to a notice, to regenerate the contract outputs.

The command writes no `sunset_at`. A maintainer may add one by hand to name a planned retirement date.
This is an example of the format, not a record of a release:

```yaml
deprecated: true
x-deprecation:
  release: v1.0.0
  announced_at: '2026-01-31T12:00:00Z'
  sunset_at: '2026-04-30T12:00:00Z'
```

A dated notice adds `Deprecation` as a structured Unix date. A planned retirement
adds `Sunset` as an HTTP date. The formats follow
[RFC 9745](https://www.rfc-editor.org/rfc/rfc9745.html) and
[RFC 8594](https://www.rfc-editor.org/rfc/rfc8594.html). They do not change the
operation's behaviour. The generated route notices also cover parameter errors
and refusals from operation middleware.

Keep the published release and publication date in the contract while it remains
deprecated. Withdrawing deprecation keeps the operation supported; any later
deprecation starts with a new release notice.

Deprecated fields, parameters and enum values also keep the notice window and
patch-release rule. Their markers remain in the contract. The normal
compatibility check refuses breaking changes. Its explicit pre-live and exact
compatibility exceptions can bypass that comparison; this operation notice gate
does not track dates for individual fields, parameters or enum values. Those
exceptions must not be used to remove published fields during their notice window.

The API document includes a generated summary of every deprecated operation,
including operations the agent-specific contract does not otherwise expose.
The JSON document requires sign-in. The second policy link points to this public
page. Refusals made before routing, such as a session check, carry no operation
notice because no operation has been matched yet.
