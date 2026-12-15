// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, type ReactNode, useId, useRef } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { Badge, Button } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { EvidenceLine } from "./focuscard.evidence";
import { useFoldBody } from "./focuscard.fold";
import { useFirstReveal, usePointerLight } from "./focuscard.motion";
import { FocusCardGhost } from "./focuscard.skeleton";
import {
  FOCUS_SIGNAL_LIMIT,
  type FocusEvidence,
  type FocusMore,
  type FocusSignal,
  type FocusSnooze,
  type FocusStatus,
  type FocusStep,
  quotedAlready,
  rankFocusSteps,
} from "./focuscard.steps";
import { Heading } from "./heading";
import { Panel } from "./panel";
import { usePeek } from "./peek";
import { Popover } from "./popover";
import {
  badgeTone,
  type ReadingTone,
  readingColours,
  statTone,
} from "./readingtone";
import { TimelineBuild } from "./standingtimeline.build";
import { StatCard } from "./statcard";
import { StatStrip } from "./statstrip";
import { useTooltip } from "./tooltip";
import "./focuscard.css";
import "./focuscard.motion.css";

type ToneVars = CSSProperties & Record<`--${string}`, string>;
export type FocusCardPart = "whole" | "readings" | "prose";

export { ClampedText } from "./focuscard.evidence";
export { FocusCardSkeleton } from "./focuscard.skeleton";
export * from "./focuscard.steps";

/**
 * The top of a record's Overview. The status line heads it, with the Breakdown
 * at its end. The next step is its largest words, beside the verbs that settle
 * it. The evidence, up to four signals and the timeline follow. The step is the
 * best ranked of `steps`; the others wait behind "+N more". A `statement`
 * replaces every verb for a reader who may not take them. With no step the
 * card says so (`empty`) and offers `add`; `empty={null}` draws no slot.
 */
export function FocusCard({
  status,
  modelSources,
  receipts,
  receiptIds,
  steps = [],
  statement,
  empty,
  add,
  more,
  evidence,
  signals = [],
  driving,
  measures,
  timeline,
  light,
  part = "whole",
}: Readonly<{
  status: FocusStatus;
  // How many records a model's status rests on. Absent, the rules over the
  // CRM's rows wrote it, which needs no label.
  modelSources?: number;
  // The receipts of a written driver, after it on the status line, and the
  // rows they name.
  receipts?: ReactNode;
  receiptIds?: readonly string[];
  steps?: readonly FocusStep[];
  statement?: string;
  empty?: string | null;
  add?: ReactNode;
  more?: FocusMore;
  evidence?: FocusEvidence;
  signals?: readonly FocusSignal[];
  // The key of the signal the status word rests on, drawn in its tone.
  driving?: string;
  // The measures the status is read from, opened from the status line.
  measures?: ReactNode;
  // The record's time, always shown across the card's foot.
  timeline?: ReactNode;
  // The state the card's light shows when it is not the word's own tone: a
  // lost deal's word stays quiet while its light is danger.
  light?: ReadingTone;
  // `readings` draws the signals and the timeline alone, for a surface whose
  // head holds the state and verbs; `prose` sets the signals as one paragraph.
  part?: FocusCardPart;
}>) {
  const t = useT();
  const headId = useId();
  const card = useRef<HTMLElement>(null);
  const pointerLight = useRef<HTMLSpanElement>(null);
  const reveal = useFirstReveal(card);
  usePointerLight(card, pointerLight);
  const [step, ...rest] = rankFocusSteps(
    steps.map((each) =>
      quotedAlready(evidence, each.insightIds)
        ? { ...each, insight: undefined }
        : each,
    ),
  );
  const whole = part === "whole";
  const colours = readingColours(status.tone);
  const neutral = status.tone === "neutral";
  const vars: ToneVars = {
    "--focus-ink": neutral ? "var(--textPrimary)" : colours.ink,
  };
  const shown = signals.slice(0, FOCUS_SIGNAL_LIMIT);
  if (part === "prose") return <ReadingsProse signals={shown} />;
  return (
    <section
      ref={card}
      className="focus-card"
      data-reveal={reveal.revealing ? "" : undefined}
      data-revealed={reveal.buildAt === null ? undefined : ""}
      data-tone={status.tone}
      data-light={whole ? (light ?? status.tone) : "neutral"}
      data-part={part}
      style={vars}
      aria-labelledby={whole ? headId : undefined}
    >
      <Panel className="focus-card-pane">
        {whole && (
          <>
            <div className="focus-card-head">
              <StatusLine
                status={status}
                modelSources={modelSources}
                receipts={
                  quotedAlready(evidence, receiptIds) ? undefined : receipts
                }
                id={headId}
              />
              {measures && (
                <Popover
                  label={
                    <>
                      {t("focus.measures")}
                      <ExpanderChevron />
                    </>
                  }
                  className="link-button focus-card-measures-toggle"
                  dialog
                  width="wide"
                  align="end"
                  panelClassName="focus-card-measures"
                >
                  {measures}
                </Popover>
              )}
            </div>
            {step ? (
              <div className="focus-card-step">
                <StepBody step={step} statement={statement} more={more} lead />
                <OtherSteps steps={rest} statement={statement} />
              </div>
            ) : (
              <NoStep
                empty={empty}
                statement={statement}
                add={add}
                more={more}
              />
            )}
            {evidence && <EvidenceLine evidence={evidence} />}
          </>
        )}
        {shown.length > 0 && (
          <StatStrip density="plate" label={t("focus.signals")}>
            {shown.map((signal) => (
              <Signal
                key={signal.key}
                signal={signal}
                driving={signal.key === driving}
                tone={status.tone}
              />
            ))}
          </StatStrip>
        )}
        {timeline && (
          <div className="focus-card-timeline">
            <TimelineBuild.Provider value={reveal.buildAt}>
              {timeline}
            </TimelineBuild.Provider>
          </div>
        )}
      </Panel>
      {whole && reveal.ghost && <FocusCardGhost />}
      {whole && (
        <span
          ref={pointerLight}
          className="focus-card-light"
          aria-hidden="true"
        />
      )}
    </section>
  );
}

function ReadingsProse({
  signals,
}: Readonly<{ signals: readonly FocusSignal[] }>) {
  if (signals.length === 0) return null;
  return (
    <p>
      {signals
        .map(({ label, value, detail }) =>
          detail ? `${label}: ${value} (${detail}).` : `${label}: ${value}.`,
        )
        .join(" ")}
    </p>
  );
}

// The card's heading: the word in its tone, then the one fact behind it.
function StatusLine({
  status,
  modelSources,
  receipts,
  id,
}: Readonly<{
  status: FocusStatus;
  modelSources?: number;
  receipts?: ReactNode;
  id: string;
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      <div className="focus-card-line">
        <Heading size="xsmall" as="h2" id={id} className="focus-card-status">
          <span className="focus-card-word">{status.word}</span>
          {status.driver ? (
            <>
              <span className="focus-card-sep" aria-hidden="true">
                ·
              </span>
              <span className="focus-card-driver">{status.driver}</span>
            </>
          ) : null}
        </Heading>
        {receipts ? (
          <span className="focus-card-receipts">{receipts}</span>
        ) : null}
      </div>
      {status.updated ? (
        <span className="focus-card-updated">{status.updated}</span>
      ) : null}
      {modelSources === undefined ? null : (
        <Badge job="count" tone="ai">
          {plural("standing.sources.model", modelSources, {
            count: formatNumber(modelSources, locale),
          })}
        </Badge>
      )}
    </>
  );
}

function NoStep({
  empty,
  statement,
  add,
  more,
}: Readonly<{
  empty?: string | null;
  statement?: string;
  add?: ReactNode;
  more?: FocusMore;
}>) {
  const t = useT();
  if (empty === null) {
    return null;
  }
  return (
    <div className="focus-card-step">
      <div className="focus-card-none-row">
        <p className="focus-card-none">{empty ?? t("standing.next.none")}</p>
        <div className="focus-card-verbs">
          {statement ? (
            <p className="focus-card-statement">{statement}</p>
          ) : (
            add
          )}
          {more && more.count > 0 && <MoreTasks more={more} />}
        </div>
      </div>
    </div>
  );
}

// The candidates that lost the slot: one quiet line under the step, which
// opens them in place as rows, each with its own verbs.
function OtherSteps({
  steps,
  statement,
}: Readonly<{ steps: readonly FocusStep[]; statement?: string }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const fold = useFoldBody();
  if (steps.length === 0) {
    return null;
  }
  return (
    <div className="focus-card-others">
      <button
        type="button"
        className="link-button focus-card-more-toggle"
        {...fold.toggle}
      >
        {plural("focus.more", steps.length, {
          count: formatNumber(steps.length, locale),
        })}
        <ExpanderChevron />
      </button>
      <div className="focus-card-more" {...fold.body}>
        {fold.shown && (
          <ul className="focus-card-more-list">
            {steps.map((other) => (
              <li key={other.key}>
                <StepBody step={other} statement={statement} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

// A signal the status rests on takes the status's tone; any other keeps its own.
function Signal({
  signal,
  driving,
  tone,
}: Readonly<{ signal: FocusSignal; driving: boolean; tone: ReadingTone }>) {
  const lit = driving && tone !== "neutral";
  const shownTone = lit ? tone : signal.tone;
  return (
    <div
      className="focus-card-signal"
      data-driving={lit ? "" : undefined}
      data-absent={signal.absent ? "" : undefined}
    >
      <StatCard
        label={signal.label}
        value={signal.value}
        detail={signal.detail}
        tone={shownTone ? statTone(shownTone) : undefined}
        onOpen={signal.onOpen}
        href={signal.href}
      />
    </div>
  );
}

function StepBody({
  step,
  statement,
  more,
  lead,
}: Readonly<{
  step: FocusStep;
  statement?: string;
  more?: FocusMore;
  // The step in the slot, at headline size; the others are rows under it.
  lead?: boolean;
}>) {
  return (
    <div className={lead ? "focus-card-move-body" : "focus-card-row"}>
      <div className="focus-card-move-text">
        <p className={lead ? "focus-card-move" : "focus-card-row-title"}>
          <span>{step.title}</span>
          {step.late && (
            <Badge job="status" tone={badgeTone(step.late.tone)}>
              {step.late.label}
              {step.late.on && (
                <span className="focus-card-late-on"> {step.late.on}</span>
              )}
            </Badge>
          )}
        </p>
        {step.detail && (
          <span className="focus-card-detail" title={step.detail}>
            {step.detail}
          </span>
        )}
        {(step.sub || step.insight) && (
          <span className="focus-card-sub">
            {step.sub}
            {step.insight && (
              <span className="focus-card-insight">
                {step.sub ? (
                  <span className="focus-card-sep" aria-hidden="true">
                    ·
                  </span>
                ) : null}
                {step.insight}
              </span>
            )}
          </span>
        )}
      </div>
      <StepVerbs
        step={step}
        statement={lead ? statement : undefined}
        hideVerbs={Boolean(statement)}
        more={lead ? more : undefined}
      />
    </div>
  );
}

// A reader who may not take the verbs gets the statement in their place. The
// verbs that only open a place and the set-aside stay: neither writes a record.
function StepVerbs({
  step,
  statement,
  hideVerbs,
  more,
}: Readonly<{
  step: FocusStep;
  statement?: string;
  hideVerbs: boolean;
  more?: FocusMore;
}>) {
  const t = useT();
  const action = hideVerbs ? undefined : step.action;
  const { open, snooze } = step;
  const counted = more && more.count > 0 ? more : undefined;
  if (!action && !open && !snooze && !statement && !counted) {
    return null;
  }
  return (
    <div className="focus-card-verbs">
      {statement ? <p className="focus-card-statement">{statement}</p> : null}
      {open}
      {action}
      {snooze &&
        (snooze.hint ? (
          <HintedSnooze snooze={snooze} hint={snooze.hint} />
        ) : (
          <Button
            variant="ghost"
            onClick={snooze.onSnooze}
            pending={snooze.pending}
          >
            {snooze.label ?? t("standing.next.snooze")}
          </Button>
        ))}
      {counted && <MoreTasks more={counted} />}
    </div>
  );
}

function HintedSnooze({
  snooze,
  hint,
}: Readonly<{ snooze: FocusSnooze; hint: string }>) {
  const t = useT();
  const { ref, trigger, tip } = useTooltip<HTMLButtonElement>(hint);
  return (
    <Button
      ref={ref}
      variant="ghost"
      onClick={snooze.onSnooze}
      pending={snooze.pending}
      {...trigger}
    >
      {snooze.label ?? t("standing.next.snooze")}
      {tip}
    </Button>
  );
}

/** "+N tasks", naming the other open tasks on hover and focus. */
export function MoreTasks({ more }: Readonly<{ more: FocusMore }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const { ref, props, panel } = usePeek<HTMLButtonElement>({
    content: more.peek,
  });
  return (
    <>
      <Button ref={ref} variant="link" onClick={more.onOpen} {...props}>
        {plural("standing.next.more", more.count, {
          count: formatNumber(more.count, locale),
        })}
      </Button>
      {panel}
    </>
  );
}
