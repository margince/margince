// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import { ifMatch, requireVersion } from "../../api/version";
import {
  PHASE_LABEL,
  PROJECT_PHASES,
  type ProjectPhase,
} from "../../components/projectform";
import { Field, Textarea } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useFieldFaults } from "../../design-system/savepage";
import { StageLadder, type StageStep } from "../../design-system/stageladder";
import { useLocale, useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { blankRequired, problemMessageOf, unwrap } from "../../lib/problem";
import { project360Key } from "./project360.key";

// The project's phase: where it is, and the one dialog that moves it.
//
// Movement goes both ways — a closed project is reopened into delivery by
// the same verb — and every move lands a phase-history row, so the dialog
// always offers a reason. Closing REQUIRES one (the server refuses a close
// without it, 422 closed_reason_required), and Confirm says the reason is
// missing before the server has to.

/**
 * PhaseStepper draws the four phases in order on the design system's
 * `StageLadder`. The current one is a fact and stays a marker; every other one
 * is the move to it. Closed is a way out rather than one more rung. `bars` is
 * the shape in the phase chip's panel, where each phase carries its time.
 */
export function PhaseStepper({
  phase,
  refusedReasonId,
  pending,
  onMove,
  variant,
  subs,
}: Readonly<{
  phase: ProjectPhase;
  // The id of the page's sentence saying why no move is offered — an
  // archived project. Every step points at that one element.
  refusedReasonId?: string;
  pending: boolean;
  // Absent for a reader who may not move the project: each phase is its name.
  onMove?: (to: ProjectPhase) => void;
  variant?: "chevrons" | "bars";
  subs?: Readonly<Partial<Record<ProjectPhase, ReactNode>>>;
}>) {
  const t = useT();
  const here = PROJECT_PHASES.indexOf(phase);
  return (
    <StageLadder
      label={t("project.phaseLabel")}
      variant={variant}
      steps={PROJECT_PHASES.map((step, rung) => ({
        key: step,
        ...stepWords(step, phase, t),
        done: rung < here,
        current: step === phase,
        terminal: step === "closed",
        disabled: pending,
        reasonId: refusedReasonId,
        testId: `project-step-${step}`,
        sub: subs?.[step],
        onPick: onMove && (() => onMove(step)),
      }))}
    />
  );
}

// Closed is a way out, so its step reads as the verb until the project is
// closed. A phase name there reads as the project's status.
function stepWords(
  step: ProjectPhase,
  phase: ProjectPhase,
  t: ReturnType<typeof useT>,
): Pick<StageStep, "label" | "actionLabel"> {
  if (step === "closed" && phase !== "closed") {
    return { label: t("project.advance.close") };
  }
  const label = t(labelFor(PHASE_LABEL, step));
  // The name holds the phase it shows, so voice control can say it.
  return { label, actionLabel: t("project.advance.title", { phase: label }) };
}

export type PhaseMove = Readonly<{
  projectId: string;
  // The version the page drew the project from: the move names the row as
  // the reader saw it, so a change made elsewhere meanwhile fails loud.
  version: number | undefined;
  to: ProjectPhase;
  reason: string;
}>;

/** The one write that moves a phase, and the cache it refreshes after. */
export function useAdvanceProject(onDone: () => void) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (move: PhaseMove) => {
      return unwrap(
        await api.POST("/projects/{id}/advance", {
          params: {
            path: { id: move.projectId },
            ...ifMatch(requireVersion(move.version)),
          },
          body: { to_phase: move.to, reason: move.reason || null },
        }),
      );
    },
    // The dialog stays pending, Move disabled, until the page is read again.
    // The answer goes into the page first, so the phase bar is right at once.
    onSuccess: async (project, move) => {
      queryClient.setQueryData(project360Key(move.projectId), (view) =>
        view ? { ...view, project } : view,
      );
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ["project", move.projectId],
        }),
        queryClient.invalidateQueries({ queryKey: ["projects"] }),
      ]);
      onDone();
    },
  });
}

/**
 * AdvanceProjectModal asks the one question every move has — why — and
 * refuses to close a project without an answer.
 */
export function AdvanceProjectModal({
  projectId,
  version,
  to,
  onClose,
}: Readonly<{
  projectId: string;
  version: number | undefined;
  // The phase being moved to, or null while no move is pending.
  to: ProjectPhase | null;
  onClose: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [reason, setReason] = useState("");
  const [openFor, setOpenFor] = useState<ProjectPhase | null>(null);
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  // A fresh dialog per move: a reason typed for one close must not be offered
  // for the next reopen. Reset during render on the transition, the way the
  // create dialog seeds its defaults.
  if (to !== openFor) {
    setOpenFor(to);
    setReason("");
    faults.show(new Map());
  }
  const advance = useAdvanceProject(onClose);
  const closing = to === "closed";
  const reasonLabel = t("project.advance.reason");
  return (
    <ConfirmModal
      open={to !== null}
      onClose={onClose}
      title={
        closing
          ? t("project.advance.close")
          : to
            ? t("project.advance.title", {
                phase: t(labelFor(PHASE_LABEL, to)),
              })
            : ""
      }
      confirmLabel={
        closing ? t("project.advance.close") : t("project.advance.confirm")
      }
      confirmVariant={closing ? "danger" : "primary"}
      bodyRef={faultsRoot}
      pending={advance.isPending}
      error={advance.isError ? problemMessageOf(advance.error, t) : null}
      onConfirm={() => {
        const blank = closing
          ? blankRequired(locale, { reason: [reasonLabel, reason] })
          : new Map<string, string>();
        if (to && !faults.show(blank)) {
          advance.mutate({ projectId, version, to, reason: reason.trim() });
        }
      }}
    >
      <p>
        {closing ? t("project.advance.closeBody") : t("project.advance.body")}
      </p>
      <Field
        label={reasonLabel}
        required={closing}
        hint={closing ? t("project.advance.reasonRequired") : undefined}
        error={faults.of("reason")}
      >
        {(control) => (
          <Textarea
            {...control}
            data-testid="project-advance-reason"
            value={reason}
            onChange={(event) => {
              setReason(event.target.value);
              faults.edited("reason");
            }}
          />
        )}
      </Field>
    </ConfirmModal>
  );
}
