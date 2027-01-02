// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whether Margince can move deals out of a stage by itself, why not, and the
// criteria an admin may add to change that.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";
import {
  BLOCKED_REASON_LABEL,
  SUGGESTION_LABEL,
} from "../../lib/stagemoves";
import { CRITERION_KIND_LABEL } from "./criterionkinds";

type Stage = components["schemas"]["Stage"];
type Suggestion = components["schemas"]["SuggestedExitCriterion"];

/** The stage table's one-word standing of a stage for automatic moves. */
export function StageMoveBadge({ stage }: Readonly<{ stage: Stage }>) {
  const t = useT();
  const move = stage.automatic_move;
  if (!move) return null;
  const label: MessageKey = !move.ready
    ? "stage.moves.blocked"
    : move.enabled
      ? "stage.moves.ready"
      : "stage.moves.off";
  return (
    <Badge tone={move.ready && move.enabled ? "success" : "warning"}>
      {t(label)}
    </Badge>
  );
}

/** Why a stage is not moved by itself, and what an admin can do about it. */
export function StageMoveNotice({
  stage,
  canEdit,
  existing,
  onSaved,
}: Readonly<{
  stage: Stage;
  canEdit: boolean;
  // The labels the stage already asks for, so a repeat save adds no twin.
  existing: readonly string[];
  onSaved: () => void;
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const move = stage.automatic_move;
  if (!move) return null;
  const suggested = move.suggested_criteria ?? [];
  if (move.ready && move.enabled) return null;
  return (
    <>
      <Callout
        tone="warning"
        kind="standing"
        title={t(move.ready ? "stage.moves.offTitle" : "stage.moves.blockedTitle")}
        actions={
          canEdit &&
          suggested.length > 0 && (
            <Button onClick={() => setOpen(true)}>
              {t("stage.moves.review")}
            </Button>
          )
        }
      >
        {move.blocked_reason && (
          <p>{t(BLOCKED_REASON_LABEL[move.blocked_reason])}</p>
        )}
        {!move.enabled && <p>{t("stage.moves.offNote")}</p>}
      </Callout>
      <SuggestedCriteriaModal
        open={open}
        onClose={() => setOpen(false)}
        stage={stage}
        suggested={suggested}
        existing={existing}
        onSaved={onSaved}
      />
    </>
  );
}

function SuggestedCriteriaModal({
  open,
  onClose,
  stage,
  suggested,
  existing,
  onSaved,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  stage: Stage;
  suggested: readonly Suggestion[];
  existing: readonly string[];
  onSaved: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const missing = suggested.filter(
    (s) => !existing.includes(t(SUGGESTION_LABEL[s.code])),
  );
  const mutation = useMutation({
    mutationFn: async (
      draft: Readonly<{
        stageId: string;
        criteria: readonly { label: string; kind: Suggestion["kind"] }[];
      }>,
    ) => {
      for (const criterion of draft.criteria) {
        unwrap(
          await api.POST("/stages/{id}/exit-criteria", {
            params: { path: { id: draft.stageId } },
            body: { ...criterion, required: true },
          }),
        );
      }
    },
    onSuccess: onClose,
    // A save that failed half way still added what came before it.
    onSettled: () => {
      onSaved();
      queryClient.invalidateQueries({ queryKey: ["pipelines"] });
    },
  });
  const deals = stage.deal_count;
  return (
    <ConfirmModal
      open={open}
      onClose={() => {
        mutation.reset();
        onClose();
      }}
      title={t("stage.moves.reviewTitle", { name: stage.name })}
      confirmLabel={t("stage.moves.save")}
      confirmDisabled={missing.length === 0}
      onConfirm={() =>
        mutation.mutate({
          stageId: stage.id,
          criteria: missing.map((s) => ({
            label: t(SUGGESTION_LABEL[s.code]),
            kind: s.kind,
          })),
        })
      }
      pending={mutation.isPending}
      error={mutation.isError ? problemMessageOf(mutation.error, t) : null}
    >
      <ul>
        {missing.map((s) => (
          <li key={s.code}>
            {t(SUGGESTION_LABEL[s.code])} (
            {t(CRITERION_KIND_LABEL[s.kind])})
          </li>
        ))}
      </ul>
      {deals !== undefined && (
        <p>
          {plural("stage.moves.impact", deals, {
            count: formatNumber(deals, locale),
          })}
        </p>
      )}
      <p>{t("stage.moves.noMoveNow")}</p>
    </ConfirmModal>
  );
}
