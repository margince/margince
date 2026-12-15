// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useRef } from "react";
import type { QueueTool } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { firstName } from "../../lib/homedealrow";
import { useViewerZone } from "../../lib/viewerzone";
import { RecordFocusSlot, recordLabel } from "./home.detail";
import { HomeDial } from "./home.dial";
import { HomeNumber } from "./home.number";
import type { QueueEntry } from "./home.queue";
import { LeadAction, useLeadReply } from "./homeleadaction";
import {
  leadDueText,
  leadHref,
  leadSentence,
  leadSourceText,
  replyOverdue,
} from "./homeleadrow";
import { LeadScoreMark } from "./leadscoremark";

export function LeadFocus({
  entry,
  onDial,
  tool,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "lead" }>;
  onDial: () => void;
  tool?: QueueTool;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const { lead } = entry;
  const due = leadDueText(lead, { t, locale, zone, now });
  const calls = lead.action.kind === "call";
  useAskedReply(
    tool === "write" && lead.action.kind === "email" && !lead.unassigned,
    lead.id,
  );
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          {lead.company}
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
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          {lead.name}
        </Heading>
        <LeadScoreMark score={lead.score} />
      </div>
      <p className="home-focus-say">{leadSentence(lead, t)}</p>
      <p className="home-focus-source t-caption">
        <AppLink href={leadHref(lead)}>{leadSourceText(lead, t)}</AppLink>
      </p>
      <div className="home-focus-go">
        {/* An unassigned lead is taken first, which LeadAction does. */}
        <HomeDial
          phone={calls && !lead.unassigned ? lead.channels.phone : undefined}
          label={t("home.action.call", { name: firstName(lead.name) })}
          record={{ entityType: "lead", entityId: lead.id }}
          onDial={onDial}
          otherwise={
            <>
              <LeadAction row={lead} className="home-main" />
              {calls && <HomeNumber phone={lead.channels.phone} />}
            </>
          }
        />
      </div>
      <RecordFocusSlot
        kind="lead"
        id={lead.id}
        label={recordLabel(lead.company, lead.name)}
      />
    </>
  );
}

function useAskedReply(asked: boolean, id: string) {
  const reply = useLeadReply(id);
  const replied = useRef<string | null>(null);
  useEffect(() => {
    if (!asked || replied.current === id) return;
    replied.current = id;
    reply();
  }, [asked, id, reply]);
}
