// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The account's Focus card, worked out from the company's 360 and its finance
// summary. Each function maps served fields to the card's words in one place.
// So a field the server adds replaces one branch here and nothing in the card.

import type { components } from "../../api/schema";
import type { OverdueReading } from "../../components/financesummary";
import type { FocusSignal, FocusStatus } from "../../design-system/focuscard";
import { ratingTone } from "../../design-system/readingtone";
import { omitted } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { WrittenByWriter } from "../../lib/writtenby";
import { type FinanceRead, moneySignal } from "./company360.money";
import { pipelineSignal } from "./company360.strip";
import { lastTouchSignal } from "./company360lasttouch";
import type { CompanyVerdict, RatedDimension } from "./companystanding";

type Company360 = components["schemas"]["Company360"];

/** The keys of the account's signals, which the status line may light. */
export type CompanySignalKey =
  | "pipeline"
  | "lastContact"
  | "revenue"
  | "engaged";

export type CompanyFocusWords = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
}>;

// The signal each rated dimension is read from.
const DIMENSION_SIGNAL: Readonly<
  Record<RatedDimension["key"], CompanySignalKey>
> = {
  relationship: "lastContact",
  commercial: "pipeline",
  payment: "revenue",
};

/**
 * The status line: the worst rating with its reason, or the dormancy rung
 * with its days. A rating lights the signal it was read from; a rung lights
 * the last contact it counts from.
 */
export function companyFocusStatus(
  verdict: CompanyVerdict,
  sentence: string | undefined,
  writtenBy: WrittenByWriter,
  t: Translator,
): Readonly<{ status: FocusStatus; driving?: CompanySignalKey }> {
  return {
    status: {
      word: t(verdict.word),
      tone: verdict.tone,
      driver: sentence,
      writtenBy,
      // A rating's reason is a row of the Breakdown already.
      repeated:
        (verdict.dimension !== undefined && writtenBy !== "model") || undefined,
    },
    driving: verdict.dimension
      ? DIMENSION_SIGNAL[verdict.dimension]
      : "lastContact",
  };
}

/** The four signals: open pipeline, last contact, revenue with what is
 *  overdue, and how many of its contacts are engaged. */
export function companyFocusSignals(
  view: Company360,
  money: Readonly<{ read: FinanceRead; overdue: OverdueReading | null }>,
  words: CompanyFocusWords,
): FocusSignal[] {
  const relationship = view.health?.relationship?.rating;
  return [
    pipelineSignal(view.state_strip?.commercial, words),
    lastTouchSignal(
      view,
      omitted(view, "last_touch"),
      relationship ? ratingTone(relationship) : undefined,
      words,
    ),
    moneySignal(
      money.read,
      money.overdue,
      view.state_strip?.account.status ?? "unknown",
      words,
    ),
    engagedSignal(view, words),
  ];
}

/**
 * How many of the account's contacts are engaged, by the server's own count
 * (`health.active_contacts`), named newest first. A cut contact list says its
 * total is a floor.
 */
export function engagedSignal(
  view: Company360,
  { t, locale }: CompanyFocusWords,
): FocusSignal {
  const base = { key: "engaged", label: t("co.focus.engaged") };
  if (omitted(view, "contacts")) {
    return { ...base, value: t("record.notShown"), absent: true };
  }
  const contacts = view.contacts?.data ?? [];
  if (contacts.length === 0) {
    return { ...base, value: t("co.focus.noContacts"), absent: true };
  }
  const touched = contacts
    .flatMap((contact) =>
      contact.strength.last_interaction
        ? [{ name: contact.full_name, last: contact.strength.last_interaction }]
        : [],
    )
    .sort((a, b) => Date.parse(b.last) - Date.parse(a.last));
  const engaged = view.health?.active_contacts ?? touched.length;
  const floor = view.contacts?.page.has_more ? "+" : "";
  return {
    ...base,
    value: t("co.focus.engagedOf", {
      engaged: formatNumber(engaged, locale),
      total: `${formatNumber(contacts.length, locale)}${floor}`,
    }),
    detail:
      touched
        .slice(0, Math.min(2, engaged))
        .map((contact) => contact.name)
        .join(", ") || undefined,
    tone: engaged === 0 ? "warning" : undefined,
  };
}
