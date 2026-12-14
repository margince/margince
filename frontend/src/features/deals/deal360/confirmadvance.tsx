import { type FormEvent, useState } from "react";
import type { components } from "../../../api/schema";
import { Button, Field, Textarea } from "../../../design-system/atoms";
import { ConfirmModal } from "../../../design-system/confirmmodal";
import { Select } from "../../../design-system/select";
import { PHASE_LABEL } from "../../../format/projectphase";
import { useT } from "../../../i18n";
import { useAgentTierMap, verbTier } from "../../../lib/autonomy";
import { labelFor, valueFor } from "../../../lib/labelfor";
import {
  choosableLossReasons,
  useLossReasons,
} from "../../../lib/lossreasons.queries";
import { problemFieldErrorsOf } from "../../../lib/problem";
import {
  WON_REASON_LABELS,
  WON_REASONS,
  type WonReason,
} from "../../../lib/winreason";
import { LostReasonFields } from "../lostreasonfields";
import { closeReason, isSavedDeal } from "./closereviewoffer";
import { CloseTasksQuestion, useCloseTasks } from "./closetasks";
import { useWinBilling } from "./winbilling";
import {
  useWinQuestion,
  WIN_GAP_COPY,
  type WinGap,
  winGapOf,
} from "./winevidence";
import { MOVED_INTO_BY_A_WIN, useProjectMovedByWin } from "./winmovesproject";
import "./deal360.css";

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];

// Narrows the Select's plain string back to the vocabulary. The control is
// built from WON_REASONS, so this never rejects in practice — but a cast would
// make that an assumption instead of a check, and the value goes on to be
// stored as an assertion about how a deal closed.
function asWonReason(value: string): WonReason | "" {
  const known = WON_REASONS.find((reason) => reason === value);
  return known ?? "";
}

/**
 * Whether a detail carries any visible character, matching the rule the server
 * applies (`saysSomething` in win_evidence.go).
 *
 * `trim()` alone is not the same test. A zero-width space is not whitespace to
 * either language, so a detail of "​" would pass a trim check here, enable
 * Confirm, and then be refused by the server — the reader having explained
 * precisely nothing, which is the state the vocabulary exists to prevent.
 */
function saysSomething(text: string): boolean {
  return /\P{White_Space}/u.test(text.replace(/\p{Cf}/gu, ""));
}

// The one member that explains nothing on its own, so the server demands a
// detail after it (`WonReasonDetailRequiredError`).
const WON_REASON_NEEDING_DETAIL: WonReason = "other";

// The server's refusal when a win names neither a contract nor a reason. The
// dialog keys on THIS rather than on the 422 status: an advance can be refused
// for reasons that have nothing to do with evidence, and asking "how was it
// won?" after a version conflict would be nonsense.
const WIN_EVIDENCE_REQUIRED = "win_evidence_required";

export type PendingAdvance = {
  dealId: string;
  // Carried through the confirm rather than looked up when it closes: the write
  // pins the deal as it stood on the board the reader dropped it on, so a stage
  // change made while the dialog was open fails loud instead of being erased.
  version: number | undefined;
  toStage: Stage;
};

export type AdvanceInput = {
  workStartsOn?: string;
  billingMonths?: number;
  billingModel?: "one_time" | "recurring";
  confirmedBillingTotalMinor?: number;
  dealId: string;
  version: number | undefined;
  toStage: Stage;
  // The deal is won or lost and this move takes it back to an open stage.
  reopens?: boolean;
  // The stage the deal leaves, so a move between open stages can be undone.
  fromStage?: Stage;
  lostReason?: string;
  // The reason a loss counts under, from the administered list. The note in
  // lostReason explains it.
  lostReasonCode?: string;
  // Why this win has no signed contract behind it. Absent on the ordinary win,
  // where the contract IS the answer — the server distinguishes the two, and
  // that distinction is what makes "how many won deals have no paper" a
  // question reports can answer.
  wonWithoutContractReason?: WonReason;
  wonWithoutContractDetail?: string;
};

/**
 * The 🟡 confirm a terminal advance goes through (AC-deal-6), wherever the
 * advance was asked for — the board's drag or the record page's stepper.
 *
 * Closing a deal is the one stage move that cannot be undone by moving it
 * back, so the question is asked in ONE place: a second copy of this dialog is
 * how the two surfaces would end up disagreeing about whether a lost deal
 * needs a reason.
 */
export function ConfirmAdvanceModal({
  pending,
  onClose,
  onConfirm,
  onClosed,
}: Readonly<{
  pending: PendingAdvance | null;
  onClose: () => void;
  // Told about a close that LANDED, so the surface owning this dialog can
  // offer the outcome review while the deal is still in mind. Called with the
  // deal the server handed back and the reason this dialog required, and only
  // on a terminal move that actually succeeded.
  onClosed?: (deal: Deal, reason: string) => void;
  // Settles with the SAVED DEAL, which the review offered next needs. A
  // rejection is read as the outcome, not thrown: the caller's own error surface
  // reports it, and thrown from a click handler it would be unhandled.
  onConfirm: (input: AdvanceInput) => Promise<unknown>;
}>) {
  const t = useT();
  const tierMap = useAgentTierMap();
  const billing = useWinBilling(pending);
  const [lostReason, setLostReason] = useState("");
  const [lostCode, setLostCode] = useState("");
  const [wonReason, setWonReason] = useState<WonReason | "">("");
  const [wonDetail, setWonDetail] = useState("");
  const [submitting, setSubmitting] = useState(false);
  // Read only while a close is being asked about; every move this dialog
  // confirms is to a won or lost stage.
  const closeTasks = useCloseTasks(pendingCloseId(pending));
  // The deal this dialog has been told has no contract behind it, pinned to the
  // exact attempt that was refused.
  //
  // Read off the shared mutation's `error` instead, the refusal outlives the
  // deal that earned it: cancel here, open Won on a DIFFERENT deal, and the
  // reason panel greets a deal that may well have a contract — and the server
  // takes a stated reason at its word without looking for one, so that deal is
  // recorded as won-without-paper when it was not. That falsifies the exact
  // count the reason vocabulary exists to make truthful.
  const [refusedDealId, setRefusedDealId] = useState<string | null>(null);
  // What the refused win said is missing.
  const [refusedGap, setRefusedGap] = useState<WinGap | undefined>(undefined);
  // Still drawn while it animates out after `pending` clears.
  const [lastAsked, setLastAsked] = useState(pending);
  if (pending !== null && pending !== lastAsked) {
    setLastAsked(pending);
  }
  const shown = pending ?? lastAsked;

  // EVERY way out of this dialog clears what was typed — the buttons, Escape,
  // and the backdrop alike. The component stays mounted between openings, so a
  // reason typed and then abandoned would otherwise still be sitting there the
  // next time a deal is closed, and it would describe a different deal.
  const dismiss = () => {
    setSubmitting(false);
    setLostReason("");
    setLostCode("");
    setWonReason("");
    setWonDetail("");
    setRefusedDealId(null);
    setRefusedGap(undefined);
    closeTasks.reset();
    billing.reset();
    onClose();
  };

  const needsLostReason = shown?.toStage.semantic === "lost";
  const lossReasons = choosableLossReasons(
    useLossReasons(needsLostReason).data,
  );
  // Only a win with no signed contract is asked how it happened. A question
  // every rep must answer gets the same lie from every rep.
  const winQuestion = useWinQuestion(
    pending,
    refusedDealId,
    refusedGap,
    submitting,
  );
  const needsWonReason = winQuestion.needed;
  const movedProject = useProjectMovedByWin(pending);
  const detailMissing =
    wonReason === WON_REASON_NEEDING_DETAIL && !saysSomething(wonDetail);
  // Said beside Confirm rather than left to a grey button: the reader is told
  // which answer the close still needs.
  const unanswered = (() => {
    if (needsLostReason && lostCode === "") {
      return t("deals.lostReasonNeeded");
    }
    if (needsWonReason && wonReason === "") {
      return t("deals.winReasonNeeded");
    }
    return needsWonReason && detailMissing
      ? t("deals.winDetailNeeded")
      : undefined;
  })();
  const nonBillingRefusal = pendingCloseRefusal(
    unanswered,
    winQuestion.checking,
    closeTasks.refusal,
    t,
  );
  const refusal = nonBillingRefusal ?? billing.refusal;

  const confirm = async (asked: PendingAdvance, skipBilling = false) => {
    setSubmitting(true);
    // Captured BEFORE the await: `dismiss()` clears what was typed, and the
    // review starts from the words this reader actually wrote for THIS close.
    const tasksToComplete = closeTasks.chosen;
    const withoutPaper =
      needsWonReason && (await winQuestion.stillBare(asked.dealId));
    const lostLabel = lossReasons.find(
      (reason) => reason.key === lostCode,
    )?.label;
    const why = closeReason({
      wonAsked: withoutPaper,
      lost: [lostLabel, lostReason.trim()].filter(Boolean).join(" — "),
      won: wonReason,
      detail: wonDetail,
      t,
    });
    const result = await onConfirm({
      dealId: asked.dealId,
      version: asked.version,
      toStage: asked.toStage,
      lostReason: lostReason.trim() || undefined,
      lostReasonCode: needsLostReason ? lostCode : undefined,
      ...wonAnswer(withoutPaper, wonReason, wonDetail),
      ...(skipBilling ? {} : billing.answer),
    }).catch((error: unknown) => error);
    setSubmitting(false);
    // Only the missing-evidence refusal stays open: the reader can answer it
    // here, and any other error renders on the screen behind this dialog.
    if (!isSavedDeal(result)) {
      if (winEvidenceRefused(result)) {
        setRefusedDealId(asked.dealId);
        setRefusedGap(winGapOfRefusal(result));
        return;
      }
    } else if (asked.toStage.semantic !== "open") {
      onClosed?.(result, why);
      void closeTasks.complete(asked.dealId, tasksToComplete);
    }
    dismiss();
  };

  // Enter in a picker, or ⌘/Ctrl+Enter in a note, closes the deal only when
  // Confirm would.
  const submit = (event?: FormEvent) => {
    event?.preventDefault();
    if (pending && refusal === undefined && !submitting) {
      void confirm(pending);
    }
  };

  return (
    <ConfirmModal
      open={pending !== null}
      onClose={dismiss}
      title={
        shown ? t("deals.confirmAdvance", { stage: shown.toStage.name }) : ""
      }
      tier={verbTier("progress_deal", tierMap)}
      confirmLabel={t("deals.confirm")}
      confirmReason={refusal}
      pending={submitting}
      onConfirm={submit}
    >
      {shown && (
        <>
          <AdvanceExplanation stage={shown.toStage} />
          {movedProject && (
            <p className="t-caption" data-testid="win-moves-project">
              {movedProject.project === null
                ? t("deals.confirmMovesUnreadProject", {
                    phase: t(labelFor(PHASE_LABEL, MOVED_INTO_BY_A_WIN)),
                  })
                : t("deals.confirmMovesProject", {
                    project: movedProject.project,
                    phase: t(labelFor(PHASE_LABEL, MOVED_INTO_BY_A_WIN)),
                  })}
            </p>
          )}
          {(needsLostReason || needsWonReason) && (
            <form className="form-stack" onSubmit={submit}>
              {needsLostReason && (
                <LostReasonFields
                  reasons={lossReasons}
                  code={lostCode}
                  note={lostReason}
                  onCode={setLostCode}
                  onNote={setLostReason}
                />
              )}
              {needsWonReason && (
                <WonReasonFields
                  gap={winQuestion.missing}
                  reason={wonReason}
                  detail={wonDetail}
                  onReason={(next) => {
                    setWonReason(next);
                    // A detail kept behind a hidden field is one the reader
                    // cannot correct.
                    if (next !== WON_REASON_NEEDING_DETAIL) {
                      setWonDetail("");
                    }
                  }}
                  onDetail={setWonDetail}
                />
              )}
            </form>
          )}
          {billing.fields}
          <BillingSkip
            active={billing.active}
            disabled={Boolean(nonBillingRefusal) || submitting}
            pending={pending}
            confirm={confirm}
          />

          <CloseTasksQuestion state={closeTasks} />
        </>
      )}
    </ConfirmModal>
  );
}

/**
 * The won-without-contract answer as the advance should carry it, or nothing.
 *
 * The detail rides ONLY with the reason that needs one. Sent alongside any
 * other reason it would be stored anyway — the server writes both columns as
 * given — so a reader who typed a detail under "Something else" and then chose
 * "On a purchase order" would leave text on the deal, and in its audit trail,
 * that they had every reason to believe they had discarded when the field
 * disappeared.
 */
function wonAnswer(active: boolean, reason: WonReason | "", detail: string) {
  if (!active || reason === "") {
    return {};
  }
  const explained = reason === WON_REASON_NEEDING_DETAIL;
  return {
    wonWithoutContractReason: reason,
    wonWithoutContractDetail: explained ? detail.trim() : undefined,
  };
}

// The advance failure the screen behind the dialog shows. An open dialog
// answers the missing-evidence refusal itself; once closed, the screen says it.
export function advanceErrorBehind(
  error: unknown,
  dialogOpen: boolean,
): unknown {
  return dialogOpen && winEvidenceRefused(error) ? null : error;
}

// Whether a failed advance is the server asking how a contract-less deal was
// won. Keyed on the field code, not the 422: an advance is refused for several
// reasons, and only this one has an answer the reader can give here.
function winEvidenceRefused(error: unknown): boolean {
  return problemFieldErrorsOf(error).some(
    (fault) => fault.code === WIN_EVIDENCE_REQUIRED,
  );
}

// The first thing the refused win's agreement lacks, as the server named it.
function winGapOfRefusal(error: unknown): WinGap | undefined {
  const fault = problemFieldErrorsOf(error).find(
    (entry) => entry.code === WIN_EVIDENCE_REQUIRED,
  );
  return winGapOf(fault?.params?.missing);
}

// The reason a deal was won with no paper behind it: a closed vocabulary, plus
// the free-text detail the one open-ended member needs.
function WonReasonFields({
  gap,
  reason,
  detail,
  onReason,
  onDetail,
}: Readonly<{
  gap: WinGap | undefined;
  reason: WonReason | "";
  detail: string;
  onReason: (value: WonReason | "") => void;
  onDetail: (value: string) => void;
}>) {
  const t = useT();
  return (
    <>
      <p>
        {t(
          gap
            ? valueFor(WIN_GAP_COPY, gap, "deals.winNoEvidence")
            : "deals.winNoEvidence",
        )}
      </p>
      <Field label={t("deals.winReason")}>
        {(control) => (
          <Select
            {...control}
            placeholder={t("deals.winReasonPick")}
            value={reason}
            onChange={(value) => onReason(asWonReason(value))}
            options={WON_REASONS.map((option) => ({
              value: option,
              label: t(labelFor(WON_REASON_LABELS, option)),
            }))}
          />
        )}
      </Field>
      {reason === WON_REASON_NEEDING_DETAIL && (
        <Field label={t("deals.winReasonDetail")}>
          {(control) => (
            <Textarea
              {...control}
              value={detail}
              onChange={(event) => onDetail(event.target.value)}
            />
          )}
        </Field>
      )}
    </>
  );
}

function pendingCloseId(pending: PendingAdvance | null) {
  return pending?.toStage.semantic === "open"
    ? null
    : (pending?.dealId ?? null);
}
function BillingSkip({
  active,
  disabled,
  pending,
  confirm,
}: Readonly<{
  active: boolean;
  disabled: boolean;
  pending: PendingAdvance | null;
  confirm: (asked: PendingAdvance, skip: boolean) => Promise<void>;
}>) {
  const t = useT();
  if (!active) return null;
  return (
    <Button
      disabled={disabled}
      onClick={() => {
        if (pending) void confirm(pending, true);
      }}
    >
      {t("deals.billingSkip")}
    </Button>
  );
}

function AdvanceExplanation({ stage }: Readonly<{ stage: Stage }>) {
  const t = useT();
  return (
    <p className="t-caption">
      {stage.semantic === "open"
        ? t("pipeline.billingHint")
        : t("deals.confirmTerminal", { status: stage.semantic })}
    </p>
  );
}

function pendingCloseRefusal(
  unanswered: string | undefined,
  checking: boolean,
  tasks: string | undefined,
  t: ReturnType<typeof useT>,
) {
  return (
    unanswered ??
    (checking ? t("deals.winEvidenceChecking") : undefined) ??
    tasks
  );
}
