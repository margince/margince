// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import type { OpenReceipt } from "../../components/citations";
import { useDealSuggestions } from "../../components/dealsuggestions.queries";
import { EntityRef } from "../../components/entityref";
import { MeetingOthers } from "../../components/meetingothers";
import { useViewOnlyShown } from "../../components/viewonly";
import { AiPending } from "../../design-system/aipending";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { CalendarDays } from "../../design-system/icons";
import { QuietVerbs } from "../../design-system/verbvolume";
import { WorkGroup, WorkRow } from "../../design-system/workrow";
import { activityStartReading } from "../../format/activitywhen";
import { formatDateTimeAbbrev, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { type Company360, recordNamesIn } from "../../lib/company360";
import { useViewerZone } from "../../lib/viewerzone";
import { useMeSettled } from "../../lib/writerefusal";
import {
  type AccountScan,
  scanHasSettled,
  scanIsLive,
  useAccountScan,
} from "./accountscan";
import { useAddAsTask, useMayAddTaskTo } from "./addastask";
import {
  SuggestedStep,
  type Suggestion,
  type SuggestionAction,
} from "./company360.suggestions";
import {
  DismissFailed,
  useAddedSetAside,
  useCompanySetAside,
} from "./companysetaside";
import { CompanySuggestions } from "./dealsuggestion.found";
import "./companysuggestedsteps.css";

/**
 * What Margince suggests on this company: its advice, the next meeting to
 * prepare and the deals it found. Null with no suggestion and no read under way.
 */
export function CompanySuggestedSteps({
  companyId,
  view,
  onPrepareMeeting,
  onOpenRecord,
  onOpenReceipt,
  onOpenEmail,
  onPerform,
  onOpenTask,
}: Readonly<{
  companyId: string;
  view: Company360;
  onPrepareMeeting: (activityId: string) => void;
  onOpenRecord: (entityType: string, entityId: string) => void;
  onOpenReceipt: OpenReceipt;
  onOpenEmail: (activityId: string) => void;
  onPerform: (action: SuggestionAction) => void;
  onOpenTask: (taskId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const headingId = useId();
  const adviceWithheld = view.sections_omitted.includes("suggestions");
  const scan = useAccountScan(companyId, !adviceWithheld);
  const deals = useDealSuggestions({ company_id: companyId });
  const notNow = useCompanySetAside(companyId);
  const added = useAddedSetAside(companyId);
  const tasks = useAddAsTask();
  const mayAdd = useMayAddTaskTo(view.company);

  // The scan's list holds the 360's own rows: the server merged, deduplicated
  // and capped the two once.
  const served = adviceWithheld ? [] : (scan?.findings ?? view.suggestions);
  const suggestions = (served ?? []).filter(
    ({ fingerprint }) => !added.isAdded(fingerprint),
  );
  const meeting = view.next_meeting;
  const count =
    suggestions.length + (meeting ? 1 : 0) + (deals.data?.length ?? 0);

  const freshness = adviceWithheld ? undefined : freshnessOf(scan);
  if (
    count === 0 &&
    !scanIsLive(scan) &&
    !adviceWithheld &&
    !freshness?.reason
  ) {
    return null;
  }
  const nameOf = recordNamesIn(view);
  const now = new Date(view.as_of);
  return (
    <section className="co-suggest" aria-labelledby={headingId}>
      <div className="co-suggest-head">
        <Heading size="xsmall" as="h3" id={headingId}>
          {t("co.tasks.suggested")}
        </Heading>
        {count > 0 && (
          <span className="co-suggest-count t-num">
            {formatNumber(count, locale)}
          </span>
        )}
        <ScanCaption scan={scan} />
      </div>
      <ScanPending scan={scan} />
      {(suggestions.length > 0 || meeting) && (
        <WorkGroup>
          {suggestions.map((suggestion) => (
            <SuggestedStep
              key={suggestion.fingerprint}
              suggestion={suggestion}
              now={now}
              nameOf={nameOf}
              onOpenRecord={onOpenRecord}
              onOpenReceipt={onOpenReceipt}
              onOpenEmail={onOpenEmail}
              onPerform={onPerform}
              adding={tasks.isAdding(suggestion.fingerprint)}
              added={added.refusalOf(suggestion.fingerprint) !== null}
              onAddTask={
                mayAdd
                  ? ({ fingerprint }, body) =>
                      tasks.add({
                        itemId: fingerprint,
                        companyId,
                        body,
                        onOpen: onOpenTask,
                        ...added.of(fingerprint),
                      })
                  : undefined
              }
              defer={notNow.deferOf(suggestion.fingerprint)}
            />
          ))}
          {meeting && (
            <MeetingToPrepare
              key="meeting"
              meeting={meeting}
              now={now}
              onPrepare={onPrepareMeeting}
            />
          )}
        </WorkGroup>
      )}
      <CompanySuggestions companyId={companyId} />
      <StepNotes
        view={view}
        suggestions={suggestions}
        freshness={freshness}
        dropped={scan ? scan.findings_dropped : view.suggestions_dropped}
        dismissRefused={firstRefusal(
          suggestions,
          (fingerprint) => notNow.deferOf(fingerprint).failure,
        )}
        addedRefused={firstRefusal(suggestions, added.refusalOf)}
      />
    </section>
  );
}

const firstRefusal = (
  rows: readonly Suggestion[],
  refusalOf: (fingerprint: string) => Error | null,
) => rows.map(({ fingerprint }) => refusalOf(fingerprint)).find(Boolean);

// What the rows are read from. A reader who may not read one is told, because
// a list made without it may be short.
const WITHHELD_SOURCES: ReadonlyArray<{
  section: Company360["sections_omitted"][number];
  label: MessageKey;
}> = [
  { section: "next_meeting", label: "today.source.nextMeeting" },
  { section: "deals", label: "today.source.deals" },
  { section: "activities", label: "today.source.activities" },
  { section: "suggestions", label: "today.source.suggestions" },
];

/** What a settled read says of its rows: why no model wrote them, and their age. */
type Freshness = Readonly<{ reason?: string | null; stale?: boolean }>;

// Before the read settles, its reason is a code for why it waits.
const freshnessOf = (scan: AccountScan | undefined): Freshness | undefined =>
  scan && scanHasSettled(scan)
    ? { reason: scan.degrade_reason, stale: scan.stale }
    : undefined;

// A read with a time to resume at waits; nothing is moving yet.
const isReading = (scan: AccountScan) =>
  scanIsLive(scan) && !(scan.state === "queued" && scan.resumes_at);

function ScanPending({ scan }: Readonly<{ scan?: AccountScan }>) {
  const t = useT();
  if (!scan || !isReading(scan)) return null;
  return (
    <div className="co-suggest-pending">
      <AiPending
        label={t(
          scan.state === "running" ? "today.scan.reading" : "today.scan.queued",
        )}
        lines={2}
      />
    </div>
  );
}

/** What the rows leave out or could not do, under them. */
function StepNotes({
  view,
  suggestions,
  freshness,
  dropped = 0,
  dismissRefused,
  addedRefused,
}: Readonly<{
  view: Company360;
  suggestions: readonly Suggestion[];
  freshness?: Freshness;
  dropped?: number;
  dismissRefused?: Error | null;
  /** The task was made, and its suggestion could not leave. */
  addedRefused?: Error | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const refusal = useUnsaidRefusal(suggestions, view);
  const withheld = WITHHELD_SOURCES.filter(({ section }) =>
    view.sections_omitted.includes(section),
  );
  const adviceWithheld = view.sections_omitted.includes("suggestions");
  return (
    <div className="co-suggest-notes">
      {freshness?.reason && <p>{freshness.reason}</p>}
      {freshness?.stale && <p>{t("today.scan.stale")}</p>}
      {!adviceWithheld && dropped > 0 && (
        <p>{t("co.suggest.more", { count: formatNumber(dropped, locale) })}</p>
      )}
      {refusal && <p>{refusal}</p>}
      {withheld.length > 0 && (
        <p>
          {t("today.withheld", {
            sections: withheld.map(({ label }) => t(label)).join(", "),
          })}
        </p>
      )}
      {dismissRefused && <DismissFailed failure={dismissRefused} />}
      {addedRefused && <DismissFailed failure={addedRefused} taskAdded />}
    </div>
  );
}

function ScanCaption({ scan }: Readonly<{ scan?: AccountScan }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (scan?.state === "queued" && scan.resumes_at) {
    return (
      <span className="co-suggest-read">
        {t("co.suggest.scanAt", {
          when: formatDateTimeAbbrev(scan.resumes_at, locale, zone),
        })}
      </span>
    );
  }
  if (!scanHasSettled(scan) || !scan?.generated_by) return null;
  const { read } = scan;
  const byModel = scan.generated_by === "model";
  // The reason under the rows says already that rules wrote them.
  const toldBelow = scan.state === "degraded" && Boolean(scan.degrade_reason);
  return (
    <span className="co-suggest-read">
      {byModel && <span className="sr-only">{t("co.brief.by.model")}</span>}
      {!byModel && !toldBelow && <span>{t("co.brief.by.deterministic")}</span>}
      {read && (
        <span>
          {t("co.suggest.read", {
            exchanges: plural("today.scan.readExchanges", read.exchanges, {
              count: formatNumber(read.exchanges, locale),
            }),
            deals: plural("today.scan.readDeals", read.deals, {
              count: formatNumber(read.deals, locale),
            }),
            days: formatNumber(read.window_days, locale),
          })}
        </span>
      )}
    </span>
  );
}

function MeetingToPrepare({
  meeting,
  now,
  onPrepare,
}: Readonly<{
  meeting: NonNullable<Company360["next_meeting"]>;
  now: Date;
  onPrepare: (activityId: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const subjectId = useId();
  const { participants } = meeting;
  return (
    <WorkRow
      mark={{ icon: CalendarDays, label: t("timeline.kind.meeting") }}
      title={<span id={subjectId}>{meeting.subject}</span>}
      actions={
        <QuietVerbs>
          <Button
            variant="ai"
            aria-describedby={subjectId}
            onClick={() => onPrepare(meeting.activity_id)}
          >
            {t("today.meeting.prepare")}
          </Button>
        </QuietVerbs>
      }
    >
      <div className="co-suggest-case">
        <span className="t-num">
          {activityStartReading(
            meeting.starts_at,
            meeting.occurred_precision,
            locale,
            zone,
            now,
          )}
        </span>
        <span>
          {participants.map(({ contact_id, display_name }, at) => (
            <span key={contact_id}>
              {at > 0 && ", "}
              <EntityRef kind="contact" id={contact_id} name={display_name} />
            </span>
          ))}
          <MeetingOthers
            others={meeting.other_participants}
            more={meeting.participants_more}
            afterContacts={participants.length > 0}
          />
        </span>
      </div>
    </WorkRow>
  );
}

// Why the rows carry no verb, said once under them. The page's View only chip
// says it for a lapsed license or a read seat; without the chip it is the role.
function useUnsaidRefusal(
  suggestions: readonly Suggestion[],
  view: Company360,
): string | undefined {
  const t = useT();
  const pageSaysIt = useViewOnlyShown("company", view.company);
  // Before /me settles the chip is absent because nothing is known yet.
  const settled = useMeSettled();
  const blocked = suggestions.some(({ action }) => action?.blocked_reason);
  return settled && !pageSaysIt && blocked
    ? t("co.suggest.refused")
    : undefined;
}
