import { Bot, Circle, ShieldCheck } from "lucide-react";
import type { components } from "../../api/schema";
import { Field, Textarea, TextInput } from "../../design-system/atoms";
import { ChoiceList } from "../../design-system/choicelist";
import { Heading } from "../../design-system/heading";
import {
  ConfidenceMeter,
  confidenceLevel,
  EvidenceChip,
  ProvenanceTag,
} from "../../design-system/trust";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { coldFieldLabel } from "../../lib/coldfieldlabels";
import {
  type CompanyDraft,
  type CompanyFieldName,
  CUSTOMER_FIELDS,
  type FieldGrounding,
  isMultilineField,
  isRequired,
  LEGAL_IDENTITY_FIELDS,
  OFFER_FIELDS,
  provenanceOf,
  SALES_FIELDS,
} from "./onboarding";
import {
  CapNotice,
  type FactSelection,
  saveDisabled,
  useFactSelection,
} from "./onboarding-facts";

// The reviewable company form: the field groups at the house form rhythm,
// grounded values carrying their evidence and provenance, plus the
// legal-entity choice and the fact selection. The conversational shell
// hosts it as the "edit fields directly" escape hatch.

type CompanySiteRead = components["schemas"]["CompanySiteRead"];
type CompanySiteReadFact = components["schemas"]["CompanySiteReadFact"];
type CompanySiteReadLegalEntity =
  components["schemas"]["CompanySiteReadLegalEntity"];

export function CompanyStep({
  draft,
  setField,
  read,
  missingRequired,
  selectedFactKeys,
  setSelectedFactKeys,
  onPickEntity,
  onFieldBlur,
  embedded = false,
}: Readonly<{
  draft: CompanyDraft;
  setField: (field: CompanyFieldName, value: string) => void;
  onPickEntity: (entity: CompanySiteReadLegalEntity) => void;
  read: CompanySiteRead | null;
  missingRequired: readonly CompanyFieldName[];
  selectedFactKeys: readonly string[];
  setSelectedFactKeys: (keys: string[]) => void;
  onFieldBlur: () => void;
  embedded?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const pagesRead = read ? (read.pages_read ?? read.pages.length) : 0;
  // The contract ceiling on `selected_fact_keys` is the selection model's to
  // enforce, wherever a fact is picked: this form's cards and the fact table's
  // checkboxes write the same key list, so they refuse on the same terms.
  const factSelection = useFactSelection(
    read?.facts ?? [],
    selectedFactKeys,
    setSelectedFactKeys,
  );

  return (
    <section className={embedded ? "ob-company-review" : "ob-panel"}>
      {!embedded && (
        <>
          <div className="kick">{t("ob.s1.kick")}</div>
          <Heading size="xlarge" className="ttl">
            {t("ob.s1.title")}
          </Heading>
        </>
      )}

      {read && (
        <div className="confirm-origin t-caption">
          <ShieldCheck aria-hidden />
          <span>
            {plural("ob.confirmWebsite", pagesRead, {
              count: formatNumber(pagesRead, locale),
            })}
          </span>
        </div>
      )}

      {missingRequired.length > 0 && (
        <div className="urlnote err">
          <Circle aria-hidden />{" "}
          {t("ob.s1.requiredMissing", {
            fields: missingRequired
              .map((field) => coldFieldLabel(field, t))
              .join(", "),
          })}
        </div>
      )}

      {/* One .form-stack carries the whole form at the house 8/12 rhythm; the
          two groups are separated by labeled dividers (the create-form
          pattern), not by per-field margins. */}
      <div className="form-stack ob-companyform">
        <p className="form-divider t-label">{t("ob.s1.identityLabel")}</p>
        <LegalEntityChoice read={read} draft={draft} onPick={onPickEntity} />
        <CompanyFieldList
          fields={LEGAL_IDENTITY_FIELDS}
          draft={draft}
          missingRequired={missingRequired}
          setField={setField}
          onBlur={onFieldBlur}
        />

        <p className="form-divider t-label">{t("ob.s1.offerLabel")}</p>
        <CompanyFieldList
          fields={OFFER_FIELDS}
          draft={draft}
          missingRequired={missingRequired}
          setField={setField}
          onBlur={onFieldBlur}
        />

        <p className="form-divider t-label">{t("ob.s1.customerLabel")}</p>
        <CompanyFieldList
          fields={CUSTOMER_FIELDS}
          draft={draft}
          missingRequired={missingRequired}
          setField={setField}
          onBlur={onFieldBlur}
        />

        <p className="form-divider t-label">{t("ob.s1.salesLabel")}</p>
        <CompanyFieldList
          fields={SALES_FIELDS}
          draft={draft}
          missingRequired={missingRequired}
          setField={setField}
          onBlur={onFieldBlur}
        />
      </div>

      {read && read.facts.length > 0 && (
        <details className="confirm-facts">
          {/* Collapsed by default: a hundred evidence cards between the form
              and the Continue button turns a review into a scroll. The
              summary states what is selected, which is the only thing a
              human needs unless they want to change it. */}
          <summary>
            <span className="t-eyebrow">{t("ob.factsTitle")}</span>
            <span>
              {t("ob.factsSelected", {
                selected: formatNumber(selectedFactKeys.length, locale),
                total: formatNumber(read.facts.length, locale),
              })}
            </span>
          </summary>
          <p className="ob-sub">{t("ob.factsSub")}</p>
          <CapNotice atCap={factSelection.atCap} locale={locale} />
          <FactChoice facts={read.facts} selection={factSelection} />
        </details>
      )}
    </section>
  );
}

function CompanyFieldList({
  fields,
  draft,
  missingRequired,
  setField,
  onBlur,
}: Readonly<{
  fields: readonly Exclude<CompanyFieldName, "website">[];
  draft: CompanyDraft;
  missingRequired: readonly CompanyFieldName[];
  setField: (field: CompanyFieldName, value: string) => void;
  onBlur: () => void;
}>) {
  const t = useT();
  return fields.map((field) => (
    <CompanyFormField
      key={field}
      field={field}
      value={draft.values[field]}
      grounded={provenanceOf(draft, field)}
      edited={draft.edited.has(field)}
      required={isRequired(field)}
      error={missingRequired.includes(field) ? t("ob.s1.fieldRequired") : null}
      multiline={isMultilineField(field)}
      onChange={(value) => setField(field, value)}
      onBlur={onBlur}
    />
  ));
}

const factId = (fact: CompanySiteReadFact) => `${fact.field}:${fact.value_key}`;

// The facts to keep, one plate each: the kind of fact, the fact, and the words
// it was read from.
function FactChoice({
  facts,
  selection,
}: Readonly<{
  facts: readonly CompanySiteReadFact[];
  selection: FactSelection;
}>) {
  const t = useT();
  return (
    <ChoiceList
      className="confirm-facts-choice"
      legend={t("ob.factsTitle")}
      hideLegend
      multiple
      layout="cards"
      value={facts.filter(selection.isSelected).map(factId)}
      choices={facts.map((fact) => ({
        value: factId(fact),
        label: coldFieldLabel(fact.field, t),
        description: (
          <>
            <span className="confirm-fact-value">{fact.value}</span>
            {choiceLines([fact.evidence_snippet])}
          </>
        ),
        disabled: saveDisabled(selection, selection.isSelected(fact)),
      }))}
      onChange={(next) => {
        // Through `toggle`, not `next` whole: `next` holds this read's facts
        // alone, so writing it drops a key kept from an earlier read.
        const pressed = facts.find(
          (fact) => next.includes(factId(fact)) !== selection.isSelected(fact),
        );
        if (pressed !== undefined) {
          selection.toggle(pressed);
        }
      }}
    />
  );
}

// Nothing at all for a choice with no line, so its plate keeps no empty row.
function choiceLines(lines: readonly (string | undefined)[]) {
  const printed = new Set(lines.filter((line) => line !== undefined));
  printed.delete("");
  return printed.size === 0
    ? undefined
    : [...printed].map((line) => (
        <span key={line} className="confirm-choice-line">
          {line}
        </span>
      ));
}

// The legal-entity choice. A group's imprint states one block per company
// — registered name, address, register number — and the read refuses to
// guess which of them the installation belongs to, because picking wrong
// writes another company's legal identity into this one's CRM. So it
// offers what it read and the human answers in one click, instead of
// retyping five lines the page already printed.
//
// One entity needs no question: the read already filled the fields.
function LegalEntityChoice({
  read,
  draft,
  onPick,
}: Readonly<{
  read: CompanySiteRead | null;
  draft: CompanyDraft;
  onPick: (entity: CompanySiteReadLegalEntity) => void;
}>) {
  const t = useT();
  const entities = read?.legal_entities ?? [];
  if (entities.length < 2) {
    return null;
  }
  const chosen = chosenEntity(entities, draft);
  return (
    <ChoiceList
      className="legal-choice"
      legend={t("ob.legalTitle")}
      detail={<p className="ob-sub">{t("ob.legalSub")}</p>}
      layout="cards"
      value={chosen === undefined ? "" : String(entities.indexOf(chosen))}
      choices={entities.map((entity, index) => ({
        // The position, because two entities may share every word they print.
        value: String(index),
        label: entity.name,
        // Both numbers, because either may be the only one a notice printed.
        description: choiceLines([
          entity.registered_address,
          entity.register_number,
          entity.vat_number,
        ]),
      }))}
      onChange={(index) => {
        const picked = entities[Number(index)];
        if (picked !== undefined) {
          onPick(picked);
        }
      }}
    />
  );
}

// The entity the draft names. Where several share that name, the page and the
// address the draft took with it say which one was picked.
function chosenEntity(
  entities: readonly CompanySiteReadLegalEntity[],
  draft: CompanyDraft,
): CompanySiteReadLegalEntity | undefined {
  const name = draft.values.legal_name.trim();
  const named = entities.filter(
    (entity) => name !== "" && entity.name === name,
  );
  const samePage = named.filter(
    (entity) => entity.source_url === draft.grounded.legal_name?.source_url,
  );
  return (
    samePage.find(
      (entity) =>
        entity.registered_address === draft.values.registered_address,
    ) ??
    samePage[0] ??
    named[0]
  );
}

function CompanyFormField({
  field,
  value,
  grounded,
  edited,
  required,
  error,
  multiline,
  onChange,
  onBlur,
}: Readonly<{
  field: CompanyFieldName;
  value: string;
  grounded: FieldGrounding | null;
  edited: boolean;
  required: boolean;
  error: string | null;
  multiline?: boolean;
  onChange: (v: string) => void;
  onBlur: () => void;
}>) {
  const t = useT();
  // A grounding can be real without carrying a score: a legal block the human
  // chose from the read's candidates has the page it was printed on and, when
  // the read captured one, a verbatim quote — but nothing ever measured a
  // confidence for it, so no meter is drawn rather than a made-up band. Same
  // for the quote: no snippet, no chip, never an empty one. A snippet of
  // nothing but whitespace is no snippet — a chip drawn around it would claim
  // proof the read never captured.
  const level = confidenceLevel(grounded?.confidence);
  const snippet = grounded?.evidence_snippet;
  const quote = snippet !== undefined && snippet.trim() !== "" ? snippet : null;
  // The design-system field, so onboarding gets no bespoke label, refusal or
  // input styling — the form must read as the same product as every other
  // screen. The trust adornments (confidence, read-from-site, typed-by-you)
  // ride the label; the evidence chip sits under the control it is proof for,
  // which is why it is rendered beside the control rather than after the field.
  return (
    <Field
      label={
        <>
          {coldFieldLabel(field, t)}{" "}
          {level && <ConfidenceMeter level={level} />}
          {grounded && (
            <span className="rfprov">
              <Bot aria-hidden /> {t("ob.readFromSite")}
            </span>
          )}
          {edited && (
            <ProvenanceTag provenance={{ kind: "human", self: true }} />
          )}
        </>
      }
      required={required}
      error={error ?? undefined}
    >
      {(control) => (
        <>
          {multiline ? (
            <Textarea
              {...control}
              value={value}
              onChange={(e) => onChange(e.target.value)}
              onBlur={onBlur}
            />
          ) : (
            <TextInput
              {...control}
              value={value}
              onChange={(e) => onChange(e.target.value)}
              onBlur={onBlur}
            />
          )}
          {grounded && quote !== null && (
            <EvidenceChip
              evidence={{
                snippet: quote,
                // source_url is carried only by url-sourced evidence; text and
                // self-description evidence names its origin instead of
                // linking.
                source: grounded.source_url ?? t("ob.readFromSite"),
              }}
            />
          )}
        </>
      )}
    </Field>
  );
}
