// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useEntityName } from "../../../components/entityref.queries";
import {
  useJustInStep,
  useLastExchange,
} from "../../../components/latestinbound";
import { LogActivityAction } from "../../../components/logactivity.action";
import {
  FocusCard,
  type FocusEvidence,
  type FocusMore,
  type FocusStep,
  withDoors,
} from "../../../design-system/focuscard";
import { useLocale, useT } from "../../../i18n";
import { useCanWrite } from "../../../lib/capability";
import { useCompanyZone } from "../../../lib/companyzone";
import { useLossReasons } from "../../../lib/lossreasons.queries";
import {
  latestEvidence,
  latestWord,
  rowEvidence,
} from "../../../lib/standinglatest";
import { subjectByModel } from "../../../lib/systemdisplay";
import { useViewerZone } from "../../../lib/viewerzone";
import type { DealMoveFocus } from "../dealstatus";
import { DealTimeline } from "./dealfigures";
import {
  closedDealSignals,
  type DealFocusStatus,
  type DealFocusWords,
  openDealSignals,
  openDealStatus,
} from "./dealfocusmap";
import {
  closedVerdict,
  DealMeasures,
  type DealStandingHead,
} from "./dealhowitstands";
import { useStageTimes } from "./dealstagehistory";
import type { DealStandingInputs } from "./dealstanding";
import { openDealVerdict } from "./dealverdict";

/**
 * The deal's Focus card on its Overview. The status is the card's call, or a
 * fact on the record that outranks it. The step is the card's move, or what
 * just came in. The evidence is what the step rests on, else the last
 * exchange, else the newest word on the record. A closed deal heads with its
 * outcome and has no step slot unless the card names one. The deal's time
 * runs across the card's foot.
 */
export function DealFocusCard({
  head,
  move,
  inputs,
  more,
  statement,
  readOnly,
  onOpenEmail,
  onOpenHistory,
  onOpenContacts,
}: Readonly<{
  head: DealStandingHead;
  move: DealMoveFocus;
  inputs: DealStandingInputs;
  more?: FocusMore;
  // Why this reader takes no verb on the deal, where the page knows one.
  statement?: string;
  // The deal takes no changes and the page already says why, so the card
  // offers no write and restates nothing.
  readOnly?: boolean;
  onOpenEmail?: (activityId: string) => void;
  onOpenHistory?: () => void;
  onOpenContacts?: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const words: DealFocusWords = {
    t,
    locale,
    zone,
    companyZone: useCompanyZone(),
  };
  const { deal } = inputs;
  const closed = deal.status !== "open";
  const reasons = useLossReasons(deal.status === "lost").data;
  const stageTimes = useStageTimes(inputs);
  const project = useEntityName("project", deal.project_id ?? undefined);
  const inbound = useJustInStep(head.fromHome ? [] : move.about);
  const exchange = useLastExchange("deal", deal.id, onOpenEmail);
  const canAddTask =
    useCanWrite("activity", "create") && !statement && !readOnly;
  const focus = closed
    ? closedStatus(inputs, words, reasons)
    : openCardStatus(head, inputs, words);
  const steps = [
    wordedStep(move, inputs),
    head.fromHome ? undefined : inbound,
  ].filter((step): step is FocusStep => step !== undefined);
  // A row the page holds is quoted in its own words, as on every record.
  const inWords = (cited: FocusEvidence | undefined) => {
    const row = inputs.activities.find((each) => each.id === cited?.activityId);
    if (!row || !cited) {
      return cited;
    }
    const onOpen = cited.onOpen ?? onOpenHistory;
    const quoted = rowEvidence(row, { ...words, onOpen });
    return (
      quoted && {
        ...quoted,
        openLabel: cited.onOpen ? cited.openLabel : undefined,
      }
    );
  };
  const evidence =
    inWords(move.evidence) ??
    focus.note ??
    inWords(exchange) ??
    latestEvidence(
      latestWord(inputs.activities, {
        ...words,
        record: zone,
        asOf: inputs.asOf,
        onOpen: onOpenHistory,
      }),
    );
  return (
    <FocusCard
      status={focus.status}
      modelSources={
        !focus.fromRecords && head.sources.by === "model"
          ? head.sources.count
          : undefined
      }
      receipts={focus.fromRecords ? undefined : head.receipts}
      receiptIds={head.receiptIds}
      steps={steps}
      statement={move.statement ?? statement}
      empty={closed ? null : undefined}
      add={canAddTask && !closed ? <AddTask dealId={deal.id} /> : undefined}
      more={more}
      evidence={evidence}
      signals={withDoors(
        dealSignals(inputs, { project, stageTimes }, words),
        onOpenContacts ? { committee: { onOpen: onOpenContacts } } : {},
      )}
      driving={focus.driving}
      measures={<DealMeasures inputs={inputs} />}
      light={deal.status === "lost" ? "danger" : undefined}
      timeline={
        <DealTimeline inputs={inputs} onOpenHistory={onOpenHistory} bare />
      }
    />
  );
}

type Status = DealFocusStatus & Readonly<{ note?: FocusEvidence }>;

function dealSignals(
  inputs: DealStandingInputs,
  reads: Readonly<{
    project: ReturnType<typeof useEntityName>;
    stageTimes: ReturnType<typeof useStageTimes>;
  }>,
  words: DealFocusWords,
) {
  const { deal } = inputs;
  if (deal.status !== "open") {
    return closedDealSignals(
      inputs,
      {
        name: reads.project.name ?? undefined,
        withheld: Boolean(deal.masked_fields?.includes("project_id")),
      },
      words,
    );
  }
  return openDealSignals(
    inputs,
    deal.stage_id ? reads.stageTimes?.get(deal.stage_id) : undefined,
    words,
  );
}

// A task whose subject a model wrote is its suggestion. Home's row does not say
// who worded it; the deal's own row for the task does.
function wordedStep(
  { step, taskId }: DealMoveFocus,
  { activities }: DealStandingInputs,
): FocusStep | undefined {
  const task = taskId && activities.find((each) => each.id === taskId);
  return step && task && subjectByModel(task)
    ? { ...step, says: "suggestion", writtenBy: "model" }
    : step;
}

// Home's row heads the card as it is. No fact on the record replaces its word
// or its sentence.
function homeStatus(head: DealStandingHead): Status {
  return {
    status: {
      word: head.verdict.word,
      tone: head.verdict.tone,
      driver: head.verdict.sentence,
      writtenBy: head.verdict.writtenBy,
    },
    fromRecords: false,
  };
}

function openCardStatus(
  head: DealStandingHead,
  inputs: DealStandingInputs,
  words: DealFocusWords,
): Status {
  return head.fromHome ? homeStatus(head) : openStatus(head, inputs, words);
}

function openStatus(
  head: DealStandingHead,
  inputs: DealStandingInputs,
  words: DealFocusWords,
): Status {
  const open = openDealVerdict(head.verdict, head.standing, inputs, words);
  return openDealStatus(head, open, inputs, words);
}

// Won and lost are final: the outcome and its day head the card, and what the
// rep wrote about the close is its evidence.
function closedStatus(
  inputs: DealStandingInputs,
  words: DealFocusWords,
  reasons: Parameters<typeof closedVerdict>[2],
): Status {
  const verdict = closedVerdict(inputs.deal, words, reasons);
  return {
    status: {
      word: verdict?.word ?? "",
      tone: verdict?.tone ?? "neutral",
      driver: verdict?.sentence,
      writtenBy: "deterministic",
    },
    fromRecords: true,
    note: verdict?.note
      ? { head: words.t("deal.focus.closeNote"), quote: verdict.note }
      : undefined,
  };
}

// The step a reader adds when none is set: a task on the deal, which the
// deal's card then reads as its move.
function AddTask({ dealId }: Readonly<{ dealId: string }>) {
  const queryClient = useQueryClient();
  return (
    <LogActivityAction
      entityType="deal"
      entityId={dealId}
      askedKind="task"
      triggerIcon={<Plus aria-hidden />}
      onLogged={() =>
        queryClient.invalidateQueries({ queryKey: ["deal-status", dealId] })
      }
    />
  );
}
