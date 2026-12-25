import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useCallback, useId, useState } from "react";
import type { components } from "../../api/schema";
import {
  type ActivityGate,
  contactOnSight,
  useActivityGate,
} from "../../components/activitygate";
import { useEmployerSummary } from "../../components/contactemployersummary";
import { MergedIntoSentence } from "../../components/historymergedref";
import {
  LatestInboundLine,
  useLatestInbound,
} from "../../components/latestinbound";
import {
  type BriefMeeting,
  MeetingBriefDrawer,
  useBriefFacts,
} from "../../components/meetingbrief";
import { useRailRename } from "../../components/railfield";
import { liveProjects } from "../../design-system/projectpicker";
import {
  RecordView,
  type RecordViewProps,
} from "../../design-system/recordview";
import { useT } from "../../i18n";
import {
  archivedContactRow,
  contactPageState,
  contactQuery,
  openingIdentity,
} from "../../lib/contact.queries";
import type { ContactTab } from "../../lib/contacttab";
import {
  currentEmployer,
  useEmploymentZone,
} from "../../lib/employmentcurrency";
import { useBriefedMeeting } from "../../lib/meetingbrief.address";
import { useOpenEmail } from "../../lib/openemail";
import { useKindWriteRefusal } from "../../lib/writerefusal";
import { BriefQueue } from "../brief/brief.queue";
import { useWaitingDraftBand } from "../mail/composewaitingdraft";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
import { useContact360 } from "./contact360";
import { ContactActions } from "./contactactions";
import { ArchivedContactPage } from "./contactarchived";
import { useConsentGuard } from "./contactconsentpanel";
import { ContactResearchDrawer } from "./contactdrawers";
import { useContactEdit } from "./contactedit";
import { ContactFollowState } from "./contactfollowstate";
import { ContactImpersonationWarning } from "./contactimpersonation";
import { ContactOpening } from "./contactopening";
import { ContactOverview } from "./contactoverview";
import { showOpenWork } from "./contactpromises";
import { ContactRail } from "./contactrail";
import { ContactSubtitle } from "./contactsubtitle";
import { ContactLatestInbound } from "./contacttabs";
import "./contact360.css";
import { RecordGone } from "../../components/recordgone";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useHiddenCoreFeatures } from "../../lib/corefeatures";
import { isGone } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { openContactTab } from "../worklist/worklist.return";
import {
  ContactActivityDrawer,
  ContactCallStart,
  ContactMailDrawer,
  ContactWriteTo,
  type Drawer,
  type PressedComposer,
  runContactMomentAction,
  useComposer,
} from "./contactpage.drawers";
import { ContactPulse } from "./contactpage.marks";
import {
  ContactRecordTabs,
  ContactTabPanel,
  contactTabForFeatures,
} from "./contactpage.tabs";

export { runContactMomentAction } from "./contactpage.drawers";

export type Contact360 = components["schemas"]["Contact360"];
type Contact = components["schemas"]["Contact"];
type Employment = components["schemas"]["Contact360Employment"];

export type ContactMomentAction = components["schemas"]["ContactMomentAction"];

// A message in the rail opens its reply only for a reader who may log one.
function replyVerb(
  activity: ActivityGate,
  openComposer: (intent: string, drafts: boolean, activityId: string) => void,
): ((activityId: string) => void) | undefined {
  if (activity.refusalKey) return undefined;
  return (activityId) => openComposer("", false, activityId);
}

// An archived contact that was merged says where it went, after its reason.
function mergedInto(row: Contact | undefined): ReactNode {
  if (!row?.archived_at || !row.merged_into_id) return undefined;
  return <MergedIntoSentence kind="contact" id={row.merged_into_id} />;
}

export function ContactPageV2({
  id,
  tab: addressedTab,
}: Readonly<{ id: string; tab: ContactTab }>) {
  const tab = contactTabForFeatures(addressedTab, useHiddenCoreFeatures());

  // Which message the drawer is showing. One drawer over the record, owned by
  // the page: the timeline and the rail both open into it, so a citation in
  // the aside and a row in the body lead to the same place.
  const [openEmail, setOpenEmail, emailFocus] = useOpenEmail();
  const t = useT();
  const readerZone = useViewerZone();
  const record = useQuery(contactQuery(id));
  // The server refuses the 360 and the guard for an archived row. The 360
  // runs beside the row read; the guard waits for its answer.
  const live = record.isSuccess && !record.data.archived_at;
  // Read at screen level and handed down, so the schema request runs BESIDE
  // the contact's rather than after it — an edit opened before this landed
  // would otherwise offer a form with no custom fields on it.
  const view = useContact360(id, !record.data?.archived_at);

  const guard = useConsentGuard(id, live);
  const activity = useActivityGate(
    "contact",
    contactOnSight(record.data ?? null),
  );
  const latest = useLatestInbound("contact", id);
  const writeRefusalId = useId();

  // Which drawer is open, if any. One at a time: two surfaces over the same
  // record would each claim to be the thing the reader is doing.
  const [drawer, setDrawer] = useState<Drawer>(null);
  const openCallLog = useCallback(() => setDrawer("activity_call"), []);
  const [briefedMeeting, openBriefAddress] = useBriefedMeeting();
  const brief = useBriefFacts(briefedMeeting, view.data?.next_meeting);
  const openBrief: BriefMeeting = (activityId, meeting) => {
    brief.keep(activityId, meeting);
    openBriefAddress(activityId);
  };
  // What the action that opened the composer wanted written. A rung knows WHY
  // it fired and says so in its prefill; before this the client dropped that
  // on the floor and opened the same empty composer as the generic button, so
  // "Draft a follow-up" and "Write an email" did exactly the same thing.
  const [composerAsk, setComposerAsk] = useState<PressedComposer>({
    intent: "",
    drafts: false,
  });
  // BOTH doors to the composer, answered in one place: the address opens it on
  // arrival, pressing "Write an email" opens it after. The page is at its
  // complexity ceiling — the lint says so — so the question is settled in the
  // hook rather than in two conditionals in the markup.
  const composer = useComposer(t, drawer === "composer", composerAsk, () =>
    setDrawer(null),
  );

  // Every path to the composer goes through here, and the intent it opens with
  // is decided ONCE, on the way in. Two rules the two callers each get wrong on
  // their own: the generic "Write an email" must clear the reason the last rung
  // left behind, or it inherits a subject nobody asked for; and a composer
  // already on screen keeps what it holds, because a reader mid-sentence is not
  // asking to have their words replaced.
  const openComposer = (
    intent: string,
    drafts = false,
    activityId?: string,
    address?: string,
    initialMessage?: Readonly<{ subject: string; body: string }>,
  ) => {
    if (drawer !== "composer") {
      setComposerAsk({ intent, drafts, activityId, address, initialMessage });
    }
    setDrawer("composer");
  };

  // Every write affordance on this page that changes the RECORD answers one
  // question, asked once: an archived contact takes no changes, and one this
  // caller cannot write takes none from them. The rail's inline fields ask
  // the same of the same row (contactrail.tsx); this is the header's and the
  // tabs' copy of the answer, and the one sentence both point at.
  const readOnlyReasonId = useId();
  // A 360 cached from before the archive would not say the row is archived.
  const shownRow = record.data?.archived_at ? record.data : view.data?.contact;
  const readOnlyReason = useKindWriteRefusal("contact", shownRow);
  const refusedReasonId = readOnlyReason ? readOnlyReasonId : undefined;
  // A live contact states its read-only sentence in the head's View only
  // pill; the archived page states it in its band.
  const { band, draft } = useWaitingDraftBand({
    anchor: { type: "contact", id },
    composerOpen: drawer === "composer",
    onOpen: () => openComposer(""),
    readOnlyReason: record.data?.archived_at ? readOnlyReason : undefined,
    readOnlyReasonId,
    readOnlyMore: mergedInto(record.data),
    // A live contact's Overview holds the draft in its Focus card's step slot.
    cardShown: tab === "overview",
    live,
  });

  const archived = archivedContactRow(record);
  if (archived) {
    return (
      <ArchivedContactPage
        contact={archived}
        band={band}
        refusedReasonId={readOnlyReasonId}
      />
    );
  }
  const reads = contactPageState(record, view);
  if (reads === "opening") {
    return <ContactOpening id={id} {...openingIdentity(record, view)} />;
  }
  if (reads === "notOpened" || !view.data) {
    return (
      <ContactNotOpened
        gone={readsGone(record, view)}
        onRetry={() => {
          if (record.isError) void record.refetch();
          if (view.isError) void view.refetch();
        }}
      />
    );
  }

  const contact = view.data.contact;
  // The guard is the RAIL'S, not the hero button's. It answers one verdict per
  // purpose, and the button used to refuse when none of them was `allowed` —
  // which asked a question this page cannot answer, because whether a message
  // may go depends on what the message IS. A contact who stopped the newsletter
  // can still be sent their invoice, and telling their rep the product would
  // not let them write at all is how a lawful message goes out some other way.

  // The action loop. Every surface the contract can name routes to
  // `runContactMomentAction`, a standalone function rather than a closure here
  // so its switch's own branches are not this component's cognitive weight.
  const openTab = (next: ContactTab) => openContactTab(id, next);
  const runAction = (action: ContactMomentAction) =>
    runContactMomentAction(action, t, {
      contactId: id,
      openComposer,
      setDrawer,
      openBrief: openBriefAddress,
      openTasks: () => showOpenWork(view.data),
      openMeetings: () => openTab("meetings"),
      nextMeetingId: view.data.next_meeting?.activity_id ?? null,
    });

  const contactDetails = (
    <ContactRail
      view={view.data}
      consent={{
        guard: guard.data,
        loading: guard.isPending,
        failed: guard.isError,
        onRetry: () => void guard.refetch(),
      }}
      writeRefusalId={writeRefusalId}
      onMessage={replyVerb(activity, openComposer)}
    />
  );

  return (
    <div className="wrap">
      {/* Inside the gutter, not around it: the page's root is what insets it,
          and everything on the page, the rail included, answers a pressed
          address with this page's own composer. */}
      <ContactWriteTo
        contactId={id}
        onWrite={({ draftIntent, address, initialMessage }) =>
          openComposer(
            draftIntent ?? "",
            draftIntent !== undefined,
            undefined,
            address,
            initialMessage,
          )
        }
      >
        <ContactCallStart
          contactId={id}
          canLog={!activity.pending && activity.refusedId === undefined}
          onCall={openCallLog}
        >
          <ContactRecordView
            contact={contact}
            employments={view.data.employments?.data}
            // The contact's details, under the head in the left card. They hold
            // for the contact, not the open tab, so every tab passes the same.
            // The split folds them above the feed once the row has no room.
            aside={contactDetails}
            name={contact.full_name}
            identity={contact.id}
            // What they do and where under the name, then the pills. The ways
            // to reach them are details, and live in the aside.
            nameBadge={<ContactSubtitle view={view.data} />}
            pulse={
              <ContactPulse view={view.data} reasonId={readOnlyReasonId} />
            }
            latest={
              tab !== "overview" && (
                <LatestInboundLine
                  latest={latest}
                  onOpen={() => openTab("overview")}
                />
              )
            }
            actions={
              // refusedReasonId is the sentence the View only pill holds.
              // It is one write gate for the whole header, not a narrower one per
              // verb. Edit, merge and archive ride inside the header's menu,
              // so they read it too.
              <ContactActions
                view={view.data}
                contactId={id}
                onWrite={() => openComposer("")}
                onResearch={() => setDrawer("research")}
                onLogActivity={() => setDrawer("activity_log")}
                onAddTask={() => setDrawer("activity_task")}
                activity={activity}
                writeRefusalId={writeRefusalId}
                refusedReasonId={refusedReasonId}
              />
            }
            zone={readerZone}
            // Stated once for the page, where both columns and every tab can see
            // it. Every control the record refuses points at its reason by id.
            band={band}
            overviewOpen={tab === "overview"}
            tabs={
              <ContactRecordTabs
                view={view.data}
                value={tab}
                onChange={openTab}
              />
            }
          >
            <ContactImpersonationWarning
              contact={contact}
              refusedReasonId={refusedReasonId}
            />
            {tab === "overview" && (
              <>
                <ContactFollowState contactId={id} />
                <ContactLatestInbound
                  latest={latest}
                  contactId={id}
                  view={view.data}
                >
                  <ContactOverview
                    view={view.data}
                    onAction={runAction}
                    onOpenEmail={setOpenEmail}
                    onOpenTab={openTab}
                    draft={draft}
                    readOnlyReason={readOnlyReason}
                    onAddTask={
                      !activity.pending && activity.refusedId === undefined
                        ? () => setDrawer("activity_task")
                        : undefined
                    }
                  />
                </ContactLatestInbound>
              </>
            )}

            <ContactTabPanel
              tab={tab}
              contactId={id}
              view={view.data}
              onBriefMeeting={openBrief}
              onAction={runAction}
              onOpenEmail={setOpenEmail}
              onWrite={() => openComposer("")}
              onResearch={() => setDrawer("research")}
              refusedReasonId={refusedReasonId}
            />
            {/* One drawer over the record. The timeline's rows and the rail's
          citations both open into it, so a reader who finds a message in the
          aside and one who finds it in the body land in the same place. */}
            <OpenEmailDrawer
              activityId={openEmail}
              zone={readerZone}
              focus={emailFocus}
              onClose={() => setOpenEmail(null)}
            />
            <ContactMailDrawer
              contactId={id}
              view={view.data}
              recordAddress={
                composer.address ?? contact.primary_email ?? undefined
              }
              open={composer.open}
              intent={composer.intent}
              threadId={composer.threadId}
              draftOnOpen={composer.draftOnOpen}
              initialMessage={composer.initialMessage}
              onClose={composer.close}
            />
            <ContactResearchDrawer
              contactId={id}
              contactName={contact.full_name}
              providerProfiles={view.data.provider_profiles}
              open={drawer === "research"}
              onClose={() => setDrawer(null)}
            />
            <MeetingBriefDrawer
              activityId={briefedMeeting}
              open={briefedMeeting !== null}
              onClose={() => openBriefAddress(null)}
              projects={liveProjects(view.data.projects)}
              meeting={brief.meeting}
              preparedFor={{
                name: contact.full_name,
                identity: contact.id,
              }}
              onOpenEmail={setOpenEmail}
            />
            <ContactActivityDrawer
              contactId={id}
              drawer={drawer}
              onClose={() => setDrawer(null)}
            />
            {/* The work queue, over the record: the same drawer the Home page
            opens, driven by the same address, so a link to it from here
            and from there is one link. */}
            <BriefQueue />
          </ContactRecordView>
        </ContactCallStart>
      </ContactWriteTo>
    </div>
  );
}

// The record renamed from its heading, through the details' own edit. Its
// mark carries the current employer's logo.
function ContactRecordView({
  contact,
  employments,
  ...view
}: RecordViewProps &
  Readonly<{ contact: Contact; employments?: readonly Employment[] }>) {
  const t = useT();
  const rename = useRailRename(
    useContactEdit(contact),
    "full_name",
    t("create.fullName"),
  );
  const current = currentEmployer(employments, useEmploymentZone());
  const employer = useEmployerSummary(current?.company_id).data;
  return (
    <RecordView
      {...view}
      rename={rename}
      avatarBadge={employer?.archived_at ? null : employer?.logo_url}
    />
  );
}

// A failed row read decides. After a live row, the 360 can still find the
// contact gone, since it can go between the two reads.
function readsGone(
  record: Readonly<{ isError: boolean; error: unknown }>,
  view: Readonly<{ error: unknown }>,
): boolean {
  return isGone(record.isError ? record.error : view.error);
}

// A read no retry can answer says the contact is not there; any other failure
// keeps the page's own sentence.
function ContactNotOpened({
  gone,
  onRetry,
}: Readonly<{ gone: boolean; onRetry: () => void }>) {
  const t = useT();
  return (
    <div className="wrap">
      {gone ? (
        <RecordGone kind="contact" />
      ) : (
        <ErrorLine
          actions={<Button onClick={onRetry}>{t("common.retry")}</Button>}
        >
          {t("contact.page.notOpened")}
        </ErrorLine>
      )}
    </div>
  );
}
