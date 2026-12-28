import { type Ref, useCallback, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { useActivityGate } from "../../components/activitygate";
import type { BriefMeeting } from "../../components/meetingbrief/facts";
import { RecordMeetings } from "../../components/recordmeetings";
import { useViewOnlyShown } from "../../components/viewonly";
import { Button } from "../../design-system/atoms";
import { Link } from "../../design-system/icons";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCopyBookingLink } from "../../lib/bookinglinkcopy";
import { useCan, useGrantRefused } from "../../lib/capability";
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
  const booking = useBookingOffer(view);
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
      emptyNote={t(emptyNoteKey(booking.offered, Boolean(bookingLink.url)))}
      booking={{
        verbs: (lead) =>
          (booking.offered || bookingLink.url) && (
            <>
              {booking.offered && (
                <BookMeeting
                  view={view}
                  disabled={loading || !view || booking.pending}
                  lead={lead}
                  ref={bookRef}
                />
              )}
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
        notice: (booking.refusal || bookingLink.copy.notice) && (
          <div className="pe-copy-notice">
            {booking.refusal && <p className="t-caption">{booking.refusal}</p>}
            {bookingLink.copy.notice && (
              <>
                {bookingLink.copy.notice}
                <p className="pe-copy-url">{bookingLink.url}</p>
              </>
            )}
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

// Whether this reader may book this contact at all. `refusal` is the sentence
// for it, given only where the page's View only chip does not say it.
function useBookingOffer(view: Contact360 | undefined) {
  const t = useT();
  const gate = useActivityGate("contact", view?.contact ?? null);
  const pageSaysIt = useViewOnlyShown("contact", view?.contact);
  const unsaid = !gate.pending && !pageSaysIt;
  // The chip shows for every lapsed license and read seat, so without it a
  // refused grant is the role's.
  const roleLacksBooking = useGrantRefused({
    object: "activity",
    action: "create",
  });
  return {
    offered: gate.refusalKey === undefined,
    pending: gate.pending,
    refusal:
      gate.refusalKey && unsaid
        ? t(roleLacksBooking ? "contact.meetings.bookRefused" : gate.refusalKey)
        : undefined,
  };
}

// An empty tab names the ways to start a meeting that this reader has.
function emptyNoteKey(mayBook: boolean, hasLink: boolean): MessageKey {
  if (!mayBook) return "contact.meetings.noneBooked";
  return hasLink
    ? "contact.meetings.emptyNote.contact"
    : "contact.meetings.emptyNote.contactNoLink";
}

// The tab's own verb: a meeting with this contact, from the booking flow.
// Filled only while nothing is booked; then it is the tab's next move.
function BookMeeting({
  view,
  disabled,
  lead,
  ref,
}: Readonly<{
  view?: Contact360;
  disabled: boolean;
  lead: boolean;
  ref: Ref<HTMLButtonElement>;
}>) {
  const t = useT();
  return (
    <Button
      ref={ref}
      variant={lead ? "primary" : undefined}
      disabled={disabled}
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
