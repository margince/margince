// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { StageChip } from "../../components/stagechip";
import { leadStatusLabel } from "../../format/leadstatus";
import { useLocale, useT } from "../../i18n";
import { nonBuyer } from "../../lib/leadassessment";
import { useViewerZone } from "../../lib/viewerzone";
import { useLeadStatusChanges } from "./leadhistory";
import type { Lead, LeadWriter } from "./leads";
import { LeadStepper } from "./leads.stepper";
import { ladderDates } from "./leadstandingparts";

/**
 * The lead's status in its header, opening its ladder: the day it entered
 * each rung and the move to another by hand. Qualify and Disqualify open
 * their own dialogs once the panel is put away.
 */
export function LeadStageChip({
  lead,
  writer,
  terminalReasonId,
  asOf,
  onQualify,
  onDisqualify,
}: Readonly<{
  lead: Lead;
  writer: LeadWriter;
  // The page's one sentence on why the lead takes no step.
  terminalReasonId: string;
  asOf: string;
  onQualify: () => void;
  onDisqualify: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const changes = useLeadStatusChanges(lead);
  const status = t(leadStatusLabel(lead.status));
  const stage =
    nonBuyer(lead) || lead.assessment_status === "dormant"
      ? t("lead.recordStage", { status })
      : status;
  return (
    <StageChip name={t("lead.ladder")} word={stage}>
      {(close) => (
        <LeadStepper
          lead={lead}
          variant="bars"
          dates={ladderDates(lead, changes, {
            t,
            locale,
            zone,
            record: zone,
            asOf,
          })}
          pending={writer.patch.isPending}
          reasonId={writer.readOnly ? terminalReasonId : undefined}
          onStep={(status) => {
            // One write at a time: a status sent while another save is in
            // flight races it for If-Match.
            if (!writer.patch.isPending && !writer.readOnly) {
              writer.save({ status });
            }
          }}
          onQualify={() => {
            close();
            onQualify();
          }}
          onDisqualify={() => {
            close();
            onDisqualify();
          }}
        />
      )}
    </StageChip>
  );
}
