// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Field, TextInput } from "../../design-system/field";
import { useT } from "../../i18n";

const SAMPLE_COMPANY = "Acme GmbH";
const NAME_LIMIT = 120;

// The runes values.WithoutZeroWidth drops before CleanDealNameTemplate reads placeholders.
const DRAWS_NOTHING =
  /[\u180E\u200B\u2060\uFEFF\u115F\u1160\u2800\u3164\uFFA0]/g;

// A function replacement, so a "$" in the pipeline name stays literal as the
// server keeps it.
function exampleName(template: string, pipeline: string): string {
  const name = template
    .replaceAll(DRAWS_NOTHING, "")
    .replaceAll("{company}", SAMPLE_COMPANY)
    .replaceAll("{pipeline}", () => pipeline)
    .trim();
  return name === ""
    ? SAMPLE_COMPANY
    : Array.from(name).slice(0, NAME_LIMIT).join("");
}

/** The template a deal Margince opens itself is named after, with a preview. */
export function PipelineDealNameSetting({
  pipelineName,
  template,
  onChange,
  disabled,
  error,
}: Readonly<{
  pipelineName: string;
  template: string;
  onChange: (template: string) => void;
  disabled: boolean;
  error?: string;
}>) {
  const t = useT();
  return (
    <Field
      label={t("pipeline.dealNameTemplate")}
      hint={
        <>
          {t("pipeline.dealNameTemplateHint")}{" "}
          {t("pipeline.dealNameTemplateExample", {
            name: exampleName(template, pipelineName),
          })}
        </>
      }
      error={error}
    >
      {(control) => (
        <TextInput
          {...control}
          value={template}
          maxLength={NAME_LIMIT}
          placeholder={t("pipeline.dealNameTemplatePlaceholder")}
          disabled={disabled}
          onChange={(event) => onChange(event.target.value)}
        />
      )}
    </Field>
  );
}
