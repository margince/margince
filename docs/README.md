<!-- prose:plain -->
# Margince documentation

**Do you only use the product?** The [handbook](handbook/README.md) answers questions
about how to use the app. **Ask your documents** in the app also reads its answers from the handbook.
It also has step-by-step guides for sales and delivery teams. The rest of this tree is for the developer who changes or runs the code.

It is a CRM with one company per installation, and the server refuses a second one. The backend is a Go API under `/v1`, and the React web app ships
on its own. The docs follow the four kinds of [Diátaxis](https://diataxis.fr/), and the pages in
`operations/` say how to install and run Margince. Tutorials help you learn, how-to guides do tasks,
reference pages are to look things up, and explanation pages say why. The
[principles](principles/README.md) answer many questions about the shape of this code before they
start.

**Do you design something a user can see?** [DESIGN.md](../DESIGN.md) holds the look of the app, and
the research behind it. The plan to add it to the app, one pull request per step, is [how-to/adopt-the-design.md](how-to/adopt-the-design.md). It goes on in
[how-to/adopt-the-design-records.md](how-to/adopt-the-design-records.md) for the record pages and
[how-to/adopt-the-design-surfaces.md](how-to/adopt-the-design-surfaces.md) for the rest. The list of web app parts is in
[frontend/src/design-system/README.md](../frontend/src/design-system/README.md).

**AI in Margince?** Start at [reference/which-ai-you-can-use.md](reference/which-ai-you-can-use.md): which AI to use, and its grade. How we test it: [explanation/ai-certification.md](explanation/ai-certification.md) and [explanation/how-we-test-your-ai-assistant.md](explanation/how-we-test-your-ai-assistant.md).

**New to the backend?** Start with [tutorials/getting-started.md](tutorials/getting-started.md), then follow the [reading order](#reading-order-for-a-new-developer) below.

## Map

### Handbook: how to use the product

The one tree here for the user of Margince, not the developer. It has no code and no API, only the app.

- [handbook/README.md](handbook/README.md): records, the pipeline, partners, capture, mail, what the AI
  does and does not do, approvals, offers, documents, retention, seats and settings.
- On a new installation, **Ask your documents** reads its answers from these pages. To write a page
  that can answer a question, and to measure it, read
  [how-to/update-the-handbook.md](how-to/update-the-handbook.md).

### Compliance documents for mail capture

[The list of compliance documents](compliance/README.md) links to the built-in forms.
[The handbook](handbook/compliance.md) shows where to find them in Settings.

### Attacks: what we must do as the maker

What we do when an attacker uses a hole in Margince: who reports it, where, and by which dates. It is
ready before we need it, because the first date comes 24 hours after we learn of the attack.

- [compliance/cra/README.md](compliance/cra/README.md): report forms (CRA Article 14) and the maker's draft compliance documents.
- [how-to/run-margince-securely.md](how-to/run-margince-securely.md): safe setup, security fixes and how to remove data.

### Principles: how this code decides

- [principles/README.md](principles/README.md): the list. Each page gives the rule, a way to check that
  the tree still keeps it, and what it does not ask for.
- [one-source-of-truth.md](principles/one-source-of-truth.md): one place decides each question, and
  module lines decide where that place may be. It has the scan for copies.
- [the-record-is-the-code.md](principles/the-record-is-the-code.md): which source comes first when two disagree.
- [every-mutation-leaves-a-trace.md](principles/every-mutation-leaves-a-trace.md): the data row, the
  audit row and the event commit together.
- [legibility-is-the-product.md](principles/legibility-is-the-product.md): why the code rules are a check that
  can fail.
- [derive-the-obligation.md](principles/derive-the-obligation.md): how to write a check that holds.
- [nothing-here-is-private.md](principles/nothing-here-is-private.md): the public reader, and why a
  working attack takes the private route.

### Tutorials: learn by doing

- [getting-started.md](tutorials/getting-started.md): from a new copy to a running app with a
  workspace.

### How-to: do a task

- [how-to/import-employment-history.md](how-to/import-employment-history.md): import a job history list you buy
  for contacts.
- [how-to/inventory-home-attention.md](how-to/inventory-home-attention.md): count what old data is in the
  Worklist before a repair. It changes nothing.
- [how-to/rename-key-named-deals.md](how-to/rename-key-named-deals.md): rename imported deals whose name
  is the source key. Test with a dry run first. [Deal repairs](how-to/preview-deal-repairs.md): find deals to check by hand.
- [how-to/turn-off-core-features.md](how-to/turn-off-core-features.md): turn off core features in the file.
- [how-to/operate-reporting.md](how-to/operate-reporting.md): run sales reports and their schedules.
- [how-to/pre-register-a-forecast-evaluation.md](how-to/pre-register-a-forecast-evaluation.md): set the values
  a new forecast model is tested against, before it is scored.
- [add-an-endpoint.md](how-to/add-an-endpoint.md): add or change an API call.
- [prove-a-tool-in-the-role-matrix.md](how-to/prove-a-tool-in-the-role-matrix.md): make a new MCP tool show
  ✓ or ✗ for every role.
- [choose-how-a-tool-asks-first.md](how-to/choose-how-a-tool-asks-first.md): choose how an agent tool asks first.
- [add-a-module.md](how-to/add-a-module.md): add a module, or link two modules.
- [add-a-job.md](how-to/add-a-job.md): add a job.
- [add-a-setting.md](how-to/add-a-setting.md): add, rename or remove a setting.
- [add-an-rbac-object.md](how-to/add-an-rbac-object.md): add a new kind of record to RBAC.
- [create-a-workflow.md](how-to/create-a-workflow.md): add a new starter workflow.
- [apply-migrations.md](how-to/apply-migrations.md): write and run a database migration.
- [add-a-data-task.md](how-to/add-a-data-task.md): add a data task.
- [data-tasks.md](explanation/data-tasks.md): how a data task keeps its place.
- [claim-a-red-main.md](how-to/claim-a-red-main.md): say that you fix a red `main` before you start.
- [land-through-develop.md](how-to/land-through-develop.md): merge into `develop` on a shorter CI run, and how
  `develop` reaches `main`.
- [work-on-an-issue.md](how-to/work-on-an-issue.md): check that an issue is free, claim it, and release
  it when you stop.
- [mint-a-passport.md](how-to/mint-a-passport.md): make a passport token for an agent.
- [connect-an-mcp-client.md](how-to/connect-an-mcp-client.md): connect a client to the MCP tools.
- [test-the-rest-surface-end-to-end.md](how-to/test-the-rest-surface-end-to-end.md): test the REST API
- [test-the-mcp-surface-end-to-end.md](how-to/test-the-mcp-surface-end-to-end.md): test the MCP tools
  with a real model (`make e2e-llm`).
- [add-an-mcp-e2e-case.md](how-to/add-an-mcp-e2e-case.md): add a test case for the MCP tools and run it
  on Claude and Codex.
- [improve-mcp-quality.md](how-to/improve-mcp-quality.md): find why a model fails an MCP test, and fix
  the right part.
- [run-the-frontend.md](how-to/run-the-frontend.md): run the web app while you develop.
- [set-up-windows-wsl-development.md](how-to/set-up-windows-wsl-development.md): work on the code
  on Windows, in WSL.
- [move-frontend-code.md](how-to/move-frontend-code.md): put a frontend file in the folder that owns it.
- [reach-a-dev-stack-from-meta-and-zalo.md](how-to/reach-a-dev-stack-from-meta-and-zalo.md): set up a stack on your laptop so
  Meta and Zalo can reach it.
- [connect-a-mailbox.md](how-to/connect-a-mailbox.md): set up mailbox and calendar capture providers.
- [connect-a-shared-mailbox.md](how-to/connect-a-shared-mailbox.md): set up IMAP, Microsoft 365 or Google
  Workspace for a mailbox one team reads, and connect it.
- [Connect team messaging](how-to/connect-team-messaging.md): set up messaging apps.
- [connect-google-groups.md](how-to/connect-google-groups.md): set up Google lookups for the role map.
- [measure-mail-import.md](how-to/measure-mail-import.md): measure a mail import.
- [profile-mail-import.md](how-to/profile-mail-import.md): profile a mail import.
- [enrich-with-a-local-llm.md](how-to/enrich-with-a-local-llm.md): use a local model on Ollama or vLLM.
- [read-what-a-company-runs.md](how-to/read-what-a-company-runs.md): turn on the public lookup of what
  a company runs.
- [check-a-vat-number.md](how-to/check-a-vat-number.md): turn on VAT number checks against the EU
  register, and find why one gets no answer.
- [set-up-outbound-mail.md](how-to/set-up-outbound-mail.md): which mail goes out through which server.
- [set-up-business-messaging.md](how-to/set-up-business-messaging.md): setup, [test steps](how-to/qualify-business-messaging.md), [fixes](how-to/recover-business-messaging.md) and [Telegram](how-to/connect-telegram.md).
- [connect-dispact.md](how-to/connect-dispact.md): connect the Dispact bot, and read what each error means.
- [connect-whatsapp.md](how-to/connect-whatsapp.md): connect a WhatsApp Business number, and set up its webhook. Zalo is [connect-zalo-oa.md](how-to/connect-zalo-oa.md). [renew-whatsapp-meta-access.md](how-to/renew-whatsapp-meta-access.md) is for the 60-day Meta token.
- [set-up-the-meta-app-for-whatsapp.md](how-to/set-up-the-meta-app-for-whatsapp.md): set up and check the shared Meta app behind **Connect with Meta**.
- [import-a-company-spreadsheet.md](how-to/import-a-company-spreadsheet.md): import a CSV file of
  companies over MCP or REST.
- [run-import-jobs.md](how-to/run-import-jobs.md): run the import worker, and read an import that
  has stopped.
- [connect-a-cloud-model-provider.md](how-to/connect-a-cloud-model-provider.md): use your own key for a
  cloud model provider, or [Azure OpenAI](how-to/connect-azure-openai.md).
- [recover-after-a-provider-outage.md](how-to/recover-after-a-provider-outage.md): what to do after a
  model provider goes down.
- [back-up-an-installation.md](how-to/back-up-an-installation.md): which data to copy, when, and who does
  which part.
- [run-a-restore-drill.md](how-to/run-a-restore-drill.md): test that a copy of your data can be
  used, and record the time it takes.
- [rebuild-queue-table-indexes.md](how-to/rebuild-queue-table-indexes.md): repair a small
  database table that is slow after many changes.
- [run-from-container-images.md](how-to/run-from-container-images.md): what each image holds, and
  which part starts first.
- [watch-a-running-installation.md](how-to/watch-a-running-installation.md): what each program can
  measure, and how to watch it.
- [build-a-custom-margince.md](how-to/build-a-custom-margince.md): which extension code a build
  holds, and how to compose one.
- [certify-an-ai-model.md](how-to/certify-an-ai-model.md): test a model against a task before you use it
  (`make e2e-ai`).
- [certify-a-decision-site.md](how-to/certify-a-decision-site.md): test a model for one place in the code
  where it decides.
- [re-certify-the-whole-corpus.md](how-to/re-certify-the-whole-corpus.md): test every model after a change to the whole tree.
- [hunt-for-prompt-conflicts.md](how-to/hunt-for-prompt-conflicts.md): find rules in one prompt that disagree.
- [add-an-ai-task.md](how-to/add-an-ai-task.md): add a new AI task.
- [write-a-certification-case.md](how-to/write-a-certification-case.md): write a test case that
  certifies a model.
- [evaluate-the-home-reviewer.md](how-to/evaluate-the-home-reviewer.md): test a model and its prompt
  on the daily review, in the morning and later in the day. Also [compare-two-home-answers.md](how-to/compare-two-home-answers.md): test a second model against it.
- [design-a-bench-case.md](how-to/design-a-bench-case.md): add a screen to the daily-use speed test
  (`make bench-daily`).
- [register-a-webhook.md](how-to/register-a-webhook.md): send events to your own HTTPS endpoint.
- [add-an-extension.md](how-to/add-an-extension.md): add an extension under `extensions/`. Also [customize-a-deployment.md](how-to/customize-a-deployment.md): choose the extensions to build, change core text, add an app and set settings. And [update-a-messaging-policy-pack.md](how-to/update-a-messaging-policy-pack.md): change the mail rules in `extensions/eu` or `extensions/apac`.
- Extension text: [change core text](how-to/override-core-wording-from-an-extension.md). Extension prompts: [change a core AI site](how-to/override-a-core-ai-site.md). Extension use of core's AI models and files: [what it can use](reference/extension-capabilities.md), [why](explanation/extension-capability-grants.md). Extension apps: [why](explanation/extension-apps-in-the-drawer.md). The first page: [how to change it](how-to/tailor-home-from-an-extension.md), [why](explanation/extension-home-tailoring.md).
- [install-extensions-as-go-modules.md](how-to/install-extensions-as-go-modules.md): turn
  extensions on from `instance/go.mod`, here or in a client's own repository.
- [declare-a-service-member.md](how-to/declare-a-service-member.md): make the account that a timed job
  of an extension runs as.
- [land-companies-and-deals-from-an-extension.md](how-to/land-companies-and-deals-from-an-extension.md): hand the
  core a company or a deal with the id it has in its own system.
- [read-core-records-from-an-extension.md](how-to/read-core-records-from-an-extension.md): read deals, companies
  and other core records from an extension, under the rights of the user.
- [react-to-record-lifecycle-events.md](how-to/react-to-record-lifecycle-events.md): learn when a company or
  two deals or two companies are merged.
- [send-a-notice-from-an-extension.md](how-to/send-a-notice-from-an-extension.md): tell a user or a role about
  a record from an extension.
- [debug-an-ai-task.md](how-to/debug-an-ai-task.md): run one AI task on your own input
  (`make ai-probe`).
- [update-the-handbook.md](how-to/update-the-handbook.md): change the handbook so **Ask your documents** can answer
  from it.
- [cut-a-release.md](how-to/cut-a-release.md): push a `v*` tag to make a GitHub release.

### Reference: look it up

- [API changes](reference/api-compatibility.md): when an API may change.
- [API limits](reference/api-rate-limits.md): request counts and wait times.
- [modules.md](reference/modules.md): each module, what it owns, its tables and its API.
- [entity-model/](reference/entity-model/README.md): every table and field, one page per part
  of the product.
  Generated.
- [webhook-events.md](reference/webhook-events.md): every webhook event and the fields it holds.
  Generated.
- [meeting-brief.md](reference/meeting-brief.md): the brief a user reads before a meeting.
- [worklist-source-census.md](reference/worklist-source-census.md): each source of work the Worklist reads, the
  limit on it, and who it is for.
- [agent-tools.md](reference/agent-tools.md): every agent tool, whether a human must approve it, and the pages
  that go with it.
- [extension-record-kinds-links-signals-and-reports.md](reference/extension-record-kinds-links-signals-and-reports.md): the
  what an extension can add to Margince: its own record kinds, links and reports.
- [record-links.md](reference/record-links.md): typed links for deals, companies and contacts: types,
  rights and routes.
- [extension-privacy-and-retention.md](reference/extension-privacy-and-retention.md): how an extension's data
  follows core's privacy and retention rules.
- [mcp-protocol.md](reference/mcp-protocol.md): how `/mcp` works: message forms, limits and client sign-in.
- [mcp-info.md](reference/mcp-info.md): each MCP tool's text as a client sees it. Generated.
- [ai-prompts.md](reference/ai-prompts.md): every text this build sends to a model. Generated.
- [agent-tool-budget.md](reference/agent-tool-budget.md): what the tool list of each agent costs a
  model. Generated.
- [ai-certification.md](reference/ai-certification.md): the grade of each Margince AI feature on each model. Generated. [open-vs-closed-models.md](reference/open-vs-closed-models.md): open and closed model setups, by grade and cost.
- [mcp-parity.md](reference/mcp-parity.md): how much of the web app an agent can do through MCP. Generated.
- [mcp-tool-roles.md](reference/mcp-tool-roles.md): which role can use which MCP tool, measured by a test. Generated.
- [mcp-tool-coverage.md](reference/mcp-tool-coverage.md): the score of each AI tool a user can connect, per job. Generated.
- [rbac-matrix.md](reference/rbac-matrix.md): what each role may do to each kind of record. Generated.
- [performance-budgets.md](reference/performance-budgets.md): each speed limit and its last
  score. Generated.
- [forecast-model-evaluation.md](reference/forecast-model-evaluation.md): the command that scores past
  forecasts, and the values to set before a new model is tested.
- [benchmark.md](reference/benchmark.md): the daily-use speed test, in short form, for a user
  with no time to read the scores. Generated.
- [supply-chain.md](reference/supply-chain.md): what goes into a build, and how we sign it. [deal-scenario-replay.md](reference/deal-scenario-replay.md): 31 test deals.
- [ci-jobs.md](reference/ci-jobs.md): what each job of the merge check checks.
- [ci-workflows.md](reference/ci-workflows.md): the GitHub workflows that run next to the merge check.
- [platform-toolkit.md](reference/platform-toolkit.md): shared code for every module.
- [gate-patterns.md](reference/gate-patterns.md): the kinds of check, and how each can miss things.
  Read it, and [principles/derive-the-obligation.md](principles/derive-the-obligation.md), before you
  write one.
- [gate-inventory.md](reference/gate-inventory.md): every check in `backend/`, by kind. Generated.
- [configuration.md](reference/configuration.md): every setting of each program.
- [messaging-provider-contracts.md](reference/messaging-provider-contracts.md).
- [what-each-feature-needs.md](reference/what-each-feature-needs.md): the settings each feature needs,
  and what you see while one is missing.
- [programs.md](reference/programs.md): what each program reads that is not a setting.
- [Watch an installation](operations/observability.md): how to watch work, check a problem and show that it is fixed.
- [operator-endpoints.md](reference/operator-endpoints.md) and [job-surfaces.md](reference/job-surfaces.md):
  the checks and numbers the api and the worker serve.
- [send-metrics.md](reference/send-metrics.md): the numbers the api counts for each email Send.
- [worker-diagnostics.md](reference/worker-diagnostics.md): profile the worker, read one site, stop it.
- [feature-settings.md](reference/feature-settings.md), [connectors-and-sign-in.md](reference/connectors-and-sign-in.md),
  [storage-secrets-and-license.md](reference/storage-secrets-and-license.md),
  [data-reset.md](reference/data-reset.md) and [model-binding.md](reference/model-binding.md): how each
  feature reads its settings.
- [extension-doors-for-core-data.md](reference/extension-doors-for-core-data.md): what an extension can read
  and write in core records, and the page for each feature.
- [rest-api.md](reference/rest-api.md): the rules every REST call follows, and where its OpenAPI document is.
- [ai-provider-key-test.md](reference/ai-provider-key-test.md): what the Test button on the Models page
  checks.
- [ai-thinking.md](reference/ai-thinking.md): how much a model thinks before it answers, and where you
  set it.
- [ai-request-settings.md](reference/ai-request-settings.md): the time and thinking limits of each
  task, and the call counts.
- [ai-runtime-fields.md](reference/ai-runtime-fields.md): each field of the AI task contract, and of the
  files that test a model.
- [openrouter-routing-fields.md](reference/openrouter-routing-fields.md): each field of a `routing:`
  setting, the default we ship, and region pins.
- [make-targets.md](reference/make-targets.md): every `make` command.
- [system-requirements.md](operations/system-requirements.md): what an installation needs, on one
  machine or on many.
- [install-from-binaries.md](operations/install-from-binaries.md): build the three
  programs and start them on a host without images.
- [ai-egress.md](reference/ai-egress.md): which AI tasks can send data out of the installation.
  Generated.
- [ai-provider-outages.md](reference/ai-provider-outages.md): what each AI task does while its provider is down. Generated.
- [glossary.md](reference/glossary.md): what each technical name in the plain pages means.
- [record-vocabulary.md](reference/record-vocabulary.md): one name for each kind of record, in the app and in the code.
- [administered-lists.md](reference/administered-lists.md): the two shapes of a list an admin changes, and when to use each.
- [browser-support.md](reference/browser-support.md): the browsers the app supports, and when code may use a web feature.
- [ui-copy-style.md](reference/ui-copy-style.md): how to write English text in the app.
- [docs-prose-style.md](reference/docs-prose-style.md): how to write a doc page.
- [ui-copy-style-de.md](reference/ui-copy-style-de.md): what German text in the app adds.
- [ui-copy-style-vi.md](reference/ui-copy-style-vi.md): what Vietnamese text in the app adds.
- [issue-labels.md](reference/issue-labels.md): every issue label. `AGENTS.md` has the short form.
- [license-release-rule.md](reference/license-release-rule.md): the license date on each release.
  [backend-onboarding.md](explanation/backend-onboarding.md) and `AGENTS.md` have the license line each
  file starts with.
- [sonarcloud-deviations.md](reference/sonarcloud-deviations.md): the SonarCloud findings we keep open,
  and why.

A generated page, and each `perfbench/` record, says so in its first line. Do not change them by hand.

### Explanation: understand the why

- [shared-record-language.md](explanation/shared-record-language.md): text on shared records.
- [text-length-limits.md](explanation/text-length-limits.md): why text fields share length rules.

#### The shape of the system

- [backend-onboarding.md](explanation/backend-onboarding.md): start here. A map of the backend, and the
  order to read it in.
- [outside-ids.md](explanation/outside-ids.md): where a record keeps its id in an outside system,
  and why it has no table of its own.
- [architecture.md](explanation/architecture.md): how the modules work together.
- [contract-first.md](explanation/contract-first.md): how code is built from `crm.yaml`.
- [authorization.md](explanation/authorization.md): where the code checks rights, and what a passport
  is.
- [rbac-roles-and-teams.md](explanation/rbac-roles-and-teams.md): roles, teams, row scope and sharing a
  record.

#### How the code writes a change

- [write-backbone.md](explanation/write-backbone.md): the audit log, the outbox, and who reads the
  events.
- [composition-layer.md](explanation/composition-layer.md): how `internal/compose/` starts the server
  and links the modules.
- [job-fleet.md](explanation/job-fleet.md): how a job is declared, run and failed.
- [prompt-shape.md](explanation/prompt-shape.md): how a prompt is built.
- [ai-certification.md](explanation/ai-certification.md): how we test Margince AI, and how a feature gets its grade.
- [prompt-principles.md](explanation/prompt-principles.md): the rules a prompt keeps, and the checks
  before a merge.
- [raw-capture-part-slimming.md](explanation/raw-capture-part-slimming.md): how a stored mail holds its
  files.
- [custom-fields.md](explanation/custom-fields.md): how a custom field is added to a table.

#### Capture, messages and privacy

- [Mail review](explanation/mail-assessment.md) and [old mail](explanation/mail-assessment-history.md) cover who can change a message.
- [capture-connectors.md](explanation/capture-connectors.md): how mail and chat come in.
- [ingress-gate-and-auto-capture.md](explanation/ingress-gate-and-auto-capture.md): what happens to a
  message once it is in, and where AI helps.
- [mail-history-import.md](explanation/mail-history-import.md): how a new mailbox imports its old mail.
- [channel-capture-parity.md](explanation/channel-capture-parity.md): whose messages a captured chat
  holds.
- [outbound-messaging.md](explanation/outbound-messaging.md): how a message goes out.
- [chat-channel-links.md](explanation/chat-channel-links.md): how a linked deal or project sends its changes to the team chat.
- [outbound-webhooks.md](explanation/outbound-webhooks.md): how events reach a webhook.
- [scheduling.md](explanation/scheduling.md): how the app finds a meeting time.
- [privacy-and-consent.md](explanation/privacy-and-consent.md): whether a message may go, and the GDPR
  rules.
- [messaging-policy-packs.md](explanation/messaging-policy-packs.md): where the mail rules of `extensions/eu`, `extensions/apac` and `extensions/us` are read.

#### AI, search and workflows

- [ai-runtime.md](explanation/ai-runtime.md): how an AI task chooses and calls its model.
- [ai-provider-health.md](explanation/ai-provider-health.md): how we know a model provider is down.
- [ollama-self-hosting.md](explanation/ollama-self-hosting.md): local models in Ollama, measured on one
  small machine in September 2026.
- [vllm-self-hosting.md](explanation/vllm-self-hosting.md): the same machine with vLLM, measured the
  same month.
- [openrouter-upstream-choice.md](explanation/openrouter-upstream-choice.md): how OpenRouter chose a
  host when we measured it, and why the default we ship is what it is.
- [agent-surface.md](explanation/agent-surface.md): how an agent works.
- [ai-provenance-notice.md](explanation/ai-provenance-notice.md): the line on a draft from a model, and
  the EU AI Act rule it does not meet.
- [ai-activity-rail.md](explanation/ai-activity-rail.md): how the app shows what the AI does while it
  works.
- [search-and-retrieval.md](explanation/search-and-retrieval.md): how search finds records.
- [search-box-ask.md](explanation/search-box-ask.md): how search tells a question from a name, and
  which document set answers it.
- [relationship-graph.md](explanation/relationship-graph.md): who on our team knows a contact.
- [company-context.md](explanation/company-context.md): the profile of the company that runs the
  installation. The company record page is below.
- [automation.md](explanation/automation.md): what can start a workflow, and what it can do.

#### The product

- [customer-requests.md](explanation/customer-requests.md): how the app finds and tracks what a customer
  asks for.
- [home-and-worklist.md](explanation/home-and-worklist.md): how the app builds the morning list of work, and
  the review that follows it.
- [worklist-drawer.md](explanation/worklist-drawer.md): how a user works through that list, one row at a time.
- [frontend-architecture.md](explanation/frontend-architecture.md): how the web app is built.
- [pwa.md](explanation/pwa.md): the app you can install from the web.
- [contact-record-page.md](explanation/contact-record-page.md): the contact record page.
- [company-record-page.md](explanation/company-record-page.md): the company record page.
- [concurrent-record-edits.md](explanation/concurrent-record-edits.md): what happens when two users
  change one record.

#### Extensions

- [extensions-at-a-glance.md](explanation/extensions-at-a-glance.md): what an extension can add, in one table.
- [extensibility.md](explanation/extensibility.md): how an extension adds to Margince, and the checks
  that keep it in line.

#### Build and merge

- [ci-pipeline.md](explanation/ci-pipeline.md): how the merge check runs on GitHub, and [test-select.md](explanation/test-select.md) how to choose a pull request's tests (advisory).
- [test-placement.md](reference/test-placement.md): where to put a backend test.
- [ci-image.md](explanation/ci-image.md): the pinned image for GitHub merge checks and when jobs can pull it.

### Run it in production

- [deploy-margince.md](how-to/deploy-margince.md): run Margince on your own servers.
- [install-on-a-server.md](how-to/install-on-a-server.md): run a release on one Linux server, from its files.
- [change-a-setting.md](how-to/change-a-setting.md): change a setting, check it before a start, and see
  where each value comes from.
- [self-hosting.md](explanation/self-hosting.md): why it runs the way it does, and what it does when something fails.
- [deployment.md](deployment.md): the old page, now a pointer to the two above.

## Reading order for a new developer

1. [tutorials/getting-started.md](tutorials/getting-started.md): get it running.
2. [architecture.md](explanation/architecture.md), then [contract-first.md](explanation/contract-first.md),
   then [authorization.md](explanation/authorization.md).
3. [explanation/backend-onboarding.md](explanation/backend-onboarding.md): the map of the code.
4. Then read the page about your change, from the Explanation list above. *How the code writes a
   change* is for most backend changes. For the web app, start at
   [frontend-architecture.md](explanation/frontend-architecture.md).
5. [CONTRIBUTING.md](../CONTRIBUTING.md) and `AGENTS.md`: how to send a change, and the rules it must
   follow.
