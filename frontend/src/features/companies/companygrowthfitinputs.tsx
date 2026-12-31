// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, type Ref, useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { useSectionEdit } from "../../components/sectionedit";
import { Button } from "../../design-system/atoms";
import { ClampedText } from "../../design-system/focuscard.evidence";
import { Plus } from "../../design-system/icons";
import { profileFieldLabel } from "../../format/companyprofilelabels";
import { type Translator, useT } from "../../i18n";
import { factFieldLabelKey } from "../../lib/factview";
import { valueFor } from "../../lib/labelfor";
import { useCompanyFacts } from "./companyfacts.query";
import { AddFactForm } from "./companyfactspanel";
import { useCompanyEditGate } from "./companyrail";
import { useSidecarFieldFlow } from "./companyraildetails";
import { useCompanyEdit } from "./companyrailedit";
import {
  type EvidenceClaim,
  EvidenceVerdict,
  factClaim,
  profileFieldClaim,
  useCompanyProfileFields,
} from "./evidenceverdict";
import "./companygrowthfit.css";

type Company = components["schemas"]["Company"];
type DataCompleteness = components["schemas"]["DataCompleteness"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];
type ProfileField = components["schemas"]["CompanyProfileField"];
type ProfileFieldKey = components["parameters"]["ProfileFieldKey"];
type CompanyFact = components["schemas"]["CompanyFact"];

// Where each input is recorded. A full record, so an input the contract gains
// without a home here fails the type check.
const INPUT_HOMES: Record<
  GrowthFitInput,
  | Readonly<{ in: "profile"; field: ProfileFieldKey }>
  | Readonly<{ in: "company"; field: "industry" }>
  | Readonly<{ in: "facts"; field: "employee_range" | "technology" }>
> = {
  offer_summary: { in: "profile", field: "offer_summary" },
  icp: { in: "profile", field: "icp" },
  industry: { in: "company", field: "industry" },
  buying_center: { in: "profile", field: "buying_center" },
  buying_intents: { in: "profile", field: "buying_intents" },
  employee_range: { in: "facts", field: "employee_range" },
  technology: { in: "facts", field: "technology" },
};

function inputLabel(input: GrowthFitInput, t: Translator): string {
  const home = valueFor(INPUT_HOMES, input, undefined);
  return home?.in === "facts"
    ? t(factFieldLabelKey(home.field))
    : profileFieldLabel(home?.field ?? input, t);
}

/**
 * The inputs that do not count toward the fit. A missing one opens its editor;
 * one that is recorded and out of date asks for a verdict on its value.
 */
export function GrowthFitInputs({
  company,
  completeness,
}: Readonly<{ company: Company; completeness: DataCompleteness }>) {
  const t = useT();
  const missingId = useId();
  const staleId = useId();
  const { canEdit } = useCompanyEditGate(company);
  const profile = useCompanyProfileFields(company.id);
  const facts = useCompanyFacts(company.id);
  const gaps = gapsOf(completeness);
  // Until both reads settle, a stale input would show as a missing one.
  if (gaps.length === 0 || profile.isPending || facts.isPending) {
    return null;
  }
  const stale = gaps.flatMap((input) => {
    const claim = staleClaim(company, input, profile.data, facts.data);
    return claim ? [{ input, claim }] : [];
  });
  // An input whose read failed may well be recorded, so it is not called missing.
  const missing = gaps.filter(
    (input) =>
      !stale.some((one) => one.input === input) &&
      (valueFor(INPUT_HOMES, input, undefined)?.in === "facts"
        ? facts.data
        : profile.data),
  );
  if (missing.length + stale.length === 0) {
    return null;
  }
  const anchor = company.is_anchor === true;
  return (
    <div className="co-fit-gaps">
      {missing.length > 0 && (
        <div className="co-fit-missing">
          <p id={missingId} className="co-fit-gaps-label">
            {t("co.growthFit.missingList")}
          </p>
          <ul aria-labelledby={missingId}>
            {missing.map((input) => (
              <li key={`${company.id}:${input}`}>
                <MissingInput
                  company={company}
                  input={input}
                  canEdit={canEdit}
                  fields={profile.data}
                />
              </li>
            ))}
          </ul>
        </div>
      )}
      {stale.length > 0 && (
        <div>
          <p id={staleId} className="co-fit-gaps-label">
            {t("co.growthFit.staleList")}
          </p>
          <ul className="co-fit-stale" aria-labelledby={staleId}>
            {stale.map(({ input, claim }) => (
              <li key={`${company.id}:${input}`}>
                <span className="co-fit-stale-name">
                  {inputLabel(input, t)}
                </span>
                <div>
                  <ClampedText
                    text={claim.value}
                    className="co-fit-stale-value"
                  />
                </div>
                <EvidenceVerdict
                  companyId={company.id}
                  anchor={anchor}
                  claim={claim}
                  canEdit={canEdit}
                  outdated
                />
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}

// An older server sends no per-input states and still names what is missing.
function gapsOf(completeness: DataCompleteness): readonly GrowthFitInput[] {
  return Array.isArray(completeness.inputs)
    ? completeness.inputs
        .filter((state) => !state.present)
        .map((state) => state.input)
    : (completeness.missing ?? []);
}

// The recorded value behind an input that does not count: it has aged out.
function staleClaim(
  company: Company,
  input: GrowthFitInput,
  fields: readonly ProfileField[] | undefined,
  facts: readonly CompanyFact[] | undefined,
): EvidenceClaim | undefined {
  const home = valueFor(INPUT_HOMES, input, undefined);
  if (home?.in === "facts") {
    const fact = facts?.find(
      (one) => one.field === home.field && one.value.trim(),
    );
    return fact && factClaim(company.id, fact);
  }
  const field = fields?.find(
    (one) => one.field === home?.field && one.value.trim(),
  );
  return field && profileFieldClaim(company.id, field);
}

type MissingProps = Readonly<{
  company: Company;
  input: GrowthFitInput;
  canEdit: boolean;
  // Undefined when the read failed, so no edit overwrites an unseen value.
  fields: readonly ProfileField[] | undefined;
}>;

function MissingInput(props: MissingProps) {
  const t = useT();
  const { input } = props;
  const home = valueFor(INPUT_HOMES, input, undefined);
  const label = inputLabel(input, t);
  if (home?.in === "profile") {
    return <MissingProfileField {...props} field={home.field} label={label} />;
  }
  if (home?.in === "company") {
    return <MissingIndustry {...props} label={label} />;
  }
  if (home?.field === "technology") {
    return (
      <>
        {label}{" "}
        <span className="t-caption">{t("co.growthFit.fromSiteRead")}</span>
      </>
    );
  }
  if (home?.field === "employee_range") {
    return <MissingSize {...props} label={label} />;
  }
  return <>{label}</>;
}

function MissingProfileField({
  company,
  canEdit,
  fields,
  field,
  label,
}: MissingProps & Readonly<{ field: ProfileFieldKey; label: string }>) {
  const flow = useSidecarFieldFlow({
    companyId: company.id,
    anchor: company.is_anchor === true,
    fields: fields ?? [],
    fieldsLoaded: fields !== undefined,
    field,
    label,
    canEdit,
    multiline: true,
  });
  return (
    <AddInput label={label} onAdd={flow.open}>
      {flow.element}
    </AddInput>
  );
}

function MissingIndustry({
  company,
  canEdit,
  label,
}: MissingProps & Readonly<{ label: string }>) {
  const industry = useSectionEdit(useCompanyEdit(company, canEdit), {
    label,
    keys: ["industry"],
  });
  return (
    <AddInput label={label} onAdd={industry.edit?.onEdit}>
      {industry.element}
    </AddInput>
  );
}

function focusFirstInput(form: HTMLDivElement | null) {
  form?.querySelector("input")?.focus();
}

function MissingSize({
  company,
  canEdit,
  label,
}: MissingProps & Readonly<{ label: string }>) {
  const [stating, setStating] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  return (
    <AddInput
      label={label}
      onAdd={canEdit ? () => setStating(true) : undefined}
      opener={opener}
    >
      {stating && canEdit && (
        <div ref={focusFirstInput} className="co-fit-stating">
          <AddFactForm
            companyId={company.id}
            anchor={company.is_anchor === true}
            only="company:employee_range"
            onDone={() => {
              setStating(false);
              opener.current?.focus();
            }}
          />
        </div>
      )}
    </AddInput>
  );
}

function AddInput({
  label,
  onAdd,
  opener,
  children,
}: Readonly<{
  label: string;
  onAdd?: () => void;
  opener?: Ref<HTMLButtonElement>;
  children?: ReactNode;
}>) {
  const t = useT();
  if (!onAdd) {
    return <>{label}</>;
  }
  return (
    <>
      <Button
        ref={opener}
        variant="link"
        onClick={onAdd}
        aria-label={t("co.profile.addField", { field: label })}
      >
        <Plus aria-hidden />
        {label}
      </Button>
      {children}
    </>
  );
}
