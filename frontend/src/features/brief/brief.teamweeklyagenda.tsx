// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { useClipboardCopy } from "../../design-system/clipboardcopy";
import { SheetStory } from "../../design-system/sheetstory";
import { formatNumber, formatPercent } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeMark } from "../../lib/homedealrow";
import { labelFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { ReportCard } from "./brief.reportcard";
import type {
  TeamWeeklyFocusKind,
  TeamWeeklyRep,
  TeamWeeklyReview,
} from "./teamweekly.queries";

// The Monday agenda: one item per member, in the order the review ranks them.
// No minute budgets: the product knows neither the team's meeting length nor
// what a fair share of it would be.

/** The focus rules that name something to copy rather than to coach. */
const CELEBRATED: ReadonlySet<TeamWeeklyFocusKind> = new Set([
  "strong_week",
  "quiet_week",
]);

const FOCUS_LABEL: Readonly<Record<TeamWeeklyFocusKind, MessageKey>> = {
  help_requested: "teamweekly.focus.help_requested",
  deals_at_risk: "teamweekly.focus.deals_at_risk",
  forecast_downgrades: "teamweekly.focus.forecast_downgrades",
  stage_regressions: "teamweekly.focus.stage_regressions",
  close_dates_provisional: "teamweekly.focus.close_dates_provisional",
  no_next_step_coverage: "teamweekly.focus.no_next_step_coverage",
  leads_breached: "teamweekly.focus.leads_breached",
  commitments_missed: "teamweekly.focus.commitments_missed",
  meetings_without_next_step: "teamweekly.focus.meetings_without_next_step",
  strong_week: "teamweekly.focus.strong_week",
  quiet_week: "teamweekly.focus.quiet_week",
};

/**
 * The agenda as rows. `agenda` is the server's order over the reps already on
 * the snapshot, so the ranking rule lives in Go alone. An id the reps do not
 * carry is dropped rather than drawn as a nameless item.
 */
export function agendaRows(review: TeamWeeklyReview): readonly TeamWeeklyRep[] {
  const byId = new Map(review.reps.map((rep) => [rep.user_id, rep]));
  return review.agenda
    .map((id) => byId.get(id))
    .filter((rep): rep is TeamWeeklyRep => rep !== undefined);
}

/** The agenda as the text Copy puts on the clipboard, built from the rows shown. */
export function agendaText(
  rows: readonly TeamWeeklyRep[],
  heading: string,
): string {
  const items = rows.map((rep, index) =>
    [
      `${index + 1}. ${rep.display_name} — ${rep.focus_label}`,
      ...(rep.patterns ?? []).slice(1).map((pattern) => pattern.label),
    ].join("; "),
  );
  return [heading, ...items].join("\n");
}

/** How long the meeting is and who opens it, from the same rows as the list. */
export function AgendaSummary({
  review,
}: Readonly<{ review: TeamWeeklyReview }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const rows = agendaRows(review);
  const [first] = rows;
  if (first === undefined) return null;
  return (
    <p
      className="teamweekly-agenda-summary"
      data-testid="teamweekly-agenda-summary"
    >
      {plural("teamweekly.agenda.summary", rows.length, {
        count: formatNumber(rows.length, locale),
        first: first.display_name,
      })}
    </p>
  );
}

function CopyAgenda({ rows }: Readonly<{ rows: readonly TeamWeeklyRep[] }>) {
  const t = useT();
  const copy = useClipboardCopy(
    agendaText(rows, t("teamweekly.agenda.title")),
    {
      copy: t("teamweekly.agenda.copy"),
      copied: t("teamweekly.agenda.copied"),
      remedy: t("teamweekly.agenda.copyFailed"),
    },
  );
  return (
    <>
      <button type="button" className="quiet-link" onClick={copy.copy}>
        {copy.label}
      </button>
      {copy.notice}
    </>
  );
}

/**
 * Every member gets an item, the one whose week went well too. An agenda that
 * names only the troubled members reads as a team of only them. `intro` is
 * what the snapshot says of the week, under the agenda's head.
 */
export function TeamAgenda({
  review,
  intro,
}: Readonly<{ review: TeamWeeklyReview; intro?: ReactNode }>) {
  const t = useT();
  const rows = agendaRows(review).map((rep) =>
    rep.focus_kind === "quiet_week"
      ? { ...rep, focus_label: t("teamweekly.noPriority") }
      : rep,
  );
  return (
    <ReportCard
      title={t("teamweekly.agenda.title")}
      aside={rows.length > 0 ? <CopyAgenda rows={rows} /> : undefined}
    >
      {intro}
      {rows.length === 0 && <p>{t("teamweekly.agenda.empty")}</p>}
      {rows.length > 0 && (
        <div className="teamweekly-agenda">
          {rows.map((rep, index) => (
            <AgendaStory
              key={rep.user_id}
              rep={rep}
              size={index < LEAD_ITEMS ? "secondary" : "brief"}
            />
          ))}
        </div>
      )}
    </ReportCard>
  );
}

// How many members open the meeting as stories; the rest are briefs.
const LEAD_ITEMS = 3;

/** A focus worth copying reads in the accent, one to coach in the amber. */
function markOf(kind: TeamWeeklyFocusKind): HomeMark | undefined {
  if (kind === "quiet_week") return undefined;
  return CELEBRATED.has(kind) ? "review" : "act_now";
}

/** One member: their focus as the kicker, their name, and the server's line,
 *  composed from the stored figures and never by a model. */
function AgendaStory({
  rep,
  size,
}: Readonly<{ rep: TeamWeeklyRep; size: "secondary" | "brief" }>) {
  const t = useT();
  const patterns = (rep.patterns ?? [])
    .slice(1)
    .map((pattern) => t(labelFor(FOCUS_LABEL, pattern.kind)));
  const funnel = useFunnelLines(rep);
  return (
    <SheetStory
      size={size}
      mark={markOf(rep.focus_kind)}
      kicker={t(labelFor(FOCUS_LABEL, rep.focus_kind))}
      headline={
        <a href={routeHash({ screen: "worklist", id: rep.user_id })}>
          {rep.display_name}
        </a>
      }
      deck={rep.focus_label}
      byline={patterns.length > 0 ? patterns.join(" · ") : undefined}
      dateline={funnel.length > 0 ? funnel.join(" · ") : undefined}
    />
  );
}

/** Where this member's stages convert differently from the team's. */
function useFunnelLines(rep: TeamWeeklyRep): readonly string[] {
  const t = useT();
  const { locale } = useLocale();
  const rate = (part: number, whole: number) =>
    formatPercent(whole === 0 ? 0 : part / whole, locale);
  return (rep.funnel ?? []).map((row) => {
    const values = {
      stage: row.stage_name,
      next: row.next_stage_name ?? "",
      rep: rate(row.rep_converted, row.rep_entered),
      team: rate(row.team_converted, row.team_entered),
    };
    return row.next_stage_name
      ? t("teamweekly.funnel.line", values)
      : t("teamweekly.funnel.lineLast", values);
  });
}
