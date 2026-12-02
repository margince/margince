import { describe, expect, it } from "vitest";
import { translate } from "../i18n";
import type { MagicLine } from "./magic.queries";
import { lineSentence } from "./magiccopy";

function lineWith(key: string, fields: string): MagicLine {
  // Only `summary` and `lane` are read by lineSentence.
  return { lane: "done", summary: { key, values: { fields } } } as MagicLine;
}

describe("lineSentence for a task completion written with other fields", () => {
  const t = (
    key: Parameters<typeof translate>[1],
    params?: Record<string, string>,
  ) => translate("en", key, params);

  it("says the completion as a verb and lists only the other fields", () => {
    expect(
      lineSentence(
        lineWith("magic.action.task_done_fields_changed", "subject"),
        t,
      ),
    ).toBe("Marked the task done and changed Subject");
  });

  it("says a reopen as a verb", () => {
    expect(
      lineSentence(
        lineWith("magic.action.task_reopened_fields_changed", "subject"),
        t,
      ),
    ).toBe("Reopened the task and changed Subject");
  });
});
