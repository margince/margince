// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useRef, useState } from "react";
import type { components } from "../api/schema";
import { Avatar, Badge, Button } from "../design-system/atoms";
import { ExpanderChevron } from "../design-system/disclosure";
import { FieldGrid, FieldRow } from "../design-system/fieldgrid";
import {
  type FoldEnds,
  useFocusHandBack,
  useFold,
} from "../design-system/fold";
import { IconAction } from "../design-system/iconaction";
import { formatNumber } from "../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { valueFor } from "../lib/labelfor";
import { ACTION_PARAM, QUALIFY_ACTION } from "../lib/leads.address";
import { navigate } from "../lib/router";
import { EntityRef } from "./entityref";
import "./vcardimport.css";

type VCardResult = components["schemas"]["VCardImportResult"];
type VCardField = components["schemas"]["VCardImportField"];
type Outcome = VCardResult["outcome"];
type StatedAction = Exclude<VCardField["action"], "not_in_card">;

/** Each field the report names, under the label the contact page gives it.
 * The report and the record then call one field by one name. */
const FIELD_LABELS: Readonly<Record<VCardField["field"], MessageKey>> = {
  name: "contacts.name",
  email: "contacts.email",
  phone: "contact.enriched.field.phone",
  mobile_phone: "field.phoneMobile",
  title: "contact.enriched.field.title",
  company_name: "contact.enriched.field.company_name",
  address: "contact.enriched.field.address",
  linkedin: "contact.enriched.field.linkedin",
  website: "contact.enriched.field.website",
};

/** What the import did with a field the card stated: its badge, and its count
 * on the card's line. A field the card left out is listed apart. */
const ACTIONS: Readonly<
  Record<StatedAction, Readonly<{ label: MessageKey; tally: PluralBase }>>
> = {
  imported: {
    label: "vcardImport.field.imported",
    tally: "vcardImport.tally.imported",
  },
  replaced: {
    label: "vcardImport.field.replaced",
    tally: "vcardImport.tally.replaced",
  },
  kept: { label: "vcardImport.field.kept", tally: "vcardImport.tally.kept" },
};

/** What each outcome is called, counted and toned. Green wrote a contact, amber
 * asks the reader to choose, indigo waits on a reading a model made. */
export const OUTCOMES: Readonly<
  Record<
    Outcome,
    Readonly<{
      label: MessageKey;
      count: PluralBase;
      tone: "success" | "warning" | "ai" | "default";
    }>
  >
> = {
  created: {
    label: "vcardImport.outcome.created",
    count: "vcardImport.count.created",
    tone: "success",
  },
  updated: {
    label: "vcardImport.outcome.updated",
    count: "vcardImport.count.updated",
    tone: "success",
  },
  needs_review: {
    label: "vcardImport.outcome.needsReview",
    count: "vcardImport.count.needsReview",
    tone: "warning",
  },
  proposed: {
    label: "vcardImport.outcome.proposed",
    count: "vcardImport.count.proposed",
    tone: "ai",
  },
  skipped: {
    label: "vcardImport.outcome.skipped",
    count: "vcardImport.count.skipped",
    tone: "default",
  },
};

/** The outcomes that wrote a contact, so the name opens it. */
const WROTE: ReadonlySet<Outcome> = new Set(["created", "updated"]);

/** One card on one row: who, what happened in words, the outcome, and its
 * fields under the name when the reader opens them. */
export function CardRow({ card }: Readonly<{ card: VCardResult }>) {
  const t = useT();
  const outcome = valueFor(OUTCOMES, card.outcome, undefined);
  const fields = card.fields ?? [];
  const detailId = useId();
  // A replaced value is the line a reader checks, so its card arrives open.
  const [open, setOpen] = useState(() =>
    fields.some((f) => f.action === "replaced"),
  );
  return (
    <li className="vcard-import-card" data-open={open || undefined}>
      {/* A card nothing wrote has no record id; its name keeps one card in one colour. */}
      <span className="vcard-import-card-avatar">
        <Avatar
          identity={card.contact_id ?? card.full_name}
          name={card.full_name}
        />
      </span>
      <div className="vcard-import-card-main">
        <p className="vcard-import-card-name">
          {card.contact_id && WROTE.has(card.outcome) ? (
            <EntityRef
              kind="contact"
              id={card.contact_id}
              name={card.full_name}
              newTab
            />
          ) : (
            card.full_name
          )}
        </p>
        <FieldTally fields={fields} />
        {card.reason && <p className="t-caption">{card.reason}</p>}
        {card.lead_id && <HeldLeadVerbs leadId={card.lead_id} />}
      </div>
      {/* An outcome this build has no name for comes from a newer server;
          the word it sent is still worth showing. */}
      <span className="vcard-import-card-outcome">
        <Badge job="status" tone={outcome?.tone ?? "default"}>
          {outcome ? t(outcome.label) : card.outcome}
        </Badge>
      </span>
      {fields.length > 0 && (
        <>
          <span className="vcard-import-card-toggle">
            <IconAction
              label={t("vcardImport.fieldsOf", { name: card.full_name })}
              icon={<ExpanderChevron />}
              disclosure={{ expanded: open, controls: detailId }}
              onClick={() => setOpen(!open)}
            />
          </span>
          <CardFold id={detailId} open={open}>
            <CardFields fields={fields} />
          </CardFold>
        </>
      )}
    </li>
  );
}

/** The card's line in words: how many fields each action took, in one row. */
function FieldTally({ fields }: Readonly<{ fields: readonly VCardField[] }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const parts = Object.entries(ACTIONS).flatMap(([action, { tally }]) => {
    const count = fields.filter((f) => f.action === action).length;
    if (count === 0) return [];
    return [plural(tally, count, { count: formatNumber(count, locale) })];
  });
  if (parts.length === 0) return null;
  return <p className="t-caption">{parts.join(" · ")}</p>;
}

const detailEnds: FoldEnds = (box) => ({
  shut: 0,
  open: box.firstElementChild?.getBoundingClientRect().height ?? 0,
});

// Mounted while shut so the toggle's aria-controls always resolves; its content
// only while open, and through the close.
function CardFold({
  id,
  open,
  children,
}: Readonly<{ id: string; open: boolean; children: ReactNode }>) {
  const box = useRef<HTMLDivElement>(null);
  const shown = useFold(box, open, detailEnds);
  useFocusHandBack(id, open);
  return (
    <div ref={box} id={id} className="vcard-import-card-fold">
      {shown && (
        <div className="vcard-import-card-detail" inert={!open}>
          <div className="vcard-import-card-plate">{children}</div>
        </div>
      )}
    </div>
  );
}

/** A card skipped because its contact is already a lead created nothing. The
 * reader converts the lead in its Qualify dialog, or opens it. */
function HeldLeadVerbs({ leadId }: Readonly<{ leadId: string }>) {
  const t = useT();
  return (
    <div className="vcard-import-card-verbs">
      <Button
        type="button"
        onClick={() =>
          navigate(
            { screen: "leads", id: leadId },
            new Map([[ACTION_PARAM, QUALIFY_ACTION]]),
          )
        }
      >
        {t("contact.leadHeld.convert")}
      </Button>
      <Button
        type="button"
        variant="link"
        onClick={() => navigate({ screen: "leads", id: leadId })}
      >
        {t("contact.leadHeld.open")}
      </Button>
    </div>
  );
}

function CardFields({ fields }: Readonly<{ fields: readonly VCardField[] }>) {
  const t = useT();
  const label = (field: VCardField["field"]) => {
    const key = valueFor(FIELD_LABELS, field, undefined);
    return key ? t(key) : field;
  };
  const stated = fields.filter((f) => f.action !== "not_in_card");
  const absent = fields.filter((f) => f.action === "not_in_card");
  return (
    <div className="vcard-import-fields" data-testid="vcard-import-fields">
      {stated.length > 0 && (
        <FieldGrid>
          {stated.map((f) => {
            const action =
              f.action === "not_in_card"
                ? undefined
                : valueFor(ACTIONS, f.action, undefined);
            return (
              <FieldRow
                key={`${f.field}:${f.value ?? ""}`}
                label={label(f.field)}
              >
                <span className="vcard-import-field" data-action={f.action}>
                  <span>{f.value}</span>
                  <Badge job="status">
                    {action ? t(action.label) : f.action}
                  </Badge>
                </span>
              </FieldRow>
            );
          })}
        </FieldGrid>
      )}
      {stated.some((f) => f.action === "replaced") && (
        <p className="t-caption">{t("vcardImport.field.restorable")}</p>
      )}
      {absent.length > 0 && (
        <p className="t-caption" data-testid="vcard-import-absent">
          {t("vcardImport.field.notInCard")}{" "}
          {absent.map((f) => label(f.field)).join(", ")}
        </p>
      )}
    </div>
  );
}
