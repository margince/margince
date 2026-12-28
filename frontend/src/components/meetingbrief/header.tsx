// The brief's head parts: when the meeting starts, who is in the room, and
// which writer produced the prose.
//
// The start and length come from the brief, which reads them off the meeting
// record. The subject and participants arrive as props from the opening page.

import type { components } from "../../api/schema";
import { AvatarStack } from "../../design-system/avatarstack";
import { activityStartsIn } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { WrittenBy } from "../citations";

type MeetingBrief = components["schemas"]["MeetingBrief"];
type OccurredPrecision = components["schemas"]["OccurredPrecision"];

// What the opening page knows about the room. Every field is optional because
// the three callers hold different amounts of it.
export type MeetingFacts = Readonly<{
  subject?: string | null;
  participants?: readonly { contact_id: string; full_name: string }[];
}>;

// Who the brief is about, for the line under the title.
export type PreparedFor = Readonly<{
  name: string;
  identity: string;
  companyName?: string;
}>;

// The faces for the room: its participants, or the one contact the brief is
// prepared for when the opening page knows no more.
function facesOf(meeting?: MeetingFacts, preparedFor?: PreparedFor) {
  const participants = meeting?.participants ?? [];
  if (participants.length > 0) {
    return participants.map((participant) => ({
      name: participant.full_name,
      identity: participant.contact_id,
    }));
  }
  return preparedFor
    ? [{ name: preparedFor.name, identity: preparedFor.identity }]
    : [];
}

// When it starts, for how long, and how soon, as one quiet line over the title.
export function WhenLine({
  brief,
  formatStart,
}: Readonly<{
  brief: MeetingBrief;
  // `now` is the line's own clock, for dropping a year the reader is in.
  formatStart?: (
    utcIso: string,
    precision: OccurredPrecision,
    now: Date,
  ) => string;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const now = useNow(60_000);
  if (!brief.starts_at) {
    return null;
  }
  const precision = brief.starts_precision ?? "instant";
  const when =
    formatStart?.(brief.starts_at, precision, new Date(now)) ?? brief.starts_at;
  const minutes =
    brief.duration_seconds != null && brief.duration_seconds > 0
      ? Math.round(brief.duration_seconds / 60)
      : undefined;
  // Only a start still ahead counts down; a past one is already in the time.
  const startsIn =
    Date.parse(brief.starts_at) > now
      ? activityStartsIn({ at: brief.starts_at, precision }, now, locale)
      : null;
  return (
    <p className="mb-when">
      <time dateTime={brief.starts_at}>{when}</time>
      {minutes != null && (
        <span>
          {plural("scheduling.minutes", minutes, {
            count: formatNumber(minutes, locale),
          })}
        </span>
      )}
      {startsIn && <span className="mb-soon">{startsIn}</span>}
    </p>
  );
}

// Who is in the room and which writer produced the prose, under the title.
// The title itself is the view's, so the dialog's label stays where it opens.
export function BriefRoom({
  brief,
  meeting,
  preparedFor,
  writing = false,
}: Readonly<{
  brief?: MeetingBrief;
  meeting?: MeetingFacts;
  preparedFor?: PreparedFor;
  writing?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const faces = facesOf(meeting, preparedFor);
  return (
    <>
      {faces.length > 0 && (
        <div className="mb-who">
          <AvatarStack contacts={faces} />
          <span>
            <strong>
              {listFormat(locale, { type: "conjunction" }).format(
                faces.map((face) => face.name),
              )}
            </strong>
            {preparedFor?.companyName && ` · ${preparedFor.companyName}`}
          </span>
        </div>
      )}
      {brief && (
        <div className="mb-head-foot">
          <WrittenBy by={brief.generated_by} />
        </div>
      )}
      {writing && (
        <p className="t-sub" role="status">
          {t("contact.meeting.writing")}
        </p>
      )}
    </>
  );
}
