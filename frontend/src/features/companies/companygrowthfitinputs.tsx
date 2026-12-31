// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { useSectionEdit } from "../../components/sectionedit";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { ClampedText } from "../../design-system/focuscard.evidence";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { Plus } from "../../design-system/icons";
import { profileFieldLabel } from "../../format/companyprofilelabels";
import { type Translator, useT } from "../../i18n";
import { factFieldLabelKey } from "../../lib/factview";
import { useCompanyFacts } from "./companyfacts.query";
import { AddFactForm } from "./companyfactspanel";
import { useLandingAfter } from "./companyopenedits";
import { useCompanyEditGate } from "./companyrail";
import { SidecarFieldDialog } from "./companyraildetails";
import { useCompanyEdit } from "./companyrailedit";
import {
  type EvidenceClaim,
  EvidenceVerdict,
  factClaim,
  profileFieldClaim,
  useClaimCorrection,
  useCompanyProfileFields,
} from "./evidenceverdict";
import "./companygrowthfit.css";

type Company = components["schemas"]["Company"];
type DataCompleteness = components["schemas"]["DataCompleteness"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];
type ProfileField = components["schemas"]["CompanyProfileField"];
type ProfileFieldKey = components["parameters"]["ProfileFieldKey"];
type CompanyFact = components["schemas"]["CompanyFact"];
type FactField = CompanyFact["field"];

// Where each input is recorded. An input the contract gains without a home here
// is missing from the last list, which fails the type check.
const PROFILE_INPUTS = [
  "offer_summary",
  "icp",
  "buying_center",
  "buying_intents",
] as const satisfies readonly (GrowthFitInput & ProfileFieldKey)[];
const FACT_INPUTS = [
  "employee_range",
  "technology",
] as const satisfies readonly (GrowthFitInput & FactField)[];
const COMPANY_INPUTS: Record<
  Exclude<
    GrowthFitInput,
    (typeof PROFILE_INPUTS)[number] | (typeof FACT_INPUTS)[number]
  >,
  "industry"
> = { industry: "industry" };

type InputHome =
  | Readonly<{ in: "profile"; field: (typeof PROFILE_INPUTS)[number] }>
  | Readonly<{ in: "facts"; field: (typeof FACT_INPUTS)[number] }>
  | Readonly<{ in: "company"; field: "industry" }>;

/** The home of an input, or undefined for one a newer server sends. */
function homeOf(input: GrowthFitInput): InputHome | undefined {
  const profile = PROFILE_INPUTS.find((field) => field === input);
  if (profile) return { in: "profile", field: profile };
  const fact = FACT_INPUTS.find((field) => field === input);
  if (fact) return { in: "facts", field: fact };
  return Object.hasOwn(COMPANY_INPUTS, input)
    ? { in: "company", field: "industry" }
    : undefined;
}

function inputLabel(input: GrowthFitInput, t: Translator): string {
  const home = homeOf(input);
  return home?.in === "facts"
    ? t(factFieldLabelKey(home.field))
    : profileFieldLabel(home?.field ?? input, t);
}

/**
 * The inputs that do not count toward the fit. A missing one opens its editor;
 * one that is recorded and out of date asks for a verdict on its value. One
 * whose read failed may be either, so it is only named, beside the retry.
 */
export function GrowthFitInputs({
  company,
  completeness,
  onEditing,
}: Readonly<{
  company: Company;
  completeness: DataCompleteness;
  // Hears whether an editor is open, so the caller keeps these inputs drawn.
  onEditing?: (editing: boolean) => void;
}>) {
  const { canEdit } = useCompanyEditGate(company);
  const profile = useCompanyProfileFields(company.id);
  const facts = useCompanyFacts(company.id);
  const editors = useInputEditors(company, canEdit, profile.data ?? []);
  useEffect(() => {
    if (!editors.open) return;
    onEditing?.(true);
    return () => onEditing?.(false);
  }, [editors.open, onEditing]);
  return (
    <>
      <InputLists
        company={company}
        gaps={gapsOf(completeness, editors.stating)}
        profile={profile}
        facts={facts}
        canEdit={canEdit}
        editors={editors}
      />
      {/* Outside the lists: a refetch may take away the row that opened it. */}
      {editors.element}
    </>
  );
}

const fitChapter = () => document.getElementById("co-fit");

type Adding = Readonly<{
  field: ProfileFieldKey;
  // The stored row as the editor opened, absent for a field nobody has stated.
  row: ProfileField | undefined;
}>;

/** What is being edited, and the one dialog that edits it. */
function useInputEditors(
  company: Company,
  canEdit: boolean,
  fields: readonly ProfileField[],
) {
  const t = useT();
  const holder = { id: company.id, is_anchor: company.is_anchor === true };
  const correction = useClaimCorrection(holder, canEdit);
  const industry = useSectionEdit(useCompanyEdit(company, canEdit), {
    label: inputLabel("industry", t),
    keys: ["industry"],
  });
  const [adding, setAdding] = useState<Adding>();
  const [addOpen, setAddOpen] = useState(false);
  const [statingSize, setStatingSize] = useState(false);
  const adds = addOpen && canEdit;
  const stating = statingSize && canEdit;
  const inDialog = correction.open || industry.open || adds;
  useLandingAfter(inDialog, fitChapter);
  return {
    open: inDialog || stating,
    /** The input whose form is open in its own row, which must stay drawn. */
    stating: stating ? ("employee_range" as const) : undefined,
    onStated: () => setStatingSize(false),
    correct: correction.correct,
    /** What adds this input, or undefined when this reader cannot. */
    addOf: (input: GrowthFitInput): (() => void) | undefined => {
      const home = homeOf(input);
      if (!home || !canEdit) return undefined;
      if (home.in === "company") return industry.edit?.onEdit;
      if (home.in === "facts") {
        return home.field === "employee_range"
          ? () => setStatingSize(true)
          : undefined;
      }
      return () => {
        const row = fields.find((one) => one.field === home.field);
        setAdding({ field: home.field, row });
        setAddOpen(true);
      };
    },
    element: (
      <>
        {correction.element}
        {industry.element}
        {adding && (
          <SidecarFieldDialog
            key={adding.field}
            companyId={holder.id}
            anchor={holder.is_anchor}
            field={adding.field}
            row={adding.row}
            label={profileFieldLabel(adding.field, t)}
            open={adds}
            multiline
            onClose={() => setAddOpen(false)}
          />
        )}
      </>
    ),
  };
}

type InputEditors = ReturnType<typeof useInputEditors>;

function InputLists({
  company,
  gaps,
  profile,
  facts,
  canEdit,
  editors,
}: Readonly<{
  company: Company;
  gaps: readonly GrowthFitInput[];
  profile: ReturnType<typeof useCompanyProfileFields>;
  facts: ReturnType<typeof useCompanyFacts>;
  canEdit: boolean;
  editors: InputEditors;
}>) {
  const t = useT();
  const missingId = useId();
  const staleId = useId();
  // Until both reads settle, a stale input would show as a missing one.
  if (gaps.length === 0 || !profile.isFetched || !facts.isFetched) {
    return null;
  }
  const failed = [
    { home: "profile", query: profile },
    { home: "facts", query: facts },
  ].flatMap(({ home, query }) => {
    const inputs = gaps.filter((input) => homeOf(input)?.in === home);
    return query.data || inputs.length === 0 ? [] : [{ home, query, inputs }];
  });
  const known = gaps.filter(
    (input) => !failed.some((one) => one.inputs.includes(input)),
  );
  const stale = known.flatMap((input) => {
    const claim =
      input === editors.stating
        ? undefined
        : staleClaim(company, input, profile.data ?? [], facts.data ?? []);
    return claim ? [{ input, claim }] : [];
  });
  const missing = known.filter(
    (input) => !stale.some((one) => one.input === input),
  );
  return (
    <div className="co-fit-gaps">
      {missing.length > 0 && (
        <div className="co-fit-missing">
          <p id={missingId} className="co-fit-gaps-label">
            {t("co.growthFit.missingList")}
          </p>
          <ul aria-labelledby={missingId}>
            {missing.map((input) => (
              <InputRow key={input}>
                <MissingInput
                  company={company}
                  input={input}
                  onAdd={editors.addOf(input)}
                  stating={input === editors.stating}
                  onStated={editors.onStated}
                />
              </InputRow>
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
              <InputRow key={input}>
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
                  anchor={company.is_anchor === true}
                  claim={claim}
                  canEdit={canEdit}
                  outdated
                  onCorrect={editors.correct}
                />
              </InputRow>
            ))}
          </ul>
        </div>
      )}
      {failed.map(({ home, query, inputs }) => (
        <UnreadInputs key={home} query={query} inputs={inputs} />
      ))}
    </div>
  );
}

// An answer that counts the input takes its row away, with the focus in it.
function InputRow({ children }: Readonly<{ children: ReactNode }>) {
  const row = useRef<HTMLLIElement>(null);
  useFocusHandoff(row, fitChapter, { preventScroll: true, afterCommit: true });
  return <li ref={row}>{children}</li>;
}

function UnreadInputs({
  query,
  inputs,
}: Readonly<{
  query: Readonly<{
    error: unknown;
    isFetching: boolean;
    refetch: () => unknown;
  }>;
  inputs: readonly GrowthFitInput[];
}>) {
  const t = useT();
  const labelId = useId();
  const box = useRef<HTMLDivElement>(null);
  useFocusHandoff(box, fitChapter, { preventScroll: true, afterCommit: true });
  return (
    <div className="co-fit-missing" ref={box}>
      <p id={labelId} className="co-fit-gaps-label">
        {t("connectionOutcomes.unread")}
      </p>
      <ul aria-labelledby={labelId}>
        {inputs.map((input) => (
          <li key={input}>{inputLabel(input, t)}</li>
        ))}
      </ul>
      <ErrorLine inline error={query.error} />
      <Button
        variant="link"
        pending={query.isFetching}
        onClick={() => query.refetch()}
      >
        {t("common.retry")}
      </Button>
    </div>
  );
}

// An older server sends no per-input states and still names what is missing.
// The `held` input stays in its place, whether it still counts as missing or not.
function gapsOf(
  completeness: DataCompleteness,
  held: GrowthFitInput | undefined,
): readonly GrowthFitInput[] {
  if (Array.isArray(completeness.inputs)) {
    return completeness.inputs
      .filter((state) => !state.present || state.input === held)
      .map((state) => state.input);
  }
  const missing = completeness.missing ?? [];
  return held && !missing.includes(held) ? [...missing, held] : missing;
}

// The recorded value behind an input that does not count: it has aged out.
function staleClaim(
  company: Company,
  input: GrowthFitInput,
  fields: readonly ProfileField[],
  facts: readonly CompanyFact[],
): EvidenceClaim | undefined {
  const home = homeOf(input);
  if (home?.in === "facts") {
    const fact = facts.find(
      (one) => one.field === home.field && one.value.trim(),
    );
    return fact && factClaim(company.id, fact);
  }
  const field = fields.find(
    (one) => one.field === home?.field && one.value.trim(),
  );
  return field && profileFieldClaim(company.id, field);
}

function focusFirstInput(form: HTMLDivElement | null) {
  form?.querySelector("input")?.focus();
}

function MissingInput({
  company,
  input,
  onAdd,
  stating,
  onStated,
}: Readonly<{
  company: Company;
  input: GrowthFitInput;
  onAdd: (() => void) | undefined;
  stating: boolean;
  onStated: () => void;
}>) {
  const t = useT();
  const opener = useRef<HTMLButtonElement>(null);
  const label = inputLabel(input, t);
  return (
    <>
      {onAdd ? (
        <Button
          ref={opener}
          variant="link"
          onClick={onAdd}
          aria-label={t("co.profile.addField", { field: label })}
        >
          <Plus aria-hidden />
          {label}
        </Button>
      ) : (
        label
      )}
      {input === "technology" && (
        <>
          {" "}
          <span className="t-caption">{t("co.growthFit.fromSiteRead")}</span>
        </>
      )}
      {stating && (
        <div ref={focusFirstInput} className="co-fit-stating">
          <AddFactForm
            companyId={company.id}
            anchor={company.is_anchor === true}
            only="company:employee_range"
            onDone={() => {
              onStated();
              opener.current?.focus();
            }}
          />
        </div>
      )}
    </>
  );
}
