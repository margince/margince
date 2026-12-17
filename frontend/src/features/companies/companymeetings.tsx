// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMemo, useState } from "react";
import {
  type BriefMeeting,
  useBriefFacts,
} from "../../components/meetingbrief/facts";
import type { NextMeeting } from "../../components/meetingnext";
import { RecordMeetings } from "../../components/recordmeetings";
import { useCan } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import type { Company360View } from "./companies";
import { upcomingMeeting } from "./companynextmeeting";

// The account's next meeting in the shape the meeting card draws. The account
// read names an attendee `display_name` where the contact read says
// `full_name`; the rest is one shape.
export function nextMeetingOf(
  view: Company360View,
  zone: string,
): NextMeeting | undefined {
  const meeting = upcomingMeeting(view, zone);
  if (!meeting) return undefined;
  const { participants, ...rest } = meeting;
  return {
    ...rest,
    participants: participants.map((who) => ({
      contact_id: who.contact_id,
      full_name: who.display_name,
    })),
  };
}

// The meeting whose brief is open, and what the page knows about its room.
export function usePreparedMeeting(view: Company360View | undefined) {
  const companyZone = useCompanyZone();
  const [preparing, setPreparing] = useState<string | null>(null);
  const brief = useBriefFacts(
    preparing,
    view && nextMeetingOf(view, companyZone),
  );
  const prepare: BriefMeeting = (activityId, meeting) => {
    brief.keep(activityId, meeting);
    setPreparing(activityId);
  };
  return { preparing, setPreparing, brief, prepare };
}

/**
 * CompanyMeetingsTab is the account's Meetings tab: every meeting filed
 * against the account, its deals or the contacts who work there. It has no
 * booking verb of its own, because a meeting is booked with one contact. The
 * Contacts tab leads to each of them.
 */
export function CompanyMeetingsTab({
  companyId,
  view,
  loading,
  onBriefMeeting,
}: Readonly<{
  companyId: string;
  view?: Company360View;
  loading: boolean;
  onBriefMeeting: BriefMeeting;
}>) {
  // The same rule the figures strip's Next meeting cell reads, so the tab and
  // the strip never name two different meetings.
  const zone = useCompanyZone();
  const canReadActivity = useCan("activity", "read");
  // The account's contacts on the read's first page name the faces on rows.
  const known = useMemo(
    () =>
      new Map(
        (view?.contacts?.data ?? []).map((contact) => [
          contact.contact_id,
          contact.full_name,
        ]),
      ),
    [view],
  );
  return (
    <RecordMeetings
      entity="company"
      recordId={companyId}
      view={view}
      loading={loading}
      startListWhileLoading={loading && canReadActivity}
      next={view && nextMeetingOf(view, zone)}
      onBriefMeeting={onBriefMeeting}
      knownContacts={known}
      name={view?.company.display_name}
    />
  );
}
