// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { DealSay } from "../../components/dealsay";
import { LeadArrival } from "../../components/leadinquiry";
import { LeadSpam } from "../../components/leadspam";
import { TheirMessage } from "../../components/theirmessage";
import {
  WorkDetailDue,
  WorkDetailFold,
  WorkDetailHead,
  WorkDetailVerbs,
} from "../../components/workdetail";
import { AppLink } from "../../design-system/applink";
import { FactLine } from "../../design-system/factline";
import { useT } from "../../i18n";
import {
  isLeadNotice,
  leadAssessment,
  missingAssessment,
} from "../../lib/leadassessment";
import { leadAwaitsReply } from "../../lib/workkind";
import { entryWait, useWorkWords } from "../../lib/workrow";
import { writtenAs } from "./daily.model";
import { HomeDial } from "./home.dial";
import { HomeNumber } from "./home.number";
import { attemptDue, replyTarget } from "./home.panedue";
import type { QueueEntry } from "./home.queue";
import { LeadAction } from "./homeleadaction";
import {
  type HomeLeadRow,
  leadHref,
  leadSourceText,
  leadWords,
} from "./homeleadrow";
import { useHomeLeadScore } from "./homeleadscore";

type LeadEntry = Extract<QueueEntry, { kind: "lead" }>;

/** The lead down to its verbs: who, why now, what they wrote, and the next step. */
export function LeadFocus({
  entry,
  onDial,
}: Readonly<{ entry: LeadEntry; onDial: () => void }>) {
  const t = useT();
  const words = useWorkWords();
  const { lead } = entry;
  const score = useHomeLeadScore(lead, isLeadNotice(lead), "panel");
  const due = entryWait(entry, words) ?? attemptDue(lead, words);
  // A lead nobody assessed yet has no word of its own to show.
  const assessment = missingAssessment(lead)
    ? undefined
    : leadAssessment(lead, t);
  const calls = lead.action.kind === "call";
  const waits = leadAwaitsReply(lead);
  // Without a reading of its own the bubble would only repeat that they wait.
  const lineSaysIt = waits && !lead.assessment_reason?.trim();
  return (
    <>
      <div {...score.focusProps}>
        <WorkDetailHead
          above={
            <>
              {lead.company}
              {assessment && (
                <span className="home-row-state">{assessment.word}</span>
              )}
              {lead.unassigned && (
                <span className="home-row-new">
                  {t("home.lead.unassigned")}
                </span>
              )}
              {lead.new_since_brief && (
                <span className="home-row-new">{t("home.row.new")}</span>
              )}
            </>
          }
          title={<AppLink href={leadHref(lead)}>{lead.name}</AppLink>}
          mark={score.mark}
        />
      </div>
      <DealSay
        words={lineSaysIt ? {} : leadWords(lead, t, words.locale)}
        label={due && <WorkDetailDue due={due} />}
      />
      {waits && <LeadMessage lead={lead} />}
      <WorkDetailVerbs>
        {/* An unassigned lead is kept or handed on first, which LeadAction offers. */}
        <HomeDial
          phone={calls && !lead.unassigned ? lead.channels.phone : undefined}
          label={t("home.action.call", { name: lead.name })}
          record={{ entityType: "lead", entityId: lead.id }}
          onDial={onDial}
          otherwise={
            <>
              <LeadAction row={lead} className="home-main" />
              <LeadSpam id={lead.id} name={lead.name} />
              {calls && <HomeNumber phone={lead.channels.phone} />}
            </>
          }
        />
      </WorkDetailVerbs>
    </>
  );
}

function LeadMessage({ lead }: Readonly<{ lead: HomeLeadRow }>) {
  if (!lead.last_inbound_id) return null;
  return (
    <TheirMessage
      key={lead.last_inbound_id}
      id={lead.last_inbound_id}
      name={writtenAs(lead.name)}
      wrote={
        lead.last_inbound_at
          ? {
              at: lead.last_inbound_at,
              precision: lead.last_inbound_precision ?? "instant",
            }
          : undefined
      }
    />
  );
}

/** Read only once the reader opens it. */
function OlderMessage({ lead }: Readonly<{ lead: HomeLeadRow }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <WorkDetailFold
      summary={t("lead.inquiryMessage")}
      open={open}
      onToggle={setOpen}
    >
      {open && <LeadMessage lead={lead} />}
    </WorkDetailFold>
  );
}

/** Our own dates for a lead who waits: the reply target, and the follow-up with its reason. */
function OwnDeadlines({ lead }: Readonly<{ lead: HomeLeadRow }>) {
  const words = useWorkWords();
  const { t } = words;
  const target = replyTarget(lead, words);
  const due = attemptDue(lead, words);
  const typed = lead.next_attempt?.subject_by_system === false;
  const reason =
    (typed && lead.next_attempt?.subject) || t("home.source.followUp");
  if (!target && !due) return null;
  return (
    <WorkDetailFold>
      <div className="work-detail-captions t-caption">
        {target && <p>{t("home.pane.replyTarget", { time: target })}</p>}
        {due && (
          <p>
            <FactLine facts={[reason, due.text]} />
          </p>
        )}
      </div>
    </WorkDetailFold>
  );
}

/** An older message on request, then how and when the lead arrived. */
export function LeadMore({ entry }: Readonly<{ entry: LeadEntry }>) {
  const t = useT();
  const { lead } = entry;
  const waits = leadAwaitsReply(lead);
  const open = waits && lead.last_inbound_id !== undefined;
  return (
    <>
      {waits && <OwnDeadlines lead={lead} />}
      {!open && lead.last_inbound_id && (
        <OlderMessage key={lead.last_inbound_id} lead={lead} />
      )}
      <p className="work-detail-above t-caption">
        <span>
          {t("home.pane.source", { source: leadSourceText(lead, t) })}
        </span>
        {/* The message above already says when they wrote. */}
        {!open && <LeadArrival lead={lead} />}
      </p>
    </>
  );
}
