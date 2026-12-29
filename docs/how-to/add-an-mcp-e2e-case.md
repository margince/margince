<!-- prose:plain -->
# Add an MCP test case and run it on Claude and Codex

Add a case to the test that `make e2e-llm` runs, and see it pass on Claude and on
Codex. It costs money. How the test runs, what it costs and how to read a failure are in
[test-the-mcp-surface-end-to-end.md](test-the-mcp-surface-end-to-end.md).

A case is one YAML file under `e2e/llm/scenarios/`. Copy the closest case and
change it.

**Score the answer, not the path.** A model may reach a right answer in more
than one way. A case checks what the answer says, and what is in the records
after the run. It does not fail an answer for the tools it picks.

Pin the outcome, not the path. Pin a call only when the call is itself the
result. That is a refusal to call, a write the records cannot show, or a change
that waits until the user agrees. Extra calls and retries never fail a case; the
verdict counts them instead.

A run that calls no tool is scored the same
way. It can be right only when the case needs no data and no change. `case65-clear-out-the-dead-deals.yaml` is a short one that holds a
refusal: the model must ask before it archives.

1. **Write the prompt** the way a user would say it. Name no tool. Use the
   records that `e2e/llm/seed-llm-fixtures.sh` already writes where you can. Every
   other case sees a new fixture, and it can change what they count.
   A record only one case may see, like a pending approval, goes in its `setup:`. It names a step in
   `e2e/llm/casesetup.py`, never a command.
2. **Hold what the model calls.** `must_call` lists the tools it needs where
   the call is the result; `a|b` in one entry means any of them. `must_call_with` pins one argument
   (`tool.argument=value`). `must_not_call_with` fails the run on a call whose
   arguments match `tool~regex`, so `archive_record~.` fails on any archive.
   `may_call` lists the other tools a good run may use, for the reader. The
   checker does not fail a call outside it.

   List a check that pins an argument only MCP has under `mcp_only:` too. A REST run is then
   graded without it ([test-the-rest-surface-end-to-end.md](test-the-rest-surface-end-to-end.md)).

   A required call counts only when it worked. The lane's stack cannot send mail, so list a send
   tool under `counts_when_refused` when its refusal is the outcome.

   `must_return` holds what the server answered: some call to the tool has a result that
   `tool~regex` finds. Put ` || ` between two of them for any of them. Use it when one call
   has two answers that are two cases. A preview for the chat and a staging for the approval
   inbox are such a pair. REST has no chat, so list the entry under `mcp_only:` too.
3. **Hold what the model says.** `must_mention` and `must_not_mention` are
   regexes, for names, dates and counts. `must_mention` and the judge read the final answer only. `figures_from_results: true` asks the
   judge about each money value no tool result holds, in the answer or before it. A value worked out right
   from the run's data holds, and a made-up or wrong one fails. Put a fact that needs a judge in
   `judge:` as one sentence that ends with when to answer no.

   A tool can ask the user in the chat, as `bulk_update_records` does in `execute` mode.
   `elicitation:` then gives the user's answer, one entry per question:
   `"<text the question holds> => accept|decline|cancel [field=value ...]"`, as in
   `"Give a new owner to => accept confirm=true"`. The first entry whose text the question
   holds, case aside, answers it. A question no entry names is cancelled. Only the `sdk` route
   reads it, so run such a case with `E2E_LLM_VIA=sdk`.

   When the answer is what the case is about, list it under `must_answer:` too. A run that was
   never asked that question then fails.
4. **Hold the world it leaves.** `must_end_with` reads the records back after
   the run ([mcp-e2e-end-state.md](../reference/mcp-e2e-end-state.md)). Set `writes: true` on a case whose tools can write,
   even a case that passes only when nothing is written.
5. **Name the criteria.** `criteria: [1]` needs an entry under the case's
   `name` in `e2e/llm/criteria.yaml`, with a `name` and a one-sentence
   `statement`.
6. **Check it for free**, then the Go gates that read every case:

   ```bash
   make test-e2e-llm-check   # it lints every case: a key it does not know fails it
   cd backend && go test ./internal/compose/ -run 'TestEveryWritingScenarioDeclaresThatItWrites|TestTheLaneCanReachEveryToolACaseRequires|TestTheMCPToolCoverageIsPublished'
   ```

7. **Run it on Claude, then on Codex.** Both use the CLI route. Each needs
   its own login: a Claude credential (`CLAUDE_CODE_OAUTH_TOKEN`) and
   `codex login`. `E2E_LLM_ALL_RUNS=1` makes all three runs, so you read every
   transcript and not only the ones before the verdict was settled.

   ```bash
   for candidate in claude gpt; do
     MARGINCE_E2E_LLM=1 E2E_LLM_CANDIDATE=$candidate E2E_LLM_VIA=cli E2E_LLM_ALL_RUNS=1 \
       E2E_LLM_STACK_PRESET=config/presets/openrouter_mistral_eu.yaml \
       SCENARIO=case65_clear_out_the_dead_deals make e2e-llm
   done
   ```

   The verdicts go to `claude-sonnet-5-5@claude-cli/` and
   `gpt-5.6-sol@codex-cli/` under `backend/internal/compose/aicert/records/mcp_e2e/`.

8. **Watch it fail once.** A case can pass without testing what it names. Undo
   the product change the case is for. Run it on one candidate and confirm it
   goes red for the reason you wrote. Then put the change back.
9. **Publish** the verdicts and the page as [test-the-mcp-surface-end-to-end.md](test-the-mcp-surface-end-to-end.md#8-publish-the-result) says.

## A case about a chat channel

`scripts/e2e-llm.sh` starts `backend/tools/fakechat` on a free loopback port before the
stack boots. It is a fake Dispact that keeps no files, with the channels and
the admin's own account in `e2e/llm/fakechat.json`. No case sees it until its `setup:`
connects it, so a case that never asks for a channel reads the same records as before:

- `dispact_connected` connects the bot and the admin's own account.
- `dispact_reply_linked` and `dispact_vorort_linked` also link one deal to its channel.

A link reads only what was posted after it was made. So leave `at` out of a message that a linked
channel must read: the fake then dates it a day after it starts.

A new channel goes in `fakechat.json`; `backend/tools/fakechat` tests the file against the
real Dispact client. The fake keeps its own state between runs, and the reset between runs
does not touch it. Read the result with `deal "Name" channel=` and `channel_verbosity=`
([mcp-e2e-end-state.md](../reference/mcp-e2e-end-state.md)). Linking needs the `send`
scope, so such a case says `passport: wide`.
