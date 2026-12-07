import { describe, expect, it } from "vitest";
import { translate } from "../i18n";
import { line } from "../testing/magic.fixtures";
import type { MagicLine } from "./magic.queries";
import { lineSentence } from "./magiccopy";

function lineWith(key: string, fields: string): MagicLine {
  return line({ summary: { key, values: { fields } } });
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
    ).toBe(t("magic.action.task_done_fields_changed", { fields: "Subject" }));
  });

  it("says a reopen as a verb", () => {
    expect(
      lineSentence(
        lineWith("magic.action.task_reopened_fields_changed", "subject"),
        t,
      ),
    ).toBe(
      t("magic.action.task_reopened_fields_changed", { fields: "Subject" }),
    );
  });
});
