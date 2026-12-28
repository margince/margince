// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Field } from "../../design-system/atoms";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";

type Pipeline = components["schemas"]["Pipeline"];

/** The open stage from which a deal asks for billing; "" asks only at win. */
export function PipelineBillingSetting({
  pipeline,
  stage,
  onChange,
  disabled,
  error,
}: Readonly<{
  pipeline: Pipeline;
  stage: string;
  onChange: (stage: string) => void;
  disabled: boolean;
  error?: string;
}>) {
  const t = useT();
  const options = [
    { value: "", label: t("pipeline.billingAtWin") },
    ...(pipeline.stages ?? [])
      .filter((open) => open.semantic === "open")
      .map((open) => ({ value: open.id, label: open.name })),
  ];
  return (
    <Field
      label={t("pipeline.billingStage")}
      hint={t("pipeline.billingHint")}
      error={error}
    >
      {(control) => (
        <Select
          {...control}
          value={stage}
          options={options}
          disabled={disabled}
          onChange={onChange}
        />
      )}
    </Field>
  );
}
