import { type Ref, useCallback, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { useActivityGate } from "../../components/activitygate";
import type { BriefMeeting } from "../../components/meetingbrief/facts";
import { RecordMeetings } from "../../components/recordmeetings";
import { Button } from "../../design-system/atoms";
import { Link } from "../../design-system/icons";
import { useT } from "../../i18n";
import { useCopyBookingLink } from "../../lib/bookinglinkcopy";
import { useCan } from "../../lib/capability";
import { navigate } from "../../lib/router";
import { useSchedulingProfile } from "../../lib/scheduling-profile-query";
import { useKnownContacts } from "./contactmeetings.names";
import {
  type CopiedLink,
  useMeetingProposals,
  WaitingSection,
} from "./contactmeetings.waiting";
import { momentDrafts } from "./contactpage.drawers";
import "./contact360.css";

type Contact360 = components["schemas"]["Contact360"];
type ContactMomentAction = components["schemas"]["ContactMomentAction"];

// One verb off a moment, rendered where the meeting it is about already sits.
// The moment's OWN card (contacttoday.tsx) carries the same contract for the
// record's front page; this is the tab's copy of the button, not of the
// gating logic: `state` and `blocked_reason` come straight off the action.
function MeetingMomentAction({
  action,
  onAction,
}: Readonly<{
  action: ContactMomentAction;
  onAction?: (action: ContactMomentAction) => void;
}>) {
  const t = useT();
  if (!onAction) {
    return null;
  }
  const blocked = action.state === "blocked";
  const drafts = momentDrafts(action);
  return (
    <Button
      variant={drafts ? "aiQuiet" : "ghost"}
      onClick={() => onAction(action)}
      reason={
        blocked
          ? (action.blocked_reason ?? t("contact.rail.blocked"))
          : undefined
      }
    >
      {action.label}
    </Button>
  );
}

/**
 * ContactMeetingsTab is the record's Meetings tab with the contact's own
 * parts: the ways to book them, and the invitations still waiting on their
 * answer. The booked meeting leads from this contact's activity link, not
 * their account's: the company's answer names a meeting this contact may not
 * be in.
 */
export function ContactMeetingsTab({
  view,
  loading = false,
  onBriefMeeting,
  onAction,
}: Readonly<{
  view?: Contact360;
  loading?: boolean;
  onBriefMeeting?: BriefMeeting;
  // Runs a moment's own verb ("Draft agenda" today, whatever the ladder grows
  // next tomorrow) through the page's one action loop, the same door the
  // record's front page opens.
  onAction?: (action: ContactMomentAction) => void;
}>) {
  const t = useT();
  const canReadActivity = useCan("activity", "read");
  // Reading past proposals does not attach anything to the contact.
  const proposals = useMeetingProposals(
    canReadActivity ? view?.contact.id : undefined,
  );
  const bookButton = useRef<HTMLButtonElement | null>(null);
  // The booking verb that focus was handed to after a withdrawal. The last
  // withdrawal can turn the tab empty, which draws the verb again elsewhere.
  // Focus follows it if the first copy left it on the page.
  const handedFocus = useRef<HTMLButtonElement | null>(null);
  const bookRef = useCallback((node: HTMLButtonElement | null) => {
    bookButton.current = node;
    const left = handedFocus.current;
    if (node && left && !left.isConnected) {
      handedFocus.current = null;
      if (document.activeElement === document.body) node.focus();
    }
  }, []);
  const [copiedUrl, setCopiedUrl] = useState<string | null>(null);
  const copied: CopiedLink = { url: copiedUrl, onCopied: setCopiedUrl };
  // The prep chip and its agenda verb belong only to a meeting-prep moment,
  // which is about the next meeting. Other moments say nothing about one.
  const meetingPrep =
    view?.moment?.rule === "meeting_prep" ? view.moment : undefined;
  const bookingLink = useBookingLink(copied);
  const known = useKnownContacts(view?.contact.id, view?.contact.full_name);
  return (
    <RecordMeetings
      entity="contact"
      recordId={view?.contact.id}
      view={view}
      loading={loading}
      next={view?.next_meeting}
      onBriefMeeting={onBriefMeeting}
      knownContacts={known}
      name={view?.contact.full_name}
      emptyNote={t(
        bookingLink.url
          ? "contact.meetings.emptyNote.contact"
          : "contact.meetings.emptyNote.contactNoLink",
      )}
      booking={{
        verbs: (lead) => (
          <>
            <BookMeeting
              view={view}
              loading={loading}
              lead={lead}
              ref={bookRef}
            />
            {bookingLink.url && (
              <Button onClick={bookingLink.copy.copy}>
                <Link aria-hidden="true" />
                {t(
                  copied.url === bookingLink.url
                    ? "scheduling.copied"
                    : "contact.meetings.copyBookingLink",
                )}
              </Button>
            )}
          </>
        ),
        notice: bookingLink.copy.notice && (
          <div className="pe-copy-notice">
            {bookingLink.copy.notice}
            <p className="pe-copy-url">{bookingLink.url}</p>
          </div>
        ),
      }}
      nextNote={meetingPrep && { by: "Margince", whyNow: meetingPrep.why_now }}
      nextVerbs={meetingPrep?.secondary_actions?.map((action) => (
        <MeetingMomentAction
          key={action.label}
          action={action}
          onAction={onAction}
        />
      ))}
      waiting={
        view &&
        (proposals.isError || Boolean(proposals.data?.length)) && (
          <WaitingSection
            contact={view.contact}
            proposals={proposals}
            copied={copied}
            afterWithdraw={() => {
              handedFocus.current = bookButton.current;
              return bookButton.current;
            }}
          />
        )
      }
    />
  );
}

// The tab's own verb: a meeting with this contact, from the booking flow.
// Filled only while nothing is booked; then it is the tab's next move.
function BookMeeting({
  view,
  loading,
  lead,
  ref,
}: Readonly<{
  view?: Contact360;
  loading: boolean;
  lead: boolean;
  ref: Ref<HTMLButtonElement>;
}>) {
  const t = useT();
  const gate = useActivityGate("contact", view?.contact ?? null);
  return (
    <Button
      ref={ref}
      variant={lead ? "primary" : undefined}
      disabled={loading || !view || gate.pending}
      reason={gate.refusalKey ? t(gate.refusalKey) : undefined}
      onClick={() => {
        if (view)
          navigate({ screen: "book", id: `contact-${view.contact.id}` });
      }}
    >
      {t("scheduling.bookContact")}
    </Button>
  );
}

// The reader's own public link, for a contact who would rather pick a time
// themselves. Offered only while the page takes bookings: a paused link hands
// the contact a page that turns them away.
function useBookingLink(copied: CopiedLink) {
  const t = useT();
  const profile = useSchedulingProfile();
  const url = profile.data?.enabled ? (profile.data.public_url ?? "") : "";
  const copy = useCopyBookingLink(
    url,
    {
      copy: t("contact.meetings.copyBookingLink"),
      copied: t("scheduling.copied"),
      remedy: t("scheduling.copyFallback"),
    },
    () => copied.onCopied(url),
  );
  return { url, copy };
}
