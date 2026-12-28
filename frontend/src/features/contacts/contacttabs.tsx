import { useQueryClient } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { RecordHistoryTab } from "../../components/history";
import { type JustIn, JustInScope } from "../../components/latestinbound";
import {
  type BriefMeeting,
  factsOfActivity,
} from "../../components/meetingbrief/facts";
import {
  CHRONOLOGY_EMPTY_KEYS,
  ChronologyFilter,
  ChronologyFooter,
  hasChronologyFooter,
  useRecordChronology,
} from "../../components/recordchronology";
import {
  ConversationList,
  useChronologyCut,
} from "../../components/recordconversations";
import { MeetingBriefAction } from "../../components/recordmeetings";
import {
  RowAnswerActions,
  TimelineActions,
} from "../../components/timelineactions";
import { Button } from "../../design-system/atoms";
import { CallAction } from "../../design-system/callaction";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  hasTimelineFilters,
  type TimelineFilters,
  useRecordTimeline,
} from "../../design-system/recordtimeline";
import { omitted, SurfaceState } from "../../design-system/surfacestate";
import { GroupedTimelineList } from "../../design-system/timeline";
import { TimelineFilterBar } from "../../design-system/timelinefilterbar";
import { groupChronology } from "../../design-system/timelinegroups";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { HISTORY_CONVERSATION_PARAM } from "../../lib/contactpage.address";
import { useUrlParams } from "../../lib/urlstate";
import { useKnownContacts } from "./contactmeetings.names";
import { callBackNumber } from "./contactmemory.rows";
import { timelineState } from "./contacttimelinestate";
import "./contact360.css";
import type { OpenEmail } from "../../lib/openemail";
import { invalidateRecord } from "../../lib/recordwritekeys";
import type { TimelineFilter } from "../../lib/timelinefilter";
import { useViewerZone } from "../../lib/viewerzone";

// The tabs beside Overview that read what the 360 already assembled — the same
// rule the overview cards hold to (contactcards.tsx): a tab can never show a
// record the tab beside it is withholding. The Timeline's CHANGES half and the
// Files tab are the exceptions, and they fetch because the 360 carries
// neither.

type Contact360 = components["schemas"]["Contact360"];

// --- Timeline ---------------------------------------------------------------

type Activity = components["schemas"]["Activity"];

// The verbs one of the contact's activities offers, wherever it is drawn. That
// is its timeline row, and the "Just in" panel when it is the newest one in.
// The panel only answers, so `answerOnly` leaves the filing verbs to the row.
function ContactRowActions({
  activity,
  contactId,
  view,
  onBriefMeeting,
  answerOnly = false,
}: Readonly<{
  activity: Activity;
  contactId: string;
  view?: Contact360;
  onBriefMeeting?: BriefMeeting;
  answerOnly?: boolean;
}>) {
  const t = useT();
  const known = useKnownContacts(contactId, view?.contact.full_name);
  const Verbs = answerOnly ? RowAnswerActions : TimelineActions;
  return (
    <Verbs
      activity={activity}
      entityType="contact"
      entityId={contactId}
      contactId={contactId}
      contact={view?.contact}
      extra={(row) => (
        <>
          <MeetingBriefAction
            activity={row}
            onBriefMeeting={onBriefMeeting}
            facts={factsOfActivity(row, known)}
          />
          <CallAction
            appearance="button"
            label={t("record.verb.call")}
            number={callBackNumber(row.kind, view?.contact)}
            record={{ entityType: "contact", entityId: contactId }}
          />
        </>
      )}
    />
  );
}

/** The newest unanswered thing the contact sent, for the Overview's Focus card. */
export function ContactLatestInbound({
  latest,
  contactId,
  view,
  children,
}: Readonly<{
  latest: JustIn | undefined;
  contactId: string;
  view: Contact360;
  children: ReactNode;
}>) {
  return (
    <JustInScope
      latest={latest}
      entityType="contact"
      entityId={contactId}
      contact={view.contact}
      actions={(activity) => (
        <ContactRowActions
          activity={activity}
          contactId={contactId}
          view={view}
          answerOnly
        />
      )}
    >
      {children}
    </JustInScope>
  );
}

// A narrowed read that finds nothing says nothing about the contact, so it
// gets the filters' sentence rather than the empty record's.
function contactTimelineEmptyKey(
  filter: Exclude<TimelineFilter, "changes">,
  read: TimelineFilters,
): MessageKey {
  if (hasTimelineFilters(read)) {
    return "chronology.filteredEmpty";
  }
  return filter === "all"
    ? "contact.timeline.empty"
    : CHRONOLOGY_EMPTY_KEYS[filter];
}

/**
 * ContactTimelineTab is the contact's History, read through the same
 * `useRecordChronology` every record page uses. All and Threads show what was
 * said to them, and Changes what was changed about them.
 *
 * The exchanges are the 360's own section, already fetched, and one page of
 * it. When the server says there is more, the tab says so, so a cut list does
 * not read as the whole ledger.
 */
export function ContactTimelineTab({
  contactId,
  view,
  loading = false,
  onBriefMeeting,
  onOpenEmail,
}: Readonly<{
  contactId: string;
  /** Opens one message in the record's drawer, which the page owns. */
  onOpenEmail?: OpenEmail;
  view?: Contact360;
  loading?: boolean;
  // Opens the pre-meeting brief for one meeting row. The drawer lives on the
  // page, so the tab asks rather than renders it.
  onBriefMeeting?: BriefMeeting;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const readerZone = useViewerZone();
  const { filter, filters, setFilters, openCut, kinds, read } =
    useChronologyCut(contactId);
  // Every cut renders through the ONE chronicle, off the same groups: the
  // Conversations list is the same rows cut to the exchanges somebody can
  // answer, never a second rendering of what another cut already shows.
  const [params, setParams] = useUrlParams();
  const conversation = params.get(HISTORY_CONVERSATION_PARAM) ?? undefined;
  // One conversation narrows the read as the filters do, so it counts for the
  // filtered empty sentence and the narrowed wait too.
  const narrowedRead: TimelineFilters = { ...read, thread_key: conversation };
  const List =
    filter === "conversations" ? ConversationList : GroupedTimelineList;
  // Withheld on the 360 is withheld on every cut.
  // A narrowed read would draw the refusal as a failure.
  const withheld = view ? omitted(view, "activities") : false;
  // The 360's own page seeds the list; older pages and every narrowed read
  // come from the activity list itself.
  const timeline = useRecordTimeline("contact", contactId, {
    filters: narrowedRead,
    firstPage: view?.activities,
    enabled: !withheld,
  });
  const chronology = useRecordChronology({
    onOpenEmail,
    kind: "contact",
    recordId: contactId,
    filter,
    // RecordHistoryTab draws Changes here and pages its own feed.
    changesInPanel: true,
    activities: timeline.activities,
    activitiesHaveMore: timeline.hasNextPage,
    loadMore: timeline,
    // What a stored value needs to be read as what it means. This record holds
    // no money of its own, so the currency is absent and a minor-unit column
    // says so instead of printing an integer. No name resolver: a mail filed
    // here may have been sent by somebody else. A resolved link name would
    // hide that sender behind this contact's own.
    values: { currency: null, locale, zone: readerZone },
    renderActions: (activity) => (
      <ContactRowActions
        activity={activity}
        contactId={contactId}
        view={view}
        onBriefMeeting={onBriefMeeting}
      />
    ),
  });
  return (
    <Panel
      title={t("tab.timeline")}
      actions={
        hasChronologyFooter(filter, chronology) ? (
          <ChronologyFooter filter={filter} chronology={chronology} />
        ) : undefined
      }
    >
      <PanelBody>
        {conversation && (
          <Button
            variant="link"
            onClick={() => {
              const next = new Map(params);
              next.delete(HISTORY_CONVERSATION_PARAM);
              setParams(next);
            }}
          >
            {t("contact.channel.clearConversation")}
          </Button>
        )}
        {/* Both sets of dials under the head, in the one block the account and
            the project pages already put them in (`timeline-header`): the cuts
            through the chronology, then the narrowing of whichever cut is open.
            The pills wrap to as many rows as the column needs, which the head's
            single band cannot hold — and the two rows of controls read as one
            block here rather than as a head that grew. */}
        <div className="timeline-header">
          <ChronologyFilter filter={filter} conversations onFilter={openCut} />
          {filter !== "changes" && (
            <TimelineFilterBar
              key={contactId}
              value={filters}
              kinds={kinds}
              onChange={setFilters}
            />
          )}
        </div>
        {/* The Changes view IS the record's history: one reading of what
            changed on this record, and the one that can put a change back. A
            second rendering of the same audit rows beside it would be two
            answers to one question, and only one of them would ever carry the
            control. */}
        {filter === "changes" ? (
          <RecordHistoryTab
            kind="contact"
            id={contactId}
            restore={{
              // Handed over whether or not it is there. `RecordRestore.version`
              // is optional and the panel withholds the button when it is
              // absent, so a second guard here would be the same policy in two
              // places — and the company surface, which does not repeat it,
              // would be the one that looked wrong.
              version: view?.contact.version,
              onRestored: () =>
                invalidateRecord(queryClient, "contact", contactId),
            }}
          />
        ) : (
          <SurfaceState
            loadingLabel={t("tab.timeline")}
            state={timelineState(
              view,
              chronology,
              timeline,
              hasTimelineFilters(narrowedRead) && !withheld,
              loading,
            )}
            emptyLabel={t(contactTimelineEmptyKey(filter, narrowedRead))}
          >
            <List
              groups={groupChronology(chronology.entries, timeline.hasNextPage)}
              zone={readerZone}
            />
          </SurfaceState>
        )}
      </PanelBody>
    </Panel>
  );
}
