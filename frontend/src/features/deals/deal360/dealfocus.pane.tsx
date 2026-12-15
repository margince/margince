// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { useLatestInboundRead } from "../../../components/latestinbound";
import { ErrorLine } from "../../../design-system/errorline";
import { FocusCardSkeleton } from "../../../design-system/focuscard";
import { useRecordTimeline } from "../../../design-system/recordtimeline";
import { useT } from "../../../i18n";
import { useDeal } from "../../../lib/dealread";
import { usePipeline } from "../../../lib/deals.queries";
import { inPositionOrder } from "../../../lib/pipelines.queries";
import { useDealCoverage } from "../../../lib/usedealcoverage";
import { DealStatusCardPanel, unreadHead } from "../dealstatus";
import { useDealStatusCard } from "../dealstatus.queries";
import { DealFocusCard } from "./dealfocus";
import type { DealStandingInputs } from "./dealstanding";

/** The deal's Focus card as its Overview draws it, without a verb.
 *  It reads under the deal page's keys, so the two share one answer. */
export function DealFocusPane({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const [asOf] = useState(() => new Date().toISOString());
  const dealQuery = useDeal(id);
  const stages = usePipeline(dealQuery.data?.pipeline_id).data?.stages;
  // The server answers neither the status nor the coverage of an archived deal.
  const live = dealQuery.isSuccess && !dealQuery.data.archived_at;
  const status = useDealStatusCard(id, live);
  const coverage = useDealCoverage(id, live);
  const lastInbound = useLatestInboundRead("deal", id).data?.last_inbound;
  const thread = useRecordTimeline("deal", id);
  if (dealQuery.isError) return <ErrorLine error={dealQuery.error} standing />;
  const deal = dealQuery.data;
  if (!deal) return <FocusCardSkeleton />;
  const inputs: DealStandingInputs = {
    deal,
    stages: inPositionOrder(stages ?? []),
    asOf,
    activities: thread.activities,
    lastInbound,
    history: thread,
    offers: undefined,
    coverage,
    card: status.data,
    ladder: {
      advancing: false,
      advanceRefused: true,
      onAdvance: () => undefined,
    },
  };
  if (deal.archived_at) {
    return (
      <DealFocusCard
        head={unreadHead(deal, t)}
        move={{ about: [] }}
        inputs={inputs}
        readOnly
        verbs={false}
      />
    );
  }
  return (
    <DealStatusCardPanel
      deal={deal}
      renderFocus={(head, move) => (
        <DealFocusCard head={head} move={move} inputs={inputs} verbs={false} />
      )}
    />
  );
}
