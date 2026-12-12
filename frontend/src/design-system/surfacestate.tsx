// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { formatNumber } from "../format/format";
import { listFormat } from "../format/formatters";
import { useLocale, usePlural, useT } from "../i18n";
import { Button, PendingBody } from "./atoms";
import { Eyebrow, type EyebrowElement } from "./eyebrow";
import "./surfacestate.css";

/**
 * SectionState is what a surface actually knows, and the four base cases are
 * deliberately not collapsed:
 *
 *   ready       — the section came back with rows.
 *   empty       — the section came back, and there are none. A FACT.
 *   withheld    — the caller's role cannot read it; the payload says so.
 *   unavailable — the section is missing and nobody said why: the read
 *                 failed, or the server sent a payload this client does not
 *                 fully understand.
 *
 * empty is the only one that may say "there is none", because it is the only
 * one that knows. Rendering the other three as empty states a fact the page
 * does not have — the reader sees "no open deals" and stops looking.
 *
 * The §7 matrix adds three more, each of which would otherwise be drawn as one
 * of the above and lose what makes it different:
 *
 *   failed      — the read failed and can be retried. `onRetry` is what makes
 *                 it a different state from unavailable rather than a
 *                 differently-worded one.
 *   stale       — the last known value, with when it was last true. It is
 *                 shown rather than withheld, because a figure from this
 *                 morning beats a blank, but never without its `as of`.
 *   partial     — some of the rows, with the count that is missing and a way
 *                 to the full list. Never a silent truncation.
 */
export type SectionState =
  | "ready"
  | "empty"
  | "withheld"
  | "unavailable"
  | "loading"
  | "failed"
  | "stale"
  | "partial";

/**
 * What each state SAYS, in the five-state colour vocabulary — one list, read by
 * the component and by the sheet's class names.
 *
 * Most of the nine report on the SURFACE rather than on the record, and those
 * keep the italic voice and no colour: `empty` is a fact about the account,
 * `withheld` is a permission boundary a reader must not mistake for a fault,
 * and `ready` is content. The four that are a verdict take one:
 *
 *   loading  — work still in flight, which is what `info` is for.
 *   failed   — the read did not land, and there is a retry beside it.
 *   stale    — a figure that was true earlier: a caveat before the fact.
 *   partial  — some of the rows, with the remainder named. A report, not a
 *              fault; the surface answered, it just did not answer in full.
 *
 * `unavailable` is deliberately NOT danger. It is the section that is missing
 * with nobody saying why, and a reader cannot act on it — colouring it as a
 * failure would put a red line on every page a version skew touches.
 */
export const SECTION_STATE_TONES: Readonly<
  Record<SectionState, "info" | "warning" | "danger" | null>
> = {
  ready: null,
  empty: null,
  withheld: null,
  unavailable: null,
  loading: "info",
  failed: "danger",
  stale: "warning",
  partial: "info",
};

/**
 * Withholding is the shape of a payload that names the sections its reader may
 * not have: a composite read answers with the sections it could serve plus the
 * list of the ones a grant refused.
 *
 * It is generic in the section name rather than typed as `string[]`, so a
 * caller passing a record whose omissions are a closed union keeps the
 * compile-time check that the section it asks about is one of them. A typo'd
 * section name silently reads as "not withheld", which is the worst possible
 * failure for this function: it answers "you may see it" about something the
 * server never mentioned.
 */
export type Withholding<Section extends string = string> = Readonly<{
  sections_omitted?: readonly Section[];
}>;

/**
 * omitted reports whether the caller's role withheld one section.
 *
 * A payload with no list at all names nothing, so nothing reads as
 * withheld — the section then falls through to its empty state, which is
 * the safe display: "there is none" understates rather than inventing
 * content the caller cannot see.
 */
export function omitted<Section extends string>(
  view: Withholding<Section>,
  section: Section,
): boolean {
  return (view.sections_omitted ?? []).includes(section);
}

/**
 * sectionState classifies one section of a composite read. `present` is
 * whether the payload carried it at all, which is a different question from
 * whether it had rows.
 *
 * No payload at all is two different facts, not one, and `loading` is what
 * tells them apart: the composite read still in flight and the composite
 * read that failed both hand every card an undefined `view`, and without
 * `loading` this function could not see the difference — every section on
 * every record page reads UNAVAILABLE, "some of this page could not be
 * loaded", for as long as the read is still running. On a slow connection
 * that is not a flash, it is the page calling itself broken while its own
 * data is on the way. The cards take an optional view for exactly this
 * reason: a fabricated empty payload would have to claim an as_of it does
 * not have, and would be indistinguishable from a real answer one refactor
 * later.
 */
/**
 * What sectionState can actually answer.
 *
 * `failed`, `stale` and `partial` are not derivable from a withholding view
 * and a row count — each needs something only the caller knows: a retry, an
 * as-of, a remainder. So each is the caller's to pass, and this function never
 * returns one.
 *
 * Stated in the signature rather than left to `SectionState`, because a return
 * type wider than the behaviour pushes callers into handling states that cannot
 * arrive, or — as it did here — into passing an over-wide value to a component
 * that only supports part of it.
 */
export type DerivedSectionState = Extract<
  SectionState,
  "ready" | "empty" | "withheld" | "unavailable" | "loading"
>;

export function sectionState<Section extends string>(
  view: Withholding<Section> | undefined,
  section: Section,
  present: boolean,
  count: number,
  // Whether the read that would carry `view` is still running. Defaults to
  // false rather than being required so a caller wired to a query that has
  // no pending state of its own (both only ever call this once their OWN
  // guard has already proven `view` defined) is not forced to invent one; a
  // caller reading straight off a composite `view` MUST pass its query's own
  // `isPending`.
  loading = false,
): DerivedSectionState {
  if (!view) {
    return loading ? "loading" : "unavailable";
  }
  if (omitted(view, section)) {
    return "withheld";
  }
  if (!present) {
    return "unavailable";
  }
  return count === 0 ? "empty" : "ready";
}

// Empty only when the server matched none: a capped answer with no rows in
// hand still matched some.
export function rowsState(
  shown: number,
  total: number | null | undefined,
): Readonly<{
  state: Extract<SectionState, "ready" | "empty" | "partial">;
  remaining: number;
}> {
  const remaining = Math.max(0, (total ?? shown) - shown);
  if (remaining > 0) return { state: "partial", remaining };
  return { state: shown === 0 ? "empty" : "ready", remaining };
}

/**
 * SectionDetail is what the four §7 states need in order to say something a
 * reader can act on rather than a differently-worded "not here".
 */
export type SectionDetail = {
  // `failed` without a retry is `unavailable` with extra words.
  onRetry?: () => void;
  // Already formatted by the caller: this tier holds no locale or zone.
  staleAsOf?: string;
  // How many rows the caller is NOT seeing. A truncation nobody states reads
  // as the whole list.
  remaining?: number;
  // WHY this section was withheld and what it costs the reader, in the
  // caller's words. The generic "you cannot see this" is true of every
  // withheld section and tells a reader nothing about what is missing from
  // the one in front of them; a payload that names the source spends it here.
  withheldReason?: string;
  // The sources that did not answer, already named in the reader's words. A
  // stale or partial section then says which part is missing and not only that
  // something is, so the reader can tell a mailbox from a calendar.
  sources?: string;
};

// The withheld sentence: the payload's own where it has one, the generic where
// it does not. Its own component because a `??` inside the state switch reads
// as one more branch of that switch, and the branch count there is what says
// how many states a reader of this file has to hold at once.
function Withheld({ reason }: Readonly<{ reason?: string }>) {
  const t = useT();
  return (
    <p className="surfacestate-withheld">{reason ?? t("state.withheld")}</p>
  );
}

/**
 * SurfaceState renders ONE surface's body in whichever of the nine states it
 * is in. A card with two independently-governed sections renders two of
 * these, so neither half's state can speak for the other.
 *
 * `label` names the part, and a card with more than one part MUST pass it:
 * "hidden from you" under a heading covering two sections says which of the
 * two it is only if the part is named. A single-section card leaves it out —
 * the card's own title is already the name.
 *
 * The one string this holds is the state vocabulary itself, keyed `state.*`.
 * A primitive carries no copy about any particular surface, which is why
 * `emptyLabel` is a required prop rather than a ninth key: only the caller
 * knows what there is none OF.
 */
// The empty arm: what there is none of, and what would put one there. Its own
// component because the second line is optional, and the state switch below
// reads as a list of states rather than as a list of states with one of them
// carrying a branch of its own.
function Nothing({
  label,
  detail,
}: Readonly<{ label: string; detail?: string }>) {
  const line = <p className="surfacestate-empty">{label}</p>;
  if (!detail) return line;
  // One box for the pair, so a stack it lands in spaces it as one row.
  return (
    <div className="surfacestate-nothing">
      {line}
      <p className="surfacestate-empty-detail">{detail}</p>
    </div>
  );
}

// The caveat over a stale section: the source and the last good check where
// the caller knows them, the general sentence where it does not.
function staleSentence(
  t: ReturnType<typeof useT>,
  detail: SectionDetail | undefined,
): string {
  if (detail?.sources) {
    return detail.staleAsOf
      ? t("state.staleFrom", {
          sources: detail.sources,
          when: detail.staleAsOf,
        })
      : t("state.staleFromUnknown", { sources: detail.sources });
  }
  return detail?.staleAsOf
    ? t("state.staleAsOf", { when: detail.staleAsOf })
    : t("state.stale");
}

export function SurfaceState({
  label,
  labelLevel = "h3",
  state,
  emptyLabel,
  emptyDetail,
  loadingLabel,
  loadingLines,
  detail,
  children,
}: Readonly<{
  label?: string;
  // What heading level the label is. h3 by default, which is what a section
  // of a card is; a card that is itself a section of another passes h4, so
  // the outline nests rather than flattening into a row of equal siblings.
  labelLevel?: Extract<EyebrowElement, "h3" | "h4">;
  state: SectionState;
  emptyLabel: string;
  // What WOULD be here, and how it gets here. The label says there is none of
  // something; this says what puts one there — which is the difference between
  // a reader who thinks the section is broken and one who knows it is waiting
  // on them. Optional: a section whose emptiness needs no explaining (a
  // filtered list) says one line and stops.
  emptyDetail?: string;
  // What this section is waiting for, and how tall it will be when it arrives.
  // `loadingLabel` is the caller's because only the caller knows: the loading
  // arm used to be a mute bar, and three screens had bolted their own spoken
  // line beside it rather than being able to hand it one.
  loadingLabel: string;
  loadingLines?: number;
  // What the four §7 states need in order to be honest. Each is read by
  // exactly one state and ignored by the rest; a state whose detail is absent
  // still renders, one sentence shorter.
  detail?: SectionDetail;
  children: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const body = (
    <>
      {state === "ready" && children}
      {state === "empty" && <Nothing label={emptyLabel} detail={emptyDetail} />}
      {state === "withheld" && <Withheld reason={detail?.withheldReason} />}
      {state === "unavailable" && (
        <p className="surfacestate-withheld">{t("state.unavailable")}</p>
      )}
      {state === "loading" && (
        <PendingBody
          label={loadingLabel ?? t("state.loading")}
          lines={loadingLines}
        />
      )}
      {state === "failed" && (
        <div className="surfacestate-failed">
          <p className="surfacestate-withheld surfacestate-danger">
            {t("state.failed")}
          </p>
          {detail?.onRetry && (
            <Button onClick={detail.onRetry}>{t("state.retry")}</Button>
          )}
        </div>
      )}
      {/* The caveat above the value, in one box: below it, the caveat arrives
          late; apart from it, a host stack's gap falls between the two. */}
      {state === "stale" && (
        <div className="surfacestate-stale-frame">
          <p className="surfacestate-stale">{staleSentence(t, detail)}</p>
          {children}
        </div>
      )}
      {state === "partial" && (
        <>
          {children}
          <div className="surfacestate-partial-foot">
            <p className="surfacestate-empty surfacestate-info">
              {detail?.sources
                ? t("state.partialFrom", { sources: detail.sources })
                : detail?.remaining
                  ? t("state.partialCount", {
                      count: formatNumber(detail.remaining, locale),
                    })
                  : t("state.partial")}
            </p>
          </div>
        </>
      )}
    </>
  );
  if (!label) {
    return body;
  }
  return (
    <section className="surfacestate-part" aria-label={label}>
      <Eyebrow as={labelLevel}>{label}</Eyebrow>
      {body}
    </section>
  );
}

/** What the reader's row scope withheld from a list, as the server states it. */
export type HiddenRecords = Readonly<{
  count: number;
  holders: readonly Readonly<{ user_id: string; display_name: string }>[];
}>;

/**
 * HiddenRecordsFoot says under a list how many entries the reader may not see,
 * and whom to ask. Then a short list does not read as the whole one. It draws
 * nothing when nothing was withheld. Holders who left are not named, so a
 * count can stand without anyone to ask.
 */
export function HiddenRecordsFoot({
  hidden,
}: Readonly<{ hidden: HiddenRecords | undefined }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (!hidden || hidden.count === 0) {
    return null;
  }
  const count = formatNumber(hidden.count, locale);
  const names = listFormat(locale, { type: "disjunction" }).format(
    hidden.holders.map((holder) => holder.display_name),
  );
  return (
    <div className="surfacestate-partial-foot">
      <p className="surfacestate-empty surfacestate-info">
        {hidden.holders.length > 0
          ? plural("state.hiddenAsk", hidden.count, { count, names })
          : plural("state.hidden", hidden.count, { count })}
      </p>
    </div>
  );
}
