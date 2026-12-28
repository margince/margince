// The eight brief sections, arranged by what a reader does with them. Three
// get their own shape. The header is one glance line, and the goal is the
// headline when no plan names an objective. The company background collapses.
//
// A section the server did not send renders nothing at all: absent means the
// section had nothing to say, and a heading over an empty space tells a reader
// to look for something that is not there.

import type { components } from "../../api/schema";
import { Disclosure } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { SurfaceState } from "../../design-system/surfacestate";
import { useT } from "../../i18n";
import { SentenceList } from "../citations";
import { PlainFacts } from "./plainfacts";

type MeetingBrief = components["schemas"]["MeetingBrief"];
type BriefSection = components["schemas"]["MeetingBriefSection"];
type SectionKind = BriefSection["kind"];

// The order a reader reads them in, which is not the order they arrive in.
// `goal`, `company_context` and `header` are drawn elsewhere, so they are absent.
const BODY_ORDER: SectionKind[] = [
  "what_changed",
  "commitments",
  "deal_state",
  "talking_points",
  "attendees",
];

type OpenRecord = (entityType: string, entityId: string) => void;

// Opens a cited message in the host's own email drawer. Threaded beside
// onOpenRecord for the same reason: the brief cites the conversations it was
// written from, and a citation that names a message should open it.
type OpenEmail = (activityId: string) => void;

export function sectionOf(
  brief: MeetingBrief,
  kind: SectionKind,
): BriefSection | undefined {
  return brief.sections.find((section) => section.kind === kind);
}

// The meeting itself, in one line under what they want. No sources: the line
// restates the meeting the drawer is open on.
export function GlanceLine({ brief }: Readonly<{ brief: MeetingBrief }>) {
  const header = sectionOf(brief, "header");
  if (!header) {
    return null;
  }
  return <PlainFacts sentences={header.sentences} citations="none" />;
}

// Everything between the plan and the background, as label and prose rows
// divided by hairlines: one surface, so the plan above stays the one lead.
export function ContextRows({
  brief,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  brief: MeetingBrief;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  const present = BODY_ORDER.flatMap((kind) => {
    const section = sectionOf(brief, kind);
    return section ? [section] : [];
  });
  if (present.length === 0) {
    return null;
  }
  return (
    <section className="mb-rows">
      {present.map((section) => (
        <div key={section.kind} className="mb-row">
          <Heading size="xsmall" as="h3" className="mb-row-label">
            {t(`contact.meeting.${section.kind}`)}
          </Heading>
          {section.kind === "talking_points" ? (
            <SentenceList
              quiet
              kind="suggestion"
              natures={false}
              sourcesOnce
              sentences={section.sentences}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
          ) : (
            <PlainFacts
              sentences={section.sentences}
              onOpenRecord={onOpenRecord}
              onOpenEmail={onOpenEmail}
            />
          )}
        </div>
      ))}
    </section>
  );
}

// Background and what was withheld, behind one disclosure.
//
// Withheld sources are IN here rather than beside the prose because they are
// the same kind of thing: what this reader is not seeing. They are never
// silent — a brief that cannot see the Deal Room reads exactly like a brief
// about a deal whose buyer has done nothing, and a reader would walk in
// believing it.
export function Background({
  brief,
  onOpenRecord,
  onOpenEmail,
}: Readonly<{
  brief: MeetingBrief;
  onOpenRecord: OpenRecord;
  onOpenEmail?: OpenEmail;
}>) {
  const t = useT();
  const context = sectionOf(brief, "company_context");
  const omitted = brief.omitted ?? [];
  if (!context && omitted.length === 0) {
    return null;
  }
  return (
    <Disclosure summary={t("contact.meeting.background")}>
      <div className="form-stack mb-background">
        {context && (
          <PlainFacts
            sentences={context.sentences}
            onOpenRecord={onOpenRecord}
            onOpenEmail={onOpenEmail}
          />
        )}
        {omitted.map((omission) => (
          <SurfaceState
            loadingLabel={t("contact.meeting.omittedSource")}
            key={omission.source}
            state="withheld"
            labelLevel="h4"
            label={t("contact.meeting.omittedSource")}
            emptyLabel={t("contact.meeting.empty")}
            detail={{ withheldReason: omission.reason }}
          >
            {null}
          </SurfaceState>
        ))}
      </div>
    </Disclosure>
  );
}
