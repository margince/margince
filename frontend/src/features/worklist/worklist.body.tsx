import { Suspense } from "react";
import { rosterOwnerNaming } from "../../components/entityref";
import { AiTag } from "../../design-system/aitag";
import { Button } from "../../design-system/atoms";
import { ScrollSentinel } from "../../design-system/scrollsentinel";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useMemberNames } from "../../lib/membernames";
import type { WorklistView } from "../../lib/worklistviews";
import { TeamBoard } from "./worklist.board";
import {
  useWorklistPicks,
  WorklistBulkBar,
  WorklistSelect,
} from "./worklist.bulkdone";
import { clearSentence, offersDecisions } from "./worklist.clear";
import { CoachControl, coachableDeals } from "./worklist.coach";
import { DomainReviewLauncher } from "./worklist.domainreview";
import { HandledForYouPanel } from "./worklist.handled";
import { WorklistHeader } from "./worklist.header";
import { LinkSuggestionsPanel } from "./worklist.linksuggestions";
import type {
  Worklist,
  WorklistFilter,
  WorklistItem,
  WorklistScope,
  WorklistWalk,
} from "./worklist.queries";
import { type RowContext, TodayRows, WorklistRows } from "./worklist.queue";
import { WorklistReadings } from "./worklist.readings";
import { OptionalRelationships } from "./worklist.relationships";
import { TeamMarginceChangesPanel } from "./worklist.teamchanges";
import { DayUnread, dayPartlyRead } from "./worklist.unread";
import { UpcomingSection } from "./worklist.upcoming";
import { decisionsWaiting } from "./worklist.views";
import { WalkNotice } from "./worklist.walknotice";

// A lead's guardrail below the day, loaded only for a reader who opens "all",
// so Home's first load does not carry it.
const HiddenBacklogPanel = lazy(async () => ({
  default: (await import("./worklist.hidden")).HiddenBacklogPanel,
}));

// Only a lead sees the team oversight, below the day, so Home's first paint
// does not carry it.
const TeamOversight = lazy(async () => ({
  default: (await import("./worklist.gap")).TeamOversight,
}));

export function WorklistBody({
  embedded = false,
  day,
  walk,
  onRefresh,
  queue,
  scope,
  view,
  filter,
  owner,
  onScope,
  onView,
  onFilter,
  onOwner,
  onOpenEmail,
  cursor,
  complete,
  loadingMore,
  moreFailed,
  onMore,
}: Readonly<{
  embedded?: boolean;
  day: Worklist;
  queue: readonly WorklistItem[];
  scope: WorklistScope;
  view: WorklistView;
  onView: (next: WorklistView) => void;
  filter: WorklistFilter;
  owner: string;
  onScope: (next: WorklistScope) => void;
  onFilter: (next: WorklistFilter) => void;
  onOwner: (next: string) => void;
  // Opens a waiting email into the page's one drawer.
  onOpenEmail: (activityId: string) => void;
  // What has moved since this walk started, from the latest page. The two
  // figures cover the whole walk and are recomputed on every page, so page
  // one's copy goes stale once a reader pages.
  walk: WorklistWalk | undefined;
  onRefresh: () => void;
  // Where the next batch starts; absent once nothing more can be paged.
  cursor: string | undefined;
  // The last page says the list is whole, so its end may say "all loaded".
  complete: boolean;
  loadingMore: boolean;
  moreFailed: boolean;
  onMore: () => void;
}>) {
  const t = useT();
  // Whose day this is, named by id, asking nothing on the reader's own day
  // (`owner` is then ""). `rosterOwnerNaming` answers null for nobody and for
  // an unnamed id alike, which is the one wording this sentence needs.
  const colleague = rosterOwnerNaming(useMemberNames(owner ? [owner] : []))(
    owner,
  );
  const hasMore = cursor !== undefined;
  const selection = useWorklistPicks(
    queue,
    `${scope}/${view}/${filter}/${owner}`,
  );
  const openOwnerDay = (next: string) => {
    onFilter("all");
    onOwner(next);
  };

  const rowProps: RowContext = {
    owner,
    onOpenEmail,
    onView,
    picks: selection.picks,
  };
  return (
    <>
      {/* Two columns where the page has the width. The lanes (the day's
          figures, whose day it is, and the cuts through it) stand beside the
          day and stay put while it scrolls. A reader ten rows down changes the
          cut without going back to the top. The columns wrapper is what the
          page's own width is measured against (a box cannot answer a query
          about itself). Under the fold all three wrappers dissolve (worklist.css,
          `display: contents`), and the blocks take the one column in the order
          the phone rules give them. */}
      <div className="worklist-columns">
        <div className="worklist-lanes">
          <WorklistHeader
            embedded={embedded}
            day={day}
            loaded={queue}
            scope={scope}
            view={view}
            filter={filter}
            owner={owner}
            tools={<ListTools day={day} view={view} selection={selection} />}
            onScope={onScope}
            onView={onView}
            onFilter={onFilter}
            onOwner={onOwner}
          />
        </div>
        <div className="worklist-day">
          {/* What the day is WORTH. A SIBLING of the queue rather than part of the
          header, which is what lets the phone put the work first.

          On a wide screen it reads above the queue, where a figure describing
          the whole day belongs. On a phone the four cards stack into a 338px
          block, and with the title and controls above them the first row's
          verb landed 972px down an 844px screen — a rep opened their morning
          and had to scroll before they could do anything. The stylesheet moves
          this below the queue under 720px, in PAINT only — worklist.layout.ts
          holds why the document order does not follow it.

          NOT IN THE DRAWER. The drawer is opened from a page that already
          carries these five readings under its own work, so a second set of
          them is the same figures said twice on one screen — and folded away
          behind a disclosure they were a rule and a word of chrome standing
          between the head and the queue the drawer exists to show. */}
          {!embedded && <WorklistReadings day={day} onLane={onFilter} />}
          {/* A lead's note heads a named queue, so opening its form does not
          move the panels below it. */}
          {owner !== "" && (
            <CoachControl
              key={owner}
              owner={owner}
              name={colleague}
              deals={coachableDeals(queue)}
            />
          )}
          {/* What has moved since the reader started paging. An offer to refresh
          rather than a fault: the day on screen is correct, it is simply no
          longer complete. */}
          <WalkNotice walk={walk} onRefresh={onRefresh} />
          {/* A day cannot read as clear while something that would have filled it
          was never read. */}
          <DayUnread day={day} />
          <WorklistBulkBar selection={selection} />
          {queue.length === 0 ? (
            // One line, not a panel. No card is drawn to report a zero.
            //
            // One line rather than the four per-band ones below. Those exist
            // because a reader whose Now band is empty cannot otherwise tell it
            // from a page that starts lower. That question needs a page to ask
            // it. A wholly clear day has nothing to tell apart, and four empty
            // headings say less than one sentence that says so once.
            //
            // Under the Tasks pill the sentence names its horizon. This queue is
            // today's: the server takes open tasks due before the installation's
            // midnight, so a task due tomorrow is absent. "Nothing is waiting on
            // you" read as "you have no work" to a rep who could see three tasks
            // on the company beside it. The page offered nothing to reconcile them.
            <EmptyView
              sentence={clearSentence(
                dayPartlyRead(day, queue),
                filter,
                colleague,
                t,
                hasMore,
                view,
                decisionsWaiting(day),
              )}
              onOpenDecisions={decisionsOffer(day, queue, {
                hasMore,
                filter,
                colleague,
                view,
                onView,
              })}
            />
          ) : (
            <ViewRows
              view={view}
              items={queue}
              hasMore={hasMore}
              rows={rowProps}
            />
          )}
          {/* The view loads its next batch as the reader nears its end. */}
          <ScrollSentinel
            list={`${scope}/${view}/${filter}/${owner}`}
            cursor={cursor}
            loading={loadingMore}
            failed={moreFailed}
            onLoadMore={onMore}
            end={endLine(t, view, queue.length > 0 && complete)}
          />
          {view === "today" && filter === "all" && (
            <UpcomingSection
              day={day}
              scope={scope}
              owner={owner}
              rows={rowProps}
            />
          )}
          <ScopePanels
            day={day}
            scope={scope}
            owner={owner}
            onOwnerDay={openOwnerDay}
            onUnassigned={() => {
              onFilter("all");
              onScope("unassigned");
            }}
            onOpenEmail={onOpenEmail}
          />
          {/* Last, and open. A reader opens this page to find what to do next.
          What is already finished answers a different question: worth having,
          and not worth leading with, which is what its position says. It is
          also the only panel here that asks for nothing. The receipt is why the
          acts above it are safe to take, and a receipt folded shut is one
          nobody checks. */}
          <OptionalRelationships day={day} owner={owner} scope={scope} />
          <LinkSuggestionsPanel />
          <HandledForYouPanel />
        </div>
      </div>
    </>
  );
}

// The way from an empty Today to the decisions waiting, or nothing to offer.
function decisionsOffer(
  day: Worklist,
  queue: readonly WorklistItem[],
  at: {
    hasMore: boolean;
    filter: WorklistFilter;
    colleague: string | null;
    view: WorklistView;
    onView: (next: WorklistView) => void;
  },
): (() => void) | undefined {
  return offersDecisions(
    dayPartlyRead(day, queue),
    at.hasMore,
    at.filter,
    at.colleague,
    at.view,
    decisionsWaiting(day),
  )
    ? () => at.onView("decisions")
    : undefined;
}

// What acts on the whole list, on the line of its filter: the domain review on
// Decisions, and Select. The tag says when a model's review took part in the
// order; a server that does not say it gets none.
function ListTools({
  day,
  view,
  selection,
}: Readonly<{
  day: Worklist;
  view: WorklistView;
  selection: ReturnType<typeof useWorklistPicks>;
}>) {
  return (
    <div className="worklist-tools">
      {view === "today" && day.ordered_by_review === true && <AiTag />}
      {view === "decisions" && <DomainReviewLauncher />}
      <WorklistSelect selection={selection} />
    </div>
  );
}

// A view with no rows says so in one line.
function EmptyView({
  sentence,
  onOpenDecisions,
}: Readonly<{
  sentence: string;
  onOpenDecisions?: () => void;
}>) {
  const t = useT();
  return (
    <>
      <p className="t-body worklist-clear">{sentence}</p>
      {onOpenDecisions && (
        <Button onClick={onOpenDecisions}>
          {t("worklist.clearDecisionsOpen")}
        </Button>
      )}
    </>
  );
}

// The panels a wider scope adds below the day. Team oversight shows on a team
// or all scope; the hidden-backlog diagnostic counts all readable history.
function ScopePanels({
  day,
  scope,
  owner,
  onOwnerDay,
  onUnassigned,
  onOpenEmail,
}: Readonly<{
  day: Worklist;
  scope: WorklistScope;
  owner: string;
  onOwnerDay: (next: string) => void;
  onUnassigned: () => void;
  onOpenEmail: (activityId: string) => void;
}>) {
  if (owner !== "") return null;
  const leads = day.scope_options.includes("team");
  const wide = scope !== "mine" && scope !== "unassigned" && leads;
  return (
    <>
      {wide && (
        <Suspense fallback={null}>
          <TeamOversight scope={scope} enabled={leads} onOwner={onOwnerDay} />
        </Suspense>
      )}
      {wide && <TeamMarginceChangesPanel enabled={leads} />}
      {wide && <TeamBoard onOwner={onOwnerDay} onUnassigned={onUnassigned} />}
      {scope === "all" && (
        <Suspense fallback={null}>
          <HiddenBacklogPanel enabled={leads} onOpenEmail={onOpenEmail} />
        </Suspense>
      )}
    </>
  );
}

// Today reads in groups. Decisions and System are one list each, which the tab
// already names.
function ViewRows({
  view,
  items,
  hasMore,
  rows,
}: Readonly<{
  view: WorklistView;
  items: readonly WorklistItem[];
  hasMore: boolean;
  rows: RowContext;
}>) {
  return view === "today" ? (
    <TodayRows items={items} hasMore={hasMore} rows={rows} />
  ) : (
    <WorklistRows items={items} {...rows} />
  );
}

// "All loaded" only over rows the last page says are the whole list.
function endLine(
  t: ReturnType<typeof useT>,
  view: WorklistView,
  wholeList: boolean,
): string | undefined {
  return wholeList ? t(`worklist.end.${view}`) : undefined;
}
