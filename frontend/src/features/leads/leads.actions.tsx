import { Check } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";
import { useActivityGate, writableTarget } from "../../components/activitygate";
import { AddToShortlistAction } from "../../components/addtoshortlist";
import { CopyRecordLink } from "../../components/copyrecordlink";
import { EntityRef } from "../../components/entityref";
import { LogActivityAction } from "../../components/logactivity.action";
import { Button } from "../../design-system/atoms";
import { IconAction } from "../../design-system/iconaction";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import { useT } from "../../i18n";
import { useDealReviewHref } from "../../lib/leaddealreview";
import { leadIdentityName } from "../../lib/leadname";
import { ACTION_PARAM, CALL_ACTION } from "../../lib/leads.address";
import { useShortcut } from "../../lib/shortcuts";
import { useUrlParams } from "../../lib/urlstate";
import { RecordEmailVerb } from "../records/recordemail";
import { ShareAction } from "../records/share";
import { ReopenAction, terminalSentence } from "./leadband";
import { promoteEligible } from "./leadpresentation";
import type { Lead, LeadWriter } from "./leads";
import { DisqualifyDialog } from "./leads.disqualify";
import { DemoteAction } from "./leads.promotion";
import { QualifyDialog } from "./leads.qualify";

// A closed lead says so in the status of its Focus card. This is the sentence
// its refused controls point at, kept for assistive technology rather than
// drawn a second time.
function ClosedReason({
  lead,
  writer,
  id,
}: Readonly<{ lead: Lead; writer: LeadWriter; id: string }>) {
  const t = useT();
  const sentence = lead.archived_at
    ? terminalSentence(lead, writer, t)
    : undefined;
  return sentence ? (
    <p id={id} className="sr-only">
      {sentence}
    </p>
  ) : null;
}

function PromoteVerb({
  lead,
  onQualify,
}: Readonly<{ lead: Lead; onQualify: () => void }>) {
  const t = useT();
  const reviewDeal = useDealReviewHref(lead);
  return (
    <Button
      variant="primary"
      data-testid="lead-qualify"
      reason={promoteEligible(lead) ? undefined : t("lead.promoteIneligible")}
      onClick={onQualify}
    >
      {/* No `size`: the button owns its icon's geometry, and a call site
          that names one is a second author of it. */}
      <Check aria-hidden="true" />{" "}
      {t(reviewDeal ? "lead.intent.reviewDeal" : "lead.promote")}
    </Button>
  );
}

// The kind each header verb opens the drawer on; Log starts on a note.
const OPENING_KIND = {
  log: undefined,
  task: "task",
  call: "call",
} as const;

// The lead's identity row and its verbs. It stands apart from LeadScreen to
// keep that render inside the complexity budget. A header is a unit of its own:
// the name, why the verbs are gone when they are, and the verbs themselves.
export function LeadActions({
  lead,
  id,
  writer,
  onQualify,
  onDisqualify,
  onLogged,
  terminalReasonId,
  refusedReasonId,
  emailOpen,
  onEmailOpenChange,
}: Readonly<{
  lead: Lead;
  id: string;
  // The closure sentence reads who may reopen the lead.
  writer: LeadWriter;
  onQualify: () => void;
  onDisqualify: () => void;
  // Fires once the Log activity/Add task drawer logs something. The page then
  // re-polls the ladder fields an activity can move (status, score, the next
  // task), the same rule the drawer's own `onLogged` states.
  onLogged: () => void;
  // The id of the one sentence this page prints about why the lead takes no
  // changes. Every refused control points at it rather than repeating it,
  // which is what stops a terminal lead printing the same line five times.
  terminalReasonId: string;
  // That same id while the sentence is on the page, and undefined while the
  // lead takes writes. The sentence shows when the lead is closed or not this
  // caller's to change. Email writes no lead row, so it reads closure alone.
  refusedReasonId?: string;
  // The header's composer, lifted to LeadRecord: the "Answer" row's own Reply
  // verb opens this same state rather than a copy of it.
  emailOpen: boolean;
  onEmailOpenChange: (open: boolean) => void;
}>) {
  const t = useT();
  // Independent of the terminal check: a live lead a seat may not log against
  // is refused for this reason, not that one.
  const activity = useActivityGate("lead", writableTarget(lead));
  const archived = lead.archived_at ? terminalReasonId : undefined;
  // A closed lead keeps its verbs, refused by the page's sentence. A verb this
  // reader may not use is left out.
  const logOffered = Boolean(archived) || !activity.refusalKey;
  const recordOffered = Boolean(archived) || !writer.readOnly;
  const logPending = !archived && activity.pending;
  // The verb the reader arrived to perform, named by the address rather than
  // guessed. A link sent here to log a call says so. The drawer then opens on
  // the call instead of the note they would have to change.
  //
  // It stays in the address, like every other dial this product carries. The
  // link is one somebody can paste, and Back returns to the screen it named.
  const [params] = useUrlParams();
  const askedToLogCall = params.get(ACTION_PARAM) === CALL_ACTION;
  const [drawer, setDrawer] = useState<"log" | "call" | "task" | null>(
    askedToLogCall ? "call" : null,
  );
  // A link pressed on the record the reader is already on changes only the
  // address, with no remount. So the initializer above never runs again.
  useEffect(() => {
    if (askedToLogCall) {
      setDrawer("call");
    }
  }, [askedToLogCall]);
  const logOpen = logOffered && !logPending && !archived;
  const logKeys = useShortcut(
    "record.logActivity",
    () => setDrawer("log"),
    logOpen,
  );
  const taskKeys = useShortcut(
    "record.addTask",
    () => setDrawer("task"),
    logOpen,
  );
  const writeKeys = useShortcut(
    "record.writeEmail",
    () => onEmailOpenChange(true),
    logOpen,
  );
  return (
    <>
      <ClosedReason lead={lead} writer={writer} id={terminalReasonId} />
      {/* Promote is the page's one primary action and it leads, in the header
          where a reader looks for the verb (ADR-0108). Ineligibility is stated
          on the control itself: a disabled button whose reason is elsewhere is
          a dead button. */}
      {!lead.archived_at && recordOffered && (
        <PromoteVerb lead={lead} onQualify={onQualify} />
      )}
      {/* The shared Email verb every record header carries. Its open state is
          lifted so the overview's "Answer" row can open this same composer. */}
      {logOffered && (
        <>
          <RecordEmailVerb
            entityType="lead"
            entityId={id}
            recordAddress={lead.email ?? undefined}
            disabledReasonId={archived}
            disabled={logPending}
            open={emailOpen}
            onOpenChange={onEmailOpenChange}
            keyShortcuts={writeKeys}
          />
          {/* A lead has no phone screen of its own, so Call records what
              happened, the drawer opened on a call. A meeting is booked with
              a contact, which a lead becomes when it is qualified. */}
          <IconAction
            label={t("contact.action.call")}
            word={t("record.verb.call")}
            action="call"
            disabled={logPending}
            reasonId={archived}
            onClick={() => setDrawer("call")}
          />
          <IconAction
            label={t("scheduling.bookContact")}
            word={t("record.verb.meet")}
            action="bookMeeting"
            reasonId={archived}
            reason={archived ? undefined : t("lead.meetNeedsContact")}
          />
          {/* A CRM a rep cannot write a meeting into is a CRM that only
              reads. This is the standing way in, the same pair
              contactactions.tsx and companyheaderactions.tsx carry: what
              happened, and what happens next. */}
          <IconAction
            label={t("log.title")}
            word={t("record.verb.log")}
            action="logActivity"
            disabled={logPending}
            reasonId={archived}
            keyShortcuts={logKeys}
            onClick={() => setDrawer("log")}
          />
        </>
      )}
      {drawer && (
        <LogActivityAction
          entityType="lead"
          entityId={id}
          askedKind={OPENING_KIND[drawer]}
          openOnMount
          onLogged={onLogged}
          onClose={() => setDrawer(null)}
        />
      )}
      {/* Everything else this lead offers, behind one trigger. Qualify and
          Email are what a rep reaches for between calls; the rest are rare
          enough that a reader hunting one of them should not have to read
          past them to find a common verb.

          A terminal lead keeps these controls, disabled with the reason:
          hiding the control hides a fact the reader needs. Both closures
          (disqualified and promoted) reach this page, and the band above
          names which. The sentence is passed in because a reason minted
          in the panel would not exist until the menu was first opened. */}
      <OverflowMenu
        label={t("record.moreActions")}
        word={t("record.verb.more")}
        glyphs="action"
      >
        <MenuGroup>
          {logOffered && (
            <Button
              action="addTask"
              disabled={logPending}
              reasonId={archived}
              onClick={() => setDrawer("task")}
              aria-keyshortcuts={taskKeys}
            >
              {t("log.addTask")}
            </Button>
          )}
          {/* The ways back out of a closure, offered by the closure that was
              taken: a promotion is the demote's to reverse, a disqualification
              the reopen's. Neither is on a live lead. */}
          <ReopenAction lead={lead} />
          {lead.promoted_contact_id && <DemoteAction id={lead.id} />}
        </MenuGroup>
        <MenuGroup>
          {recordOffered && (
            <ShareAction
              recordType="lead"
              recordId={lead.id}
              disabledReasonId={refusedReasonId}
            />
          )}
          <CopyRecordLink route={{ screen: "leads", id: lead.id }} />
          {/* The server keeps no list membership for a closed lead. */}
          <AddToShortlistAction
            entityType="lead"
            entityId={lead.id}
            reasonId={archived}
          />
        </MenuGroup>
        <MenuGroup>
          {/* Last and in ink, not red: closing a lead is ordinary work, and
              Reopen walks it back. It asks why, in its own dialog. A terminal
              lead keeps the control, disabled with the page's one reason. */}
          {recordOffered && (
            <Button
              action="disqualify"
              data-testid="lead-disqualify"
              reasonId={refusedReasonId}
              onClick={onDisqualify}
            >
              {t("record.disqualify")}
            </Button>
          )}
        </MenuGroup>
      </OverflowMenu>
    </>
  );
}

// The two governed-transition dialogs, mounted only while open. They are keyed
// by the lead, so a half-filled deal block never carries to the next lead. The
// qualify outcome comes back as the sentence the page shows.
export function LeadDialogs({
  lead,
  dialog,
  onClose,
  onQualified,
}: Readonly<{
  lead: Lead;
  dialog: "qualify" | "disqualify" | null;
  onClose: () => void;
  // The sentence for the page, and the deal to take the reader to. No deal
  // comes when none was opened or the reader has already left the page.
  onQualified: (done: ReactNode, dealId?: string) => void;
}>) {
  const t = useT();
  if (dialog === "qualify") {
    return (
      <QualifyDialog
        key={`qualify-${lead.id}`}
        lead={lead}
        open
        onClose={onClose}
        onQualified={(result, stillHere) =>
          onQualified(
            <span>
              {t("lead.qualify.done", {
                name: leadIdentityName(lead),
              })}{" "}
              <EntityRef kind="contact" id={result.contact.id} />
              {result.deal_id && (
                <>
                  {" · "}
                  <EntityRef kind="deal" id={result.deal_id} />
                </>
              )}
            </span>,
            stillHere ? (result.deal_id ?? undefined) : undefined,
          )
        }
      />
    );
  }
  if (dialog === "disqualify") {
    return (
      <DisqualifyDialog
        key={`disqualify-${lead.id}`}
        lead={lead}
        open
        onClose={onClose}
        onDisqualified={onClose}
      />
    );
  }
  return null;
}
