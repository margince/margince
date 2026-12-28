// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../api/schema";
import { AvatarStack } from "../design-system/avatarstack";
import { Clock, MapPin, Video } from "../design-system/icons";
import { DateTile } from "../design-system/meetingchange";
import { OffsiteLink } from "../design-system/offsitelink";
import { PanelRow } from "../design-system/panel";
import type { useRecordTimeline } from "../design-system/recordtimeline";
import { SparksGlyph } from "../design-system/sparksmark";
import { useT } from "../i18n";
import { useActivity } from "../lib/activityread";
import { PROVIDER_VIDEO_APP, VIDEO_APP_NAME } from "../lib/booking-video";
import { valueFor } from "../lib/labelfor";
import { useMeetingInvitation } from "../lib/meeting-invitation-query";
import { MeetingOthers } from "./meetingothers";
import {
  DaysAway,
  endOf,
  MeetingStatus,
  MeetingTitle,
  meetingTitle,
  opensMeetingPage,
  useMeetingSpan,
} from "./meetingrows";

type Activity = components["schemas"]["Activity"];
type Invitation = components["schemas"]["MeetingInvitation"];
type Listed = ReturnType<typeof useRecordTimeline>;
// The contact read's shape. A company's next meeting names its attendees as
// `display_name` and is mapped onto this one.
export type NextMeeting = components["schemas"]["Contact360NextMeeting"];

// The call's own join link, once the calendar has made one.
function JoinCall({ invitation }: Readonly<{ invitation: Invitation }>) {
  const t = useT();
  const ended =
    invitation.status === "canceled" || invitation.status === "canceling";
  if (!invitation.video_url || ended) return null;
  const video =
    invitation.provider &&
    valueFor(PROVIDER_VIDEO_APP, invitation.provider, undefined);
  const app = video && valueFor(VIDEO_APP_NAME, video, undefined);
  return (
    <li>
      <Video aria-hidden="true" />
      <OffsiteLink href={invitation.video_url}>
        {app
          ? t("contact.meetings.join", { app })
          : t("contact.meetings.joinCall")}
      </OffsiteLink>
    </li>
  );
}

// Who is in the room: their faces, then their names.
function NextAttendees({ next }: Readonly<{ next: NextMeeting }>) {
  const attendees = next.participants ?? [];
  if (
    attendees.length === 0 &&
    !next.other_participants?.length &&
    !next.participants_more
  )
    return null;
  return (
    <div className="meetingrows-attendees">
      {attendees.length > 0 && (
        <AvatarStack
          contacts={attendees.map((who) => ({
            name: who.full_name,
            identity: who.contact_id,
          }))}
        />
      )}
      <span className="t-caption">
        {attendees.map((who) => who.full_name).join(", ")}
        <MeetingOthers
          others={next.other_participants}
          more={next.participants_more}
          afterContacts={attendees.length > 0}
        />
      </span>
    </div>
  );
}

/** The next meeting, larger than the rows under it. One booked through Margince
 *  reads its invitation too, the read its own page makes, so the two agree. */
export function NextMeetingCard({
  next,
  asOf,
  activity,
  resolving = false,
  note,
  verbs,
}: Readonly<{
  next: NextMeeting;
  asOf: string;
  // The meeting's row in the record's list, which says whether it was booked
  // through Margince. Absent until that list arrives.
  activity?: Activity;
  // Its row is still being read, so whether an invitation holds the meeting
  // is not yet known.
  resolving?: boolean;
  // Margince's own line about why this meeting is worth reading ahead of.
  note?: Readonly<{ by: string; whyNow: string }>;
  verbs: ReactNode;
}>) {
  const t = useT();
  const opens = opensMeetingPage(activity);
  const invitation = useMeetingInvitation(opens ? next.activity_id : undefined);
  // Until the row and the invitation answer, the end is unknown. Draw no time
  // rather than a start that grows into a span a moment later.
  const end = invitation.data?.end ?? (activity && endOf(activity));
  const span = useMeetingSpan(next.starts_at, end, next.occurred_precision);
  const place = invitation.data?.location.trim();
  return (
    <PanelRow>
      <article className="meetingrows-row meetingrows-next">
        <DateTile
          at={next.starts_at}
          precision={next.occurred_precision}
          look="accent"
          large
        />
        <div className="meetingrows-body">
          <div className="meetingrows-headline">
            <MeetingTitle activityId={next.activity_id} opens={opens} lead>
              {meetingTitle(next.subject) ?? t("contact.meetings.untitled")}
            </MeetingTitle>
            <span className="meetingrows-badges">
              <DaysAway
                at={next.starts_at}
                precision={next.occurred_precision}
                asOf={asOf}
                lead
              />
              <MeetingStatus
                invitation={
                  invitation.data?.status ?? activity?.invitation_status
                }
              />
            </span>
          </div>
          <ul className="meetingrows-facts">
            {span && !resolving && !(opens && invitation.isPending) && (
              <li>
                <Clock aria-hidden="true" />
                <span className="t-num">{span}</span>
              </li>
            )}
            {place && (
              <li>
                <MapPin aria-hidden="true" />
                <span>{place}</span>
              </li>
            )}
            {invitation.data && <JoinCall invitation={invitation.data} />}
          </ul>
          <NextAttendees next={next} />
          {note && (
            <p className="meetingrows-agent">
              <SparksGlyph />
              <span>
                <span className="meetingrows-agent-by">{note.by}</span> ·{" "}
                {note.whyNow}
              </span>
            </p>
          )}
        </div>
        <div className="meetingrows-below">{verbs}</div>
      </article>
    </PanelRow>
  );
}

// The booked meeting, drawn large. The meeting's own row says whether it was
// booked through Margince. The record's list carries it unless a busy
// calendar pushed it past the first page; then it is read on its own.
export function NextMeetingLead({
  next,
  asOf,
  listed,
  withheld,
  note,
  verbs,
}: Readonly<{
  next: NextMeeting;
  asOf: string;
  listed: Listed;
  // The reader may not read the list, so no row is on its way.
  withheld: boolean;
  note?: Readonly<{ by: string; whyNow: string }>;
  verbs: ReactNode;
}>) {
  const listedRow = listed.activities.find(
    (activity) => activity.id === next.activity_id,
  );
  const readsOwn = !listedRow && listed.isSuccess && listed.hasNextPage;
  const ownRow = useActivity(next.activity_id, readsOwn);
  return (
    <NextMeetingCard
      next={next}
      asOf={asOf}
      activity={listedRow ?? ownRow.data}
      resolving={
        !listedRow &&
        ((listed.isPending && !withheld) || (readsOwn && ownRow.isFetching))
      }
      note={note}
      verbs={verbs}
    />
  );
}
