// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { useDeal } from "../../lib/dealread";
import { usePipeline } from "../../lib/deals.queries";
import { inPositionOrder } from "../../lib/pipelines.queries";
import {
  type AdvanceInput,
  advanceErrorBehind,
  ConfirmAdvanceModal,
  type PendingAdvance,
} from "./deal360/confirmadvance";
import { useAdvanceDeal } from "./dealadvance";
import type { Stage } from "./deals";

// What a decision on an open deal does to the deal itself. Both moves are the
// deal page's own advance, so the audit trail, history and Undo are the same.
export function DealDecisionActions({
  dealId,
  canReturn,
  onDone,
}: Readonly<{ dealId: string; canReturn: boolean; onDone: () => void }>) {
  const t = useT();
  const client = useQueryClient();
  const deal = useDeal(dealId).data;
  const pipeline = usePipeline(deal?.pipeline_id);
  const advance = useAdvanceDeal();
  const [pending, setPending] = useState<PendingAdvance | null>(null);
  if (!deal?.writable || deal.status !== "open" || deal.archived_at) {
    return null;
  }
  const stages = inPositionOrder(pipeline.data?.stages ?? []);
  const first = stages.find((stage) => stage.semantic === "open");
  const lost = stages.find((stage) => stage.semantic === "lost");
  const back = canReturn && first?.id !== deal.stage_id ? first : undefined;

  const move = async (input: AdvanceInput) => {
    const saved = await advance.mutateAsync({
      ...input,
      fromStage: stages.find((stage) => stage.id === deal.stage_id),
    });
    await client.invalidateQueries({ queryKey: ["input-checks"] });
    await client.invalidateQueries({ queryKey: ["forecast-assurance"] });
    onDone();
    return saved;
  };
  const ask = (toStage: Stage) =>
    setPending({ dealId, version: deal.version, toStage });

  return (
    <>
      <div className="actions">
        {back && (
          <Button
            disabled={advance.isPending}
            onClick={() => {
              if (back.asks_for_billing) {
                ask(back);
                return;
              }
              // The refusal is drawn below from the mutation's own error.
              move({
                dealId,
                version: deal.version,
                toStage: back,
              }).catch(() => undefined);
            }}
          >
            {t("review.decision.moveBack", { stage: back.name })}
          </Button>
        )}
        {lost && (
          <Button disabled={advance.isPending} onClick={() => ask(lost)}>
            {t("deal.card.markLost")}
          </Button>
        )}
      </div>
      <ErrorLine error={advanceErrorBehind(advance.error, pending !== null)} />
      <ConfirmAdvanceModal
        pending={pending}
        onClose={() => setPending(null)}
        onConfirm={move}
      />
    </>
  );
}
