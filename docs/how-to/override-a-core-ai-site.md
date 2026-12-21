<!-- prose:plain -->
# Override a core AI site's prompt and answer

Use this page to change how a core AI task asks its model, for your domain, without forking core. A unit
states the change as data in `extensions/<name>/api/ai-task-overrides.yaml`. The unit writes no code that runs
inside a model call. For the AI tasks a unit adds itself, read
[what an extension can use from the core](../reference/extension-capabilities.md).

## Write an override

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
  `backend/api/ai-tasks.yaml` takes an override. The build error lists them.
- `system` is the text to add, or to use in place of core's. `replace` drops core's own instructions, so
  restate what the model needs.
- `reason` is required, 10 to 300 characters. Settings shows it.
- `answer_schema` is a patch. It adds fields to the schema core builds for the call. A new field may be
  listed in `required` so a strict provider accepts it; spell "may be absent" as a value or null. The parser
  ignores a field it does not read, so the answer still parses as before.

## What an override never changes

The user message and everything core builds from records, the parser, the validators, the confidence floors,
the site list, the data rules, the model tiers and the routing. A schema patch may narrow an enum, never widen
one, and may not change a type or require a field core already has.

## Read the build errors

`make composition` checks each entry and stops with the unit, the entry and the rule it broke:

| Error | Fix |
|---|---|
| `site ... is not overridable` | Pick a listed site. Other sites follow in later changes. |
| `reason must be 10 to 300 characters` | State why the unit changes the site. |
| `cannot widen an enum` or `may not change` | Keep core's types and enum values; add fields only. |
| `already overrides` | One unit may change a site. Talk to the other unit's owner. |

## Check the audit

- The unit's `manifest.generated.json` lists each override under `ai_task_overrides`: task, site, mode,
  reason and the hash of the text in force.
- Each call to an overridden site logs the unit, the hash and the reason.
- If the router cannot apply an override, such as a schema that no longer merges, the call uses the core
  prompt and logs a warning.

Why the router applies it: [AI runtime](../explanation/ai-runtime.md).
