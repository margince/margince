import type { components } from "../../api/schema";
import type { ReadingTone } from "../../design-system/readingtone";
import { calendarDaysUntil } from "../../format/daysuntil";
import {
  formatDayMonth,
  formatMoneyWhole,
  formatNumber,
} from "../../format/format";
import { daysPast } from "../../format/lateness";
import { type Locale, type Translator, translatePlural } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { dealRoleLabel } from "../../lib/recordlabels";
import type { AutoKept, LooksKept } from "./claimlookskept";
import type { TakenOver } from "./claimtakeover";
import { omitted } from "./contact360";
import { claimStandsAlone, listedTaskIds } from "./contactpromises";

type Contact360 = components["schemas"]["Contact360"];

/** One row of an overview card: what it is, the line under it, and either a
 *  figure or a pill at its right. `tick` is a read of a promise's done state. */
export type OverviewRow = Readonly<{
  key: string;
  title: string;
  sub?: string;
  value?: string;
  pill?: Readonly<{ text: string; tone: ReadingTone }>;
  tick?: boolean;
  // A promise of ours nobody holds, which the reader may take over.
  takeable?: boolean;
  takenBy?: TakenOver;
  // An accepted invitation suggests this promise is kept; the reader decides.
  looksKept?: LooksKept;
  // Margince closed this promise; the reader may undo it.
  autoKept?: AutoKept;
}>;

// --- Commitments ----------------------------------------------------------

// ours / theirs / questions, in that order: what WE owe leads, because it is
// the only one entirely within the reader's control. A null prefix key means
// the contact's own name, which no catalog can carry.
const LOOPS: ReadonlyArray<{ kind: string; prefixKey: MessageKey | null }> = [
  { kind: "commitment_ours", prefixKey: "contact.loops.team" },
  { kind: "commitment_theirs", prefixKey: null },
  { kind: "open_question", prefixKey: "contact.loops.question" },
];

type OpenLoop = Readonly<{
  key: string;
  body: string;
  prefixKey: MessageKey | null;
  dueAt: string | null;
  done: boolean;
  theirs: boolean;
  quote?: string;
  takeable: boolean;
  takenBy?: TakenOver;
  looksKept?: LooksKept;
  autoKept?: AutoKept;
}>;

type Claim = NonNullable<Contact360["claims"]>[number];

function autoKeptOf(claim: Claim): AutoKept | undefined {
  if (!claim.auto_kept) {
    return undefined;
  }
  const evidence = claim.auto_kept.evidence;
  return {
    evidence: evidence && {
      guest: evidence.guest_name,
      at: evidence.meeting_at,
      precision: evidence.meeting_precision,
    },
  };
}

/**
 * The promises the record's conversations hold, both ways, with the open
 * questions after them. A claim that became a task is the task's while
 * next_steps lists the task, so it is not listed twice. An open task past the
 * cap leaves its claim here. Once the task is kept, the claim stays as the
 * record that it was kept.
 */
function openLoops(view: Contact360): readonly OpenLoop[] {
  const claims = view.claims ?? [];
  const listed = listedTaskIds(view);
  return LOOPS.flatMap((loop) =>
    claims
      .filter(
        (claim) =>
          claim.kind === loop.kind &&
          claim.status !== "dismissed" &&
          !claim.needs_review &&
          // The listed task's row carries an open claim, taken over or not.
          !(
            claim.status === "open" && listed.has(claim.task_activity_id ?? "")
          ) &&
          (claimStandsAlone(claim, listed) ||
            claim.taken_at ||
            claim.auto_kept ||
            (claim.status === "done" &&
              !listed.has(claim.task_activity_id ?? ""))),
      )
      .map(
        (claim): OpenLoop => ({
          key: claim.id,
          body: claim.body,
          prefixKey: loop.prefixKey,
          dueAt: claim.due_at ?? null,
          done: claim.status === "done",
          theirs: loop.kind === "commitment_theirs",
          quote: claim.source_quote,
          takeable:
            loop.kind === "commitment_ours" &&
            claim.status === "open" &&
            !claim.task_activity_id &&
            !claim.taken_by_user_id,
          looksKept: claim.looks_kept
            ? {
                guest: claim.looks_kept.guest_name,
                at: claim.looks_kept.meeting_at,
                precision: claim.looks_kept.meeting_precision,
              }
            : undefined,
          autoKept: autoKeptOf(claim),
          takenBy: claim.taken_at
            ? { name: claim.taken_by_name ?? null, at: claim.taken_at }
            : undefined,
        }),
      ),
  );
}

// What the band counts as still owed: a finding awaiting review is not an
// obligation yet, and a kept promise no longer is one.
export function hasOpenCommitments(view: Contact360): boolean {
  return openLoops(view).some((loop) => !loop.done);
}

export function commitmentRows(
  view: Contact360,
  firstName: string,
  words: Readonly<{
    nowMs: number;
    t: Translator;
    locale: Locale;
    zone: string;
  }>,
): OverviewRow[] {
  const { t } = words;
  return openLoops(view).map((loop) => {
    const prefix = loop.theirs
      ? firstName
      : loop.prefixKey
        ? t(loop.prefixKey)
        : "";
    return {
      key: loop.key,
      title: prefix ? `${prefix}: ${loop.body}` : loop.body,
      sub: loop.quote
        ? t("commitment.quote", { quote: loop.quote })
        : undefined,
      pill: loopPill(loop, words),
      tick: loop.done,
      takeable: loop.takeable,
      takenBy: loop.takenBy,
      looksKept: loop.looksKept,
      autoKept: loop.autoKept,
    };
  });
}

// A kept promise names no deadline, so a ticked row never reads "overdue".
// Late comes from the instant: a promise 23 hours past due is late by no whole
// days and still late. "Due today" is the reader's calendar day, and any later
// day is named by its date.
function loopPill(
  loop: OpenLoop,
  {
    nowMs,
    t,
    locale,
    zone,
  }: Readonly<{ nowMs: number; t: Translator; locale: Locale; zone: string }>,
): OverviewRow["pill"] {
  if (loop.done) {
    return undefined;
  }
  const dueMs = loop.dueAt ? Date.parse(loop.dueAt) : Number.NaN;
  if (loop.dueAt && !Number.isNaN(dueMs)) {
    const { days, late } = daysPast(dueMs, nowMs);
    if (late) {
      return {
        tone: "danger",
        text:
          days > 0
            ? translatePlural(locale, "contact.loops.overdue", days, {
                count: formatNumber(days, locale),
              })
            : t("contact.loops.overdueUnderDay"),
      };
    }
    const today = calendarDaysUntil(loop.dueAt, zone, new Date(nowMs)) <= 0;
    return today
      ? {
          tone: "warning",
          text: t("contact.loops.due", { when: t("contact.loops.dueToday") }),
        }
      : {
          tone: "neutral",
          text: t("contact.loops.due", {
            when: formatDayMonth(loop.dueAt, locale, zone),
          }),
        };
  }
  return {
    tone: "neutral",
    text: loop.theirs
      ? t("contact.loops.waiting")
      : t("contact.loops.openBadge"),
  };
}

// --- Related deals ----------------------------------------------------------

type RelatedDeal = NonNullable<
  Contact360["commercial"]
>["related_deals"][number];

const BASIS_WORD: Readonly<Record<RelatedDeal["basis"], MessageKey>> = {
  stakeholder: "contact.related.stakeholder",
  meeting: "contact.related.meeting",
  task: "contact.related.task",
};

export type RelatedDealRow = OverviewRow & Readonly<{ dealId: string }>;

type RelatedDealsCard =
  | Readonly<{ state: "withheld" }>
  | Readonly<{
      state: "deals";
      rows: readonly RelatedDealRow[];
      // About the committee of the one deal, drawn only where the contact
      // holds a seat on it.
      foot?: Readonly<{ text: string; tone: ReadingTone }>;
    }>;

/**
 * The open deals tied to this contact, one row each, saying what ties them.
 * A seat shows its role only where one is recorded. A meeting or task filed
 * to both shows no role. The wire says who holds which role and nothing about how
 * engaged each seat is, so the foot says only what the roles say.
 */
export function relatedDealsCard(
  view: Contact360,
  t: Translator,
  locale: Locale,
  recordZone: string,
): RelatedDealsCard {
  const commercial = view.commercial;
  if (!commercial || omitted(view, "commercial")) {
    return { state: "withheld" };
  }
  const related = commercial.related_deals;
  const rows = related.map(({ deal, basis, role }): RelatedDealRow => {
    const roleWord = role ? dealRoleLabel(role, t) : "";
    // The basis is an open enum: a newer server's basis reads as unknown.
    const basisWord = t(labelFor(BASIS_WORD, basis));
    return {
      key: deal.deal_id,
      dealId: deal.deal_id,
      title: deal.title,
      sub: [
        roleWord ? `${basisWord}: ${roleWord}` : basisWord,
        deal.stage,
        // A close date is a date-only value, read in the record's zone so two
        // colleagues quote the same day.
        deal.close_date
          ? t("contact.commercial.closes", {
              date: formatDayMonth(deal.close_date, locale, recordZone),
            })
          : null,
      ]
        .filter(Boolean)
        .join(" · "),
      value:
        deal.amount_minor != null && deal.currency
          ? formatMoneyWhole(deal.amount_minor, deal.currency, locale)
          : undefined,
    };
  });
  return {
    state: "deals",
    rows,
    foot:
      related.length === 1 && related[0]?.basis === "stakeholder"
        ? committeeFoot(view, t, locale)
        : undefined,
  };
}

function committeeFoot(
  view: Contact360,
  t: Translator,
  locale: Locale,
): Readonly<{ text: string; tone: ReadingTone }> {
  const commercial = view.commercial;
  const roles = [
    ...(commercial?.role ? [commercial.role] : []),
    ...(commercial?.committee ?? []).map((member) => member.role),
  ];
  const seated = roles.length;
  return roles.includes("economic_buyer")
    ? {
        tone: "neutral",
        text: translatePlural(locale, "contact.card.committee", seated, {
          count: formatNumber(seated, locale),
        }),
      }
    : { tone: "warning", text: t("contact.card.noEconomicBuyer") };
}

// --- Understanding them ----------------------------------------------------

const MATTERS: ReadonlyArray<{ kind: string; labelKey: MessageKey }> = [
  { kind: "priority", labelKey: "contact.matters.priorities" },
  { kind: "objection", labelKey: "contact.matters.objections" },
  { kind: "success_criterion", labelKey: "contact.matters.successCriteria" },
];

/** The three things a seller asks about a buyer, each with the live claim
 *  that answers it or the honest "nothing captured yet". Null when the
 *  claims are withheld from this reader. */
export function understandingRows(
  view: Contact360,
  t: Translator,
): OverviewRow[] | null {
  if (omitted(view, "claims")) {
    return null;
  }
  const claims = view.claims ?? [];
  return MATTERS.map((row) => {
    const match = liveMatter(claims, row.kind);
    return {
      key: row.kind,
      title: t(row.labelKey),
      sub: match ? match.body : t("contact.matters.absent"),
    };
  });
}

/** Whether any of the three has a live claim, so the card has a row to show. */
export function understandingCaptured(view: Contact360): boolean {
  const claims = omitted(view, "claims") ? [] : (view.claims ?? []);
  return MATTERS.some((row) => liveMatter(claims, row.kind) !== undefined);
}

function liveMatter(claims: NonNullable<Contact360["claims"]>, kind: string) {
  return claims.find(
    (claim) =>
      claim.kind === kind &&
      claim.status !== "dismissed" &&
      !claim.needs_review,
  );
}
