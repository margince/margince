// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whether Margince can move deals out of a stage by itself, why not, and the
// criteria an admin may add to change that.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { Badge, Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { BLOCKED_REASON_LABEL, SUGGESTION_LABEL } from "../../lib/stagemoves";
import { CRITERION_KIND_LABEL } from "./criterionkinds";

type Stage = components["schemas"]["Stage"];
type Suggestion = components["schemas"]["SuggestedExitCriterion"];
type Criterion = components["schemas"]["StageExitCriterion"];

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
    <Badge
      job="status"
      tone={move.ready && move.enabled ? "success" : "warning"}
    >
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
  existing: readonly Criterion[];
  onSaved: () => void;
}>) {
  const t = useT();
  // What the admin opened the review on: a half-saved list changes what the
  // stage suggests, and the dialog must keep offering the rest.
  const [offered, setOffered] = useState<readonly Suggestion[] | null>(null);
  const move = stage.automatic_move;
  if (!move) return null;
  const suggested = move.suggested_criteria ?? [];
  if (move.ready && move.enabled) return null;
  return (
    <>
      <Callout
        tone="warning"
        kind="standing"
        title={t(
          move.ready ? "stage.moves.offTitle" : "stage.moves.blockedTitle",
        )}
        actions={
          canEdit &&
          suggested.length > 0 && (
            <Button onClick={() => setOffered(suggested)}>
              {t("stage.moves.review")}
            </Button>
          )
        }
      >
        {move.blocked_reason && (
          <p>{t(labelFor(BLOCKED_REASON_LABEL, move.blocked_reason))}</p>
        )}
        {!move.enabled && <p>{t("stage.moves.offNote")}</p>}
      </Callout>
      <SuggestedCriteriaModal
        open={offered !== null}
        onClose={() => setOffered(null)}
        stage={stage}
        suggested={offered ?? []}
        existing={existing}
        onSaved={onSaved}
      />
    </>
  );
}

// A suggestion still to be required, and the optional criterion of its kind
// that only needs to become required.
type Step = Readonly<{ suggestion: Suggestion; optional?: Criterion }>;

// Matched by kind and not by label, which differs with the reader's language.
function stepsLeft(
  suggested: readonly Suggestion[],
  existing: readonly Criterion[],
): Step[] {
  // A suggestion this build cannot name is left out: saving it would store
  // the placeholder as the criterion's label.
  const known = suggested.filter((s) =>
    Object.hasOwn(SUGGESTION_LABEL, s.code),
  );
  return known.flatMap((suggestion) => {
    const same = existing.filter((c) => c.kind === suggestion.kind);
    return same.some((c) => c.required)
      ? []
      : [{ suggestion, optional: same[0] }];
  });
}

type Draft = Readonly<{
  stageId: string;
  steps: readonly (Step & Readonly<{ label: string }>)[];
  holdLabel: string;
}>;

// The first required criterion already lets the stage move deals. A required
// one that no activity settles holds it until every confirmed one is saved,
// so a failure half way leaves the stage blocked.
async function saveRequired(
  { stageId, steps, holdLabel }: Draft,
  held: Criterion | null,
  setHeld: (held: Criterion | null) => void,
) {
  const path = { id: stageId };
  let hold = held;
  if (!hold && steps.length > 1) {
    hold = unwrap(
      await api.POST("/stages/{id}/exit-criteria", {
        params: { path },
        body: { label: holdLabel, kind: "role_identified", required: true },
      }),
    );
    setHeld(hold);
  }
  for (const { suggestion, optional, label } of steps) {
    if (optional) {
      unwrap(
        await api.PATCH("/stages/{id}/exit-criteria/{criterion_id}", {
          params: {
            path: { ...path, criterion_id: optional.id },
            ...ifMatch(requireVersion(optional.version)),
          },
          body: { required: true },
        }),
      );
    } else {
      unwrap(
        await api.POST("/stages/{id}/exit-criteria", {
          params: { path },
          body: { label, kind: suggestion.kind, required: true },
        }),
      );
    }
  }
  if (hold) {
    unwrap(
      await api.DELETE("/stages/{id}/exit-criteria/{criterion_id}", {
        params: {
          path: { ...path, criterion_id: hold.id },
          ...ifMatch(requireVersion(hold.version)),
        },
      }),
    );
    setHeld(null);
  }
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
  existing: readonly Criterion[];
  onSaved: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const [held, setHeld] = useState<Criterion | null>(null);
  const steps = stepsLeft(suggested, existing);
  const mutation = useMutation({
    mutationFn: (draft: Draft) => saveRequired(draft, held, setHeld),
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
        setHeld(null);
        onClose();
      }}
      title={t("stage.moves.reviewTitle", { name: stage.name })}
      confirmLabel={t("stage.moves.save")}
      confirmReason={
        steps.length === 0 && !held ? t("stage.moves.allRequired") : undefined
      }
      onConfirm={() =>
        mutation.mutate({
          stageId: stage.id,
          steps: steps.map((step) => ({
            ...step,
            label: t(labelFor(SUGGESTION_LABEL, step.suggestion.code)),
          })),
          holdLabel: t("stage.moves.holdLabel"),
        })
      }
      pending={mutation.isPending}
      error={mutation.isError ? problemMessageOf(mutation.error, t) : null}
    >
      <ul>
        {steps.map(({ suggestion, optional }) => (
          <li key={suggestion.code}>
            {optional
              ? t("stage.moves.makeRequired", { name: optional.label })
              : t(labelFor(SUGGESTION_LABEL, suggestion.code))}{" "}
            ({t(labelFor(CRITERION_KIND_LABEL, suggestion.kind))})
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
