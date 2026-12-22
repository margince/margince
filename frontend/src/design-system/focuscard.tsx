// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, type ReactNode, useId, useRef } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { Badge } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { EvidenceLine } from "./focuscard.evidence";
import { useFirstReveal, usePointerLight } from "./focuscard.motion";
import {
  type FocusBehind,
  type FocusLine,
  LateBadge,
  LeadStep,
  MoreTasks,
  Written,
} from "./focuscard.move";
import { FocusCardGhost } from "./focuscard.skeleton";
import {
  FOCUS_SIGNAL_LIMIT,
  type FocusEvidence,
  type FocusMore,
  type FocusSignal,
  type FocusStatus,
  type FocusStep,
  modelWords,
  quotedAlready,
  rankFocusSteps,
} from "./focuscard.steps";
import { Heading } from "./heading";
import { Panel } from "./panel";
import { Popover } from "./popover";
import { type ReadingTone, readingColours, statTone } from "./readingtone";
import { TimelineBuild } from "./standingtimeline.build";
import { StatCard } from "./statcard";
import { StatStrip } from "./statstrip";
import { Voice } from "./voice";
import "./focuscard.css";
import "./focuscard.motion.css";

type ToneVars = CSSProperties & Record<`--${string}`, string>;

export { ClampedText } from "./focuscard.evidence";
export { MoreTasks } from "./focuscard.move";
export { FocusCardSkeleton } from "./focuscard.skeleton";
export * from "./focuscard.steps";

/**
 * The top of a record's Overview. The status line heads it, with the Breakdown
 * at its end. The next step follows with the verbs that settle it, then the
 * evidence, up to four signals and the timeline. The step is the best ranked
 * of `steps`; the others wait behind "+N more". A step's fact stands in the
 * status line in the driver's place, and the driver waits in the Breakdown. So
 * does a model's driver beside a model's suggestion, since the face holds one
 * bubble. A line a model wrote is in a bubble, wherever it stands; every other
 * line is plain. A `statement` replaces every verb
 * for a reader who may not take them. With no step the card says so (`empty`)
 * and offers `add`; `empty={null}` draws no slot.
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
  const colours = readingColours(status.tone);
  const neutral = status.tone === "neutral";
  const vars: ToneVars = {
    "--focus-ink": neutral ? "var(--textPrimary)" : colours.ink,
  };
  const shown = signals.slice(0, FOCUS_SIGNAL_LIMIT);
  const source = {
    receipts: quotedAlready(evidence, receiptIds) ? undefined : receipts,
    modelSources,
  };
  const behind = behindFace(status, step);
  // The receipts and the source go where the driver they rest on goes.
  const [faceSource, behindSource] =
    behind.driver && measures ? [{}, source] : [source, {}];
  return (
    <section
      ref={card}
      className="focus-card"
      data-reveal={reveal.revealing ? "" : undefined}
      data-revealed={reveal.buildAt === null ? undefined : ""}
      data-tone={status.tone}
      data-light={light ?? status.tone}
      style={vars}
      aria-labelledby={headId}
    >
      <Panel className="focus-card-pane">
        <div className="focus-card-head">
          <StatusLine
            status={status}
            step={step}
            source={faceSource}
            id={headId}
          />
          {measures && (
            <Breakdown behind={behind} source={behindSource}>
              {measures}
            </Breakdown>
          )}
        </div>
        {step ? (
          <LeadStep
            step={step}
            statement={statement}
            more={more}
            behind={measures ? undefined : behind}
            others={rest}
          />
        ) : (
          <NoStep empty={empty} statement={statement} add={add} more={more} />
        )}
        {evidence && <EvidenceLine evidence={evidence} />}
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
      {reveal.ghost && <FocusCardGhost />}
      <span
        ref={pointerLight}
        className="focus-card-light"
        aria-hidden="true"
      />
    </section>
  );
}

type Source = Readonly<{ receipts?: ReactNode; modelSources?: number }>;

// A step's fact takes the driver's place on the status line. A suggestion in a
// bubble sends a driver in one away, so the two never compete.
function driverYields(status: FocusStatus, step?: FocusStep): boolean {
  return (
    step?.says === "fact" ||
    (step?.says === "suggestion" &&
      modelWords(step.writtenBy) &&
      modelWords(status.writtenBy))
  );
}

// The driver goes here when it yields its place, unless it is said anyway.
function behindFace(status: FocusStatus, step?: FocusStep): FocusBehind {
  const unseated = driverYields(status, step) && !status.repeated;
  return {
    why: step?.why ? { words: step.why, writtenBy: step.writtenBy } : undefined,
    driver:
      unseated && status.driver
        ? { words: status.driver, writtenBy: status.writtenBy }
        : undefined,
  };
}

function Breakdown({
  behind,
  source,
  children,
}: Readonly<{ behind: FocusBehind; source: Source; children: ReactNode }>) {
  const t = useT();
  return (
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
      <Behind behind={behind} source={source} />
      {children}
    </Popover>
  );
}

// The card's heading: the word in its tone, then the one fact behind it.
function StatusLine({
  status,
  step,
  source,
  id,
}: Readonly<{
  status: FocusStatus;
  step?: FocusStep;
  source: Source;
  id: string;
}>) {
  const fact = step?.says === "fact";
  const seated = driverYields(status, step) ? undefined : status.driver;
  const said = fact ? step.title : seated;
  const writtenBy = fact ? step.writtenBy : status.writtenBy;
  return (
    <>
      <div className="focus-card-line">
        <Heading size="xsmall" as="h2" id={id} className="focus-card-status">
          <span className="focus-card-word">{status.word}</span>
          {said ? (
            <>
              <span className="sr-only"> </span>
              <span
                className="focus-card-driver"
                data-bubble={modelWords(writtenBy) ? "" : undefined}
              >
                <Written words={said} writtenBy={writtenBy} />
              </span>
            </>
          ) : null}
        </Heading>
        {fact && <LateBadge late={step.late} />}
        {source.receipts ? (
          <span className="focus-card-receipts">{source.receipts}</span>
        ) : null}
      </div>
      {status.updated ? (
        <span className="focus-card-updated">{status.updated}</span>
      ) : null}
      <ModelSources count={source.modelSources} />
    </>
  );
}

function ModelSources({ count }: Readonly<{ count?: number }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return count === undefined ? null : (
    <Badge job="count" tone="ai">
      {plural("standing.sources.model", count, {
        count: formatNumber(count, locale),
      })}
    </Badge>
  );
}

// The head of the Breakdown: why Margince raises the step, then the driver that
// yielded its place, with what that driver rests on.
function Behind({
  behind: { why, driver },
  source,
}: Readonly<{ behind: FocusBehind; source: Source }>) {
  if (!why && !driver) {
    return null;
  }
  return (
    <div className="focus-card-behind">
      {why && <BehindLine {...why} />}
      {driver && <BehindLine {...driver} />}
      {source.receipts}
      <ModelSources count={source.modelSources} />
    </div>
  );
}

function BehindLine({ words, writtenBy }: FocusLine) {
  return modelWords(writtenBy) ? (
    <Voice kind="insight">{words}</Voice>
  ) : (
    <p className="focus-card-behind-line">{words}</p>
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
