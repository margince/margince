// The brief's header band: which meeting, prepared for whom, and by which
// writer.
//
// The start and length come from the brief, which reads them off the meeting
// record. The subject and participants arrive as props from the opening page.

import type { components } from "../../../api/schema";
import { Avatar } from "../../../design-system/atoms";
import { formatNumber } from "../../../format/format";
import { useLocale, usePlural, useT } from "../../../i18n";
import { WrittenBy } from "../../records/record360";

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

export function BriefHeader({
  brief,
  meeting,
  preparedFor,
  formatStart,
  writing = false,
}: Readonly<{
  brief?: MeetingBrief;
  meeting?: MeetingFacts;
  preparedFor?: PreparedFor;
  formatStart?: (utcIso: string, precision: OccurredPrecision) => string;
  writing?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const minutes =
    brief?.duration_seconds != null && brief.duration_seconds > 0
      ? Math.round(brief.duration_seconds / 60)
      : undefined;
  const when = brief?.starts_at
    ? (formatStart?.(brief.starts_at, brief.starts_precision ?? "instant") ??
      brief.starts_at)
    : undefined;
  return (
    <>
      {preparedFor && (
        <p className="mb-prepared-for t-sub">
          {preparedFor.companyName
            ? t("contact.meeting.preparedForAt", {
                name: preparedFor.name,
                company: preparedFor.companyName,
              })
            : t("contact.meeting.preparedFor", { name: preparedFor.name })}
        </p>
      )}
      {meeting?.subject && (
        <div className="mb-meeting-line">
          {preparedFor && (
            <Avatar
              name={preparedFor.name}
              identity={preparedFor.identity}
              size="md"
            />
          )}
          <div className="mb-meeting-text">
            <strong>{meeting.subject}</strong>
          </div>
        </div>
      )}
      {when && (
        <p className="t-sub">
          <time dateTime={brief?.starts_at}>{when}</time>
          {minutes != null && (
            <span>
              {" · "}
              {plural("scheduling.minutes", minutes, {
                count: formatNumber(minutes, locale),
              })}
            </span>
          )}
        </p>
      )}
      {brief && (
        <div className="mb-badges">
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
