// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef, useState } from "react";
import { Button } from "../../design-system/button";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { characterCount } from "../../lib/charactercount";

const EXAMPLES: readonly MessageKey[] = [
  "aiInstructions.example.newsletters",
  "aiInstructions.example.recruiting",
  "aiInstructions.example.reports",
  "aiInstructions.example.invoices",
];

export function withExample(text: string, example: string): string {
  return text === "" || text.endsWith("\n")
    ? text + example
    : `${text}\n${example}`;
}

/** Notes a member can start from. Each is added to their own text, which
 *  only the form's Save writes. */
export function ExampleNotes({
  text,
  maxLength,
  onAdd,
}: Readonly<{
  text: string;
  maxLength: number;
  onAdd: (example: string) => void;
}>) {
  const t = useT();
  const heading = useRef<HTMLLegendElement>(null);
  const [added, setAdded] = useState("");
  const refusal = (example: string): MessageKey | undefined => {
    if (text.includes(example)) return "aiInstructions.exampleInNotes";
    return characterCount(withExample(text, example)) > maxLength
      ? "aiInstructions.exampleNoRoom"
      : undefined;
  };
  return (
    <fieldset className="form-stack">
      <legend className="t-name arrival-focus" ref={heading} tabIndex={-1}>
        {t("aiInstructions.examples")}
      </legend>
      <SettingList>
        {EXAMPLES.map((key) => {
          const example = t(key);
          const why = refusal(example);
          return (
            <SettingRow
              key={key}
              label={example}
              description={why && t(why)}
              control={(control) => (
                <Button
                  aria-label={t("aiInstructions.exampleAddNamed", { example })}
                  reasonId={why && control["aria-describedby"]}
                  onClick={() => {
                    onAdd(example);
                    setAdded(example);
                    // The pressed button is about to refuse, which would drop focus.
                    heading.current?.focus({ preventScroll: true });
                  }}
                >
                  {t("aiInstructions.exampleAdd")}
                </Button>
              )}
            />
          );
        })}
      </SettingList>
      <span className="sr-only" role="status">
        {/* Empties once the example leaves the notes, so adding it again is announced. */}
        {added &&
          text.includes(added) &&
          t("aiInstructions.exampleAdded", { example: added })}
      </span>
    </fieldset>
  );
}
