// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useMemo, useState } from "react";
import { stepTitleKey } from "../../components/setup-steps";
import { AppLink } from "../../design-system/applink";
import {
  SheetColumns,
  type SheetPiece,
} from "../../design-system/sheetcolumns";
import { SheetSection } from "../../design-system/sheetsection";
import { SheetStory } from "../../design-system/sheetstory";
import { SurfaceState } from "../../design-system/surfacestate";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import type { HomeMark } from "../../lib/homedealrow";
import type { HomeDeals } from "../../lib/homedeals";
import {
  nextSetupStep,
  nextStepHref,
  useSetupReminder,
} from "../../lib/setup-next";
import { useViewerZone } from "../../lib/viewerzone";
import { openQueue } from "./brief.queue";
import { useSectionView } from "./home.currency";
import { HomeColophon } from "./home.dailycolophon";
import { QueueStory } from "./home.dailystory";
import { DealsSection, dealsForSheet } from "./home.deals";
import { useEditionWhen } from "./home.edition";
import { useLinkedDeal } from "./home.focuslink";
import { dealQueueKey } from "./home.glance";
import { LeadsSection, leadsAside, leadsForSheet } from "./home.leads";
import { currencyOf, everySourceAnswered } from "./home.model";
import { commitmentWords } from "./home.nothingdue";
import { rowKey, useWhen } from "./home.otherdue";
import { OtherWorkSection, tasksForSheet } from "./home.otherwork";
import {
  buildQueue,
  type Commitment,
  isNotice,
  nextCommitment,
  type QueueEntry,
} from "./home.queue";
import {
  useNoticesSection,
  useOvernightSection,
  usePaymentsSection,
  useTeamSection,
} from "./home.rightsections";
import { leadMark } from "./homeleadrow";

/** The lead and the three stories under it: the head of the Worklist's queue. */
const STORIES = 4;

/** The states that may lead the paper: work that needs the reader now. */
const LEADING: ReadonlySet<HomeMark> = new Set([
  "act_now",
  "review",
  "suggested",
]);

/** Work, not a notice: notices are printed in their own column, grouped. */
const isWork = (entry: QueueEntry): boolean =>
  entry.kind !== "other" || !isNotice(entry.item);

function leadsThePaper(entry: QueueEntry): boolean {
  if (entry.kind === "deal") return LEADING.has(entry.deal.state);
  if (entry.kind === "lead") return LEADING.has(leadMark(entry.lead));
  return entry.item.source === "approval" || entry.item.overdue === true;
}

const actNow = (entry: QueueEntry): boolean =>
  (entry.kind === "deal" && entry.deal.state === "act_now") ||
  (entry.kind === "lead" && leadMark(entry.lead) === "act_now");

/**
 * The page ranks the queue. Act now comes first, then the rest that needs the
 * reader now, then work only due today, such as a lead's attempt. Each keeps the
 * queue's order. The first is the lead and the next three stand under it.
 */
function storiesOf(queue: readonly QueueEntry[]): QueueEntry[] {
  const work = queue.filter(isWork);
  const now = work.filter(leadsThePaper);
  const ranked = [
    ...now.filter(actNow),
    ...now.filter((entry) => !actNow(entry)),
    ...work.filter((entry) => !leadsThePaper(entry)),
  ];
  return ranked.slice(0, STORIES);
}

/** Where each block stands in the one column of a phone. */
const PHONE = {
  stories: 1,
  tasks: 2,
  deals: 3,
  leads: 4,
  team: 5,
  payments: 6,
  overnight: 7,
  notices: 8,
} as const;

type SectionRead = Readonly<{
  pending: boolean;
  refreshFailed: boolean;
  answeredAt?: number;
  onRetry: () => void;
}>;

type Shown = Readonly<{
  entry: QueueEntry;
  size: "lead" | "secondary";
  finished: boolean;
}>;

const keysOf = (shown: readonly Shown[]) =>
  shown.map((story) => story.entry.key).join("\n");

/**
 * The stories as the page prints them. One that leaves the queue stays in its
 * place, finished, so it folds away and the stories under it move up.
 */
function useFinishing(top: readonly QueueEntry[]): Shown[] {
  const current: Shown[] = top.map((entry, at) => ({
    entry,
    size: at === 0 ? "lead" : "secondary",
    finished: false,
  }));
  const [last, setLast] = useState<
    Readonly<{ current: Shown[]; leaving: (Shown & { at: number })[] }>
  >({ current, leaving: [] });
  let { leaving } = last;
  if (keysOf(last.current) !== keysOf(current)) {
    const here = new Set(top.map((entry) => entry.key));
    leaving = last.current.flatMap((story, at) =>
      here.has(story.entry.key) ? [] : [{ ...story, finished: true, at }],
    );
    setLast({ current, leaving });
  }
  const shown = [...current];
  for (const story of leaving) shown.splice(story.at, 0, story);
  return shown;
}

/** What a section shows when no row is left for it: a read that failed or came back in part. */
function speaks(
  section: HomeDeals["sections"]["deals"],
  rows: number,
  read: SectionRead,
): boolean {
  const currency = currencyOf(section, rows, read);
  return (
    currency === "failed" ||
    currency === "partial" ||
    currency === "last_checked"
  );
}

/** The drawer entry a commitment opens on, when it has one. */
function commitmentKey(next: Commitment): string | undefined {
  if (next.deal) return dealQueueKey(next.deal);
  if (next.lead) return `lead:${next.lead.id}`;
  return next.item ? rowKey(next.item) : undefined;
}

/**
 * The lead of a day with nothing in the queue. It is the next setup step of a
 * new workspace, else the next thing planned, else that nothing is.
 */
function QuietLead({
  data,
  empty,
}: Readonly<{ data: HomeDeals; empty: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  const setup = useSetupReminder(empty);
  const step = setup ? nextSetupStep(setup) : undefined;
  if (setup && step) {
    return (
      <SheetStory
        size="lead"
        kicker={t("setup.reminder.trigger")}
        headline={
          <AppLink href={nextStepHref(setup)}>{t(stepTitleKey(step))}</AppLink>
        }
        deck={t("home.daily.setupDeck")}
        dateline={t("home.day.empty")}
      />
    );
  }
  const next = nextCommitment(data, [], now);
  const unread = everySourceAnswered(data.sections)
    ? undefined
    : t("home.sentence.unread");
  if (!next) {
    return (
      <SheetStory
        size="lead"
        headline={t("home.daily.nothingPlanned")}
        deck={unread}
      />
    );
  }
  const words = commitmentWords(next, { t, locale, zone, now }, whenOther);
  const key = commitmentKey(next);
  return (
    <SheetStory
      size="lead"
      kicker={t("home.daily.next")}
      headline={
        key ? (
          <button type="button" onClick={() => openQueue(key)}>
            {words.title}
          </button>
        ) : (
          words.title
        )
      }
      deck={words.when || undefined}
      dateline={unread}
    />
  );
}

/** The lead slot when Home's own read failed: when, and the verb that reads again. */
function FailedLead({ onRetry }: Readonly<{ onRetry: () => void }>) {
  const t = useT();
  const when = useEditionWhen();
  const now = useNow(60_000);
  return (
    <SheetStory
      size="lead"
      headline={t("home.daily.failed", { when: when(now) })}
      deck={t("home.daily.failedDeck")}
      action={
        <button type="button" className="quiet-link" onClick={onRetry}>
          {`${t("home.daily.retry")} ▸`}
        </button>
      }
    />
  );
}

/** Nothing at all for the reader: a workspace that has only just begun. */
function nothingAtAll(data: HomeDeals): boolean {
  return (
    everySourceAnswered(data.sections) &&
    data.deals.length === 0 &&
    data.leads.rows.length === 0 &&
    !data.leads.folded &&
    !data.leads.waiting?.length &&
    data.other_work.length === 0 &&
    data.meetings.length === 0 &&
    data.counts.system_issues === 0
  );
}

/**
 * The columns of The Margince Daily. The centre prints the head of the
 * Worklist's queue as stories, the lead with its record's readings. The sides
 * brief what is left, and a section with nothing to say is left off the page.
 */
export function HomeDaily({
  data,
  read,
  idle,
  onOpenActivity,
}: Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
  /** The browser has had a quiet moment after the first paint. */
  idle: boolean;
  onOpenActivity: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const queue = useMemo(
    () => buildQueue(data, now, locale, zone),
    [data, now, locale, zone],
  );
  const top = storiesOf(queue);
  const shown = useFinishing(top);
  const stories = new Set(top.map((entry) => entry.key));
  const payments = usePaymentsSection(idle);
  const overnight = useOvernightSection();
  const notices = useNoticesSection(data);
  const readsDeals = useCan("deal", "read");
  const unread = useSectionView(undefined, 0, read);
  const linked = useLinkedDeal();
  useEffect(() => {
    if (linked && data) {
      document
        .querySelector('.sheet-story-headline [aria-current="true"]')
        ?.scrollIntoView?.({ block: "center" });
    }
  }, [linked, data]);
  const team = useTeamSection();
  const sides = [
    { key: "team", phoneOrder: PHONE.team, node: team },
    { key: "payments", phoneOrder: PHONE.payments, node: payments },
    {
      key: "overnight",
      phoneOrder: PHONE.overnight,
      node: readsDeals ? overnight : null,
    },
    { key: "notices", phoneOrder: PHONE.notices, node: notices },
  ].filter((piece) => piece.node !== null && piece.node !== undefined);
  if (!data && read.pending) {
    return (
      <SurfaceState
        state={unread.state}
        emptyLabel={unread.emptyLabel}
        loadingLabel={t("home.daily.name")}
        detail={unread.detail}
      >
        {null}
      </SurfaceState>
    );
  }
  if (!data) {
    // The sections Home reads apart still print when its own read failed.
    const failed: SheetPiece = {
      key: "stories",
      phoneOrder: PHONE.stories,
      node: (
        <div className="home-daily-stories">
          <SheetSection title={t("home.daily.frontPage")}>
            <FailedLead onRetry={read.onRetry} />
          </SheetSection>
        </div>
      ),
    };
    return <SheetColumns left={[]} centre={[failed]} right={sides} />;
  }
  const deals = dealsForSheet(data, stories, now, locale, zone);
  const leads = leadsForSheet(data, stories);
  const tasks = tasksForSheet(data, stories);
  const centre: SheetPiece[] = [
    {
      key: "stories",
      phoneOrder: PHONE.stories,
      node: (
        <div className="home-daily-stories">
          <SheetSection title={t("home.daily.frontPage")}>
            {shown.length > 0 ? (
              shown.map((story) => (
                <QueueStory
                  key={story.entry.key}
                  entry={story.entry}
                  size={story.size}
                  finished={story.finished}
                  selected={
                    story.entry.kind === "deal" &&
                    story.entry.deal.id === linked
                  }
                  onOpenActivity={onOpenActivity}
                />
              ))
            ) : (
              <QuietLead data={data} empty={nothingAtAll(data)} />
            )}
          </SheetSection>
        </div>
      ),
    },
  ];
  const left: SheetPiece[] = [];
  const right: SheetPiece[] = [];
  if (
    deals.needYou.length > 0 ||
    deals.quiet.length > 0 ||
    (!deals.any && !!data.work_next?.length) ||
    speaks(data.sections.deals, deals.needYou.length, read)
  ) {
    left.push({
      key: "deals",
      phoneOrder: PHONE.deals,
      node: (
        <DealsSection
          data={data}
          {...deals}
          read={read}
          onOpenActivity={onOpenActivity}
        />
      ),
    });
  }
  if (
    leads.length > 0 ||
    leadsAside(data) ||
    speaks(data.sections.leads, leads.length, read)
  ) {
    left.push({
      key: "leads",
      phoneOrder: PHONE.leads,
      node: <LeadsSection data={data} rows={leads} read={read} />,
    });
  }
  if (
    tasks.today.length > 0 ||
    tasks.later.length > 0 ||
    speaks(data.sections.other_work, tasks.today.length, read)
  ) {
    right.push({
      key: "tasks",
      phoneOrder: PHONE.tasks,
      node: (
        <OtherWorkSection
          {...tasks}
          section={data.sections.other_work}
          read={read}
        />
      ),
    });
  }
  right.push(...sides);
  return (
    <SheetColumns
      left={left}
      centre={centre}
      right={right}
      foot={<HomeColophon data={data} read={read} />}
    />
  );
}
