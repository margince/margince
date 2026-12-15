// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { SheetSection } from "../../design-system/sheetsection";
import { SheetStory } from "../../design-system/sheetstory";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { groupIssues, type HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useMe } from "../../lib/session";
import { hashWithParams } from "../../lib/urlstate";
import { useOvernightSection } from "./brief.doneforyou";
import { usePaymentsSection } from "./brief.payments";
import { openQueue } from "./brief.queue";
import { opensTeamWeeks } from "./brief.teamselect";
import { teamWeekSentence } from "./brief.teamweeklysentence";
import { paramsFor } from "./brief.view";
import { rowKey } from "./home.otherdue";
import { isNotice } from "./home.queue";
import { fixVerb, issueSentence } from "./home.system";
import { useSystemFixHref } from "./home.systemfix";
import { useTeams, weekTeamsFor } from "./teams.queries";
import { useTeamWeeklyReview } from "./teamweekly.queries";
import "./brief.css";

export { useOvernightSection, usePaymentsSection };

type WorklistItem = components["schemas"]["WorklistItem"];

type NoticeGroup = Readonly<{
  key: string;
  first: WorklistItem;
  count: number;
}>;

/** Notices of one kind that read alike are one line, with how many there are. */
function groupNotices(items: readonly WorklistItem[]): NoticeGroup[] {
  const groups = new Map<string, NoticeGroup>();
  for (const item of items.filter(isNotice)) {
    const key = [item.source, item.kind ?? "", item.title ?? ""].join("|");
    const seen = groups.get(key);
    groups.set(
      key,
      seen
        ? { ...seen, count: seen.count + 1 }
        : { key, first: item, count: 1 },
    );
  }
  return [...groups.values()];
}

/** The Notices section: one sentence per group of system issues and notices, each with the verb that opens it. Null when there are none. */
export function useNoticesSection(data: HomeDeals | undefined): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const fixHref = useSystemFixHref();
  const groups = groupIssues(data?.system.issues ?? []);
  const notices = groupNotices(data?.other_work ?? []);
  if (groups.length === 0 && notices.length === 0) return null;
  return (
    <SheetSection title={t("home.notices.title")}>
      <ul className="home-notices">
        {notices.map(({ key, first, count }) => {
          const title = first.title ?? t("home.kind.notice");
          const sentence =
            count > 1
              ? plural("home.notices.alike", count, {
                  title,
                  count: formatNumber(count, locale),
                })
              : title;
          const verb = t("home.other.open");
          return (
            <li className="home-notice" key={key}>
              <p className="home-notice-text">{sentence}</p>
              <button
                type="button"
                className="quiet-link home-notice-verb"
                onClick={() => openQueue(rowKey(first))}
                aria-label={t("home.row.verbFor", { verb, title })}
              >
                {`${verb} ▸`}
              </button>
            </li>
          );
        })}
        {groups.map(({ key, issue, occurrences }) => {
          const sentence = issueSentence(issue, occurrences, {
            t,
            plural,
            locale,
          });
          const verb = fixVerb(issue, t);
          return (
            <li className="home-notice" key={key}>
              <p className="home-notice-text">{sentence}</p>
              <AppLink
                className="quiet-link home-notice-verb"
                href={fixHref(issue.fix)}
                aria-label={t("home.row.verbFor", { verb, title: sentence })}
              >
                {`${verb} ▸`}
              </AppLink>
            </li>
          );
        })}
      </ul>
    </SheetSection>
  );
}

/** "Your team" for a seat that may open a team's week; nothing for a rep. */
export function useTeamSection(): ReactNode {
  const reach = useMe().data?.team_week;
  return opensTeamWeeks(reach) ? <TeamBrief /> : null;
}

/**
 * The reader's team's last closed week in one sentence, and the link to its
 * Weekly. Read from the week the Weekly itself reads, so the two agree.
 */
function TeamBrief() {
  const t = useT();
  const { locale } = useLocale();
  const me = useMe().data;
  const teams = weekTeamsFor(useTeams().data ?? [], me);
  const team = teams.find((each) => me?.teams.includes(each.id)) ?? teams[0];
  const answer = useTeamWeeklyReview(team?.id);
  if (!team) return null;
  const review = answer.data?.kind === "review" ? answer.data.review : null;
  const week = review ? teamWeekSentence(review, t, locale) : undefined;
  const href = hashWithParams(
    routeHash({ screen: "home" }),
    paramsFor({ view: "weekly", team: team.id }),
  );
  return (
    <SheetSection title={t("home.team.title")}>
      <SheetStory
        size="brief"
        kicker={t("home.team.kicker")}
        headline={<bdi>{team.name}</bdi>}
        deck={week ?? (answer.isPending ? undefined : t("home.team.noWeek"))}
        action={
          <AppLink className="quiet-link" href={href}>
            {`${t("home.team.open")} ▸`}
          </AppLink>
        }
      />
    </SheetSection>
  );
}
