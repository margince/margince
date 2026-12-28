<!-- prose:plain -->
# Change a core AI site's prompt and answer

Use this page to change how a core AI task asks its model, for your domain, without a copy of core. A unit states
the change as data in `extensions/<name>/api/ai-task-overrides.yaml`. The unit writes no code that runs
inside a model call. For the AI tasks a unit adds itself, read
[what an extension can use from the core](../reference/extension-capabilities.md).

## Write an entry

```yaml
overrides:
  - task: capture_classify
    site: deal_topic
    mode: append            # append (the default) | prepend | replace
    system: "Our deals are named by project code, for example PRJ-1042."
    reason: "Our deal names are project codes, which the core text does not know."
    answer_schema:          # optional; name only what you add
      properties:
        results:
          items:
            properties:
              why: {anyOf: [{type: string}, {type: "null"}]}
            required: [why]
```

- `task` and `site` name a site of a core task. Only a site marked `overridable: true` in
  `backend/api/ai-tasks.yaml` takes an entry. The build error lists them.
- `system` is the text to add, or to use in place of core's. `replace` swaps core's instructions for yours but keeps
  core's rule about data that is not trusted, so that rule still applies. Write out what else the model needs.
- `reason` is required, 10 to 300 characters. It is kept in the unit manifest and the process log.
- `answer_schema` adds fields to the schema core builds for the call. List a new field in `required` so a strict
  provider accepts it. Write "may be absent" as a value or null. The parser skips a field it does not read.

## What an entry never changes

Core keeps the user message and everything it builds from records. It also keeps the parser, the validators,
the confidence floors, the site list, the data rules, the model tiers and the routing.

A schema patch may narrow an enum, never grow one. It may not change a type or require a field core has.

## Put the unit in the build

Add the unit to `require` in `instance/go.mod`, then run `make build`. It runs `make composition` first. Both steps
are in [build a custom Margince](build-a-custom-margince.md).

## Read the build errors

That step checks each entry. It stops with the unit, the entry and the rule it failed:

| Error | Fix |
|---|---|
| `site ... is not overridable` | Pick a listed site. Other sites follow later. |
| `reason must be 10 to 300 characters` | State why the unit changes the site. |
| `cannot widen an enum` or `may not change` | Keep core's types and enum values; add fields only. |
| `already overrides` | One unit may change a site. Ask the owner of the other unit. |

## Check the audit

- The unit's `manifest.generated.json` lists each entry under `ai_task_overrides`: task, site, mode,
  reason and an override content hash. The hash covers the mode, the unit's text and the schema patch, not the
  final text sent to the model.
- The Extensions and access screen lists each override under "Changes AI wording". A row shows the task and site, how the unit's text meets the core text, and the reason. `GET /v1/extensions` answers the same entries as `ai_task_overrides`, with the hash.
- Each call to a changed site logs the unit, the override content hash and the reason. The call log row keeps them too. Read them as `site_override` in the answer of `GET /ai/calls/{id}`.
- If the router cannot apply an entry, the call uses the core prompt and logs a warning.

Why the router applies it: [AI runtime](../explanation/ai-runtime.md).
