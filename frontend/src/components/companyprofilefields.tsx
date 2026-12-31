// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Field, Textarea, TextInput } from "../design-system/atoms";
import type { FieldFaults } from "../design-system/savepage";
import { type Locale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { coldFieldLabel } from "../lib/coldfieldlabels";
import { COMPANY_NAME_MAX } from "../lib/installationcompany";
import { fieldCheckSentence } from "../lib/problem";

// The fields of the installation's own company profile. First-run setup and
// the Settings drawer draw them, so both ask for one minimum.

export type CompanyInput = components["schemas"]["CompanyProfileInput"];

const MULTILINE_FIELDS = new Set<keyof CompanyInput>([
  "offer_summary",
  "icp",
  "value_proposition",
  "customer_pains",
  "desired_outcomes",
  "buying_center",
  "buying_intents",
  "common_objections",
  "sales_motion",
  "history",
]);

/** One field of the profile; `Field` draws the real `<label for>`. */
export function CompanyFieldInput({
  field,
  form,
  faults,
  asked,
  onChange,
}: Readonly<{
  field: keyof CompanyInput;
  form: CompanyInput;
  faults: Pick<FieldFaults, "of" | "edited">;
  /** Set on the one field whose Edit opened this dialog, so focus lands there. */
  asked?: (node: HTMLElement | null) => void;
  onChange: (next: CompanyInput) => void;
}>) {
  const t = useT();
  const value = String(form[field] ?? "");
  const label =
    field === "website"
      ? t("settings.companyWebsite")
      : coldFieldLabel(field, t);
  const change = (next: string) => {
    onChange({ ...form, [field]: next });
    faults.edited(field);
  };
  return (
    <Field label={label} required={isRequired(field)} error={faults.of(field)}>
      {(control) =>
        MULTILINE_FIELDS.has(field) ? (
          <Textarea
            {...control}
            ref={asked}
            value={value}
            onChange={(event) => change(event.target.value)}
          />
        ) : (
          <TextInput
            {...control}
            ref={asked}
            maxLength={field === "display_name" ? COMPANY_NAME_MAX : undefined}
            value={value}
            onChange={(event) => change(event.target.value)}
          />
        )
      }
    </Field>
  );
}

// The semantic minimum a company profile needs before it is saved.
export const REQUIRED_FIELDS = [
  "display_name",
  "offer_summary",
  "icp",
] as const;

const REQUIRED_SET: ReadonlySet<keyof CompanyInput> = new Set<
  keyof CompanyInput
>(REQUIRED_FIELDS);

function isRequired(field: keyof CompanyInput): boolean {
  return REQUIRED_SET.has(field);
}

export function missingCompanyFields(
  form: CompanyInput,
  t: (key: MessageKey) => string,
  locale: Locale,
): ReadonlyMap<string, string> {
  return new Map(
    REQUIRED_FIELDS.filter(
      (field) => String(form[field] ?? "").trim() === "",
    ).map((field) => [
      field,
      fieldCheckSentence("required", locale, coldFieldLabel(field, t)),
    ]),
  );
}

export function trimCompanyInput(form: CompanyInput): CompanyInput {
  return Object.fromEntries(
    Object.entries(form).map(([key, value]) => [
      key,
      typeof value === "string" ? value.trim() : value,
    ]),
  ) as CompanyInput;
}
