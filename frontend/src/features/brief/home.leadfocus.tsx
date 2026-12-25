// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSay } from "../../components/dealsay";
import { LeadArrival, LeadInquiry } from "../../components/leadinquiry";
import { LeadSpam } from "../../components/leadspam";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { isLeadNotice, leadAssessment } from "../../lib/leadassessment";
import { useViewerZone } from "../../lib/viewerzone";
import { HomeDial } from "./home.dial";
import { HomeNumber } from "./home.number";
import type { QueueEntry } from "./home.queue";
import { LeadAction } from "./homeleadaction";
import {
  leadDueText,
  leadHref,
  leadSourceText,
  leadWords,
  replyOverdue,
} from "./homeleadrow";
import { useHomeLeadScore } from "./homeleadscore";

/** The lead in the panel: what it asked for, and its call or its next step. */
export function LeadFocus({
  entry,
  onDial,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "lead" }>;
  onDial: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const { lead } = entry;
  const score = useHomeLeadScore(lead, isLeadNotice(lead), "panel");
  const due = leadDueText(lead, { t, locale, zone, now });
  const assessment = leadAssessment(lead, t);
  const calls = lead.action.kind === "call";
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          {lead.company}
          {assessment && (
            <span className="home-row-state">{assessment.word}</span>
          )}
          {lead.unassigned && (
            <span className="home-row-new">{t("home.lead.unassigned")}</span>
          )}
          {lead.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
        </span>
        {due && (
          <span data-urgent={replyOverdue(lead, now) ? "" : undefined}>
            {due}
          </span>
        )}
      </div>
      <DealSay
        words={leadWords(lead, t)}
        label={
          <>
            <div className="home-focus-title" {...score.focusProps}>
              <Heading size="large" as="h2" tabIndex={-1}>
                {lead.name}
              </Heading>
              {score.mark}
            </div>
            <LeadArrival lead={lead} />
          </>
        }
      />
      {lead.last_inbound_id && (
        <LeadInquiry key={lead.last_inbound_id} id={lead.last_inbound_id} />
      )}
      <p className="home-focus-source t-caption">
        <AppLink href={leadHref(lead)}>{leadSourceText(lead, t)}</AppLink>
      </p>
      <div className="home-focus-go">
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
      </div>
    </>
  );
}
