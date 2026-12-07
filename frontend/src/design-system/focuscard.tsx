// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type CSSProperties, type ReactNode, useId, useState } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { Badge, Button } from "./atoms";
import { Disclosure } from "./disclosure";
import { Heading } from "./heading";
import { useLineClamped } from "./lineclamp";
import { Panel } from "./panel";
import { type PeekContent, usePeek } from "./peek";
import {
  badgeTone,
  type ReadingTone,
  readingColours,
  statTone,
} from "./readingtone";
import { StatCard } from "./statcard";
import { StatStrip } from "./statstrip";
import "./focuscard.css";

type ToneVars = CSSProperties & Record<`--${string}`, string>;

/**
 * What may take the next-step slot, most pressing first. A move the record's
 * own rules already weighed as due outranks what just came in; what just came
 * in outranks a draft waiting for approval, an overdue invoice and an ordinary
 * task, so the reader never meets "nothing to do" under a mail that asks.
 */
export const FOCUS_STEP_KINDS = [
  "urgent",
  "inbound",
  "draft",
  "invoice",
  "task",
] as const;

export type FocusStepKind = (typeof FOCUS_STEP_KINDS)[number];

/** The most signals a card shows: past four, the row stops being read. */
export const FOCUS_SIGNAL_LIMIT = 4;

/** The status line: a tone dot, one word, and the one fact behind the word. */
export type FocusStatus = Readonly<{
  word: string;
  tone: ReadingTone;
  driver?: ReactNode;
  // "Updated 3 days ago", given only when the reading is old enough to doubt.
  updated?: string;
}>;

export type FocusSnooze = Readonly<{
  onSnooze: () => void;
  pending?: boolean;
  // Names what the deferral does where it is no snooze to a date.
  label?: string;
}>;

/** One candidate for the next-step slot, with the verbs that settle it. */
export type FocusStep = Readonly<{
  key: string;
  kind: FocusStepKind;
  title: ReactNode;
  // How late, or what makes it due ("19 days late", "New email").
  late?: Readonly<{ label: string; tone: ReadingTone }>;
  // The task's own words, one line cut at the edge.
  detail?: string;
  // Why it is next.
  sub?: ReactNode;
  // A link to what the step was read from.
  insight?: ReactNode;
  // Verbs that write nothing, only open a place; a `statement` keeps them.
  open?: ReactNode;
  action?: ReactNode;
  snooze?: FocusSnooze;
}>;

/** What the step or the status rests on, in the record's own words. */
export type FocusEvidence = Readonly<{
  // What said it, and when ("Email · 16 Nov").
  head?: ReactNode;
  // Its words, held to two lines.
  quote?: string;
  // Margince wrote it, so the line wears the indigo source badge.
  byMargince?: boolean;
  onOpen?: () => void;
  openLabel?: string;
}>;

/** One fact with its age, such as "Next meeting · None booked". */
export type FocusSignal = Readonly<{
  key: string;
  label: string;
  value: string;
  detail?: string;
  tone?: ReadingTone;
  // The tab its rows are on, or the one record it names, as the tile's door.
  onOpen?: () => void;
  href?: string;
}>;

/** Gives each signal named in `doors` its way to where its rows are. */
export const withDoors = (
  signals: readonly FocusSignal[],
  doors: Readonly<Record<string, Pick<FocusSignal, "onOpen" | "href">>>,
): FocusSignal[] => signals.map((each) => ({ ...each, ...doors[each.key] }));

/** The other open tasks behind the step: how many, where the list is, and
 *  which they are. */
export type FocusMore = Readonly<{
  count: number;
  onOpen: () => void;
  peek?: PeekContent;
}>;

/** Ranks the candidates for the next-step slot, keeping a caller's order
 *  between two of one kind. */
export function rankFocusSteps(steps: readonly FocusStep[]): FocusStep[] {
  return steps
    .map((step, index) => ({ step, index }))
    .sort(
      (a, b) =>
        FOCUS_STEP_KINDS.indexOf(a.step.kind) -
          FOCUS_STEP_KINDS.indexOf(b.step.kind) || a.index - b.index,
    )
    .map(({ step }) => step);
}

/**
 * The top of a record's Overview: the status line as the card's heading, the
 * next step as its largest words with the verbs that settle it, the evidence it
 * rests on, up to four signals and the rest behind Details. The step is the
 * best ranked of `steps`; the others wait behind "+N more". A `statement`
 * replaces every verb, for a reader who may not take them. With no step the
 * card says so (`empty`) and offers `add`; `empty={null}` draws no step
 * slot, for a record that has no next step by nature, such as a closed deal.
 */
export function FocusCard({
  status,
  modelSources,
  receipts,
  steps = [],
  statement,
  empty,
  add,
  more,
  evidence,
  signals = [],
  driving,
  details,
}: Readonly<{
  status: FocusStatus;
  // How many records a model's status rests on. Absent, the rules over the
  // CRM's rows wrote it, which needs no label.
  modelSources?: number;
  // The receipts of a written driver, under the status line.
  receipts?: ReactNode;
  steps?: readonly FocusStep[];
  statement?: string;
  empty?: string | null;
  add?: ReactNode;
  more?: FocusMore;
  evidence?: FocusEvidence;
  signals?: readonly FocusSignal[];
  // The key of the signal the status word rests on, drawn in its tone.
  driving?: string;
  details?: ReactNode;
}>) {
  const t = useT();
  const headId = useId();
  const [step, ...rest] = rankFocusSteps(steps);
  const colours = readingColours(status.tone);
  const vars: ToneVars = {
    "--focus-mark": colours.mark,
    "--focus-ink":
      status.tone === "neutral" ? "var(--textPrimary)" : colours.ink,
    "--focus-wash": colours.wash,
  };
  const shown = signals.slice(0, FOCUS_SIGNAL_LIMIT);
  return (
    <section className="focus-card" style={vars} aria-labelledby={headId}>
      <Panel className="focus-card-pane">
        <StatusLine status={status} modelSources={modelSources} id={headId} />
        {receipts}
        {step ? (
          <div className="focus-card-step">
            <StepBody step={step} statement={statement} more={more} lead />
          </div>
        ) : (
          <NoStep empty={empty} statement={statement} add={add} more={more} />
        )}
        <OtherSteps steps={rest} statement={statement} />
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
        {details && (
          <Disclosure
            className="focus-card-details"
            summary={t("focus.details")}
          >
            <div className="focus-card-details-body">{details}</div>
          </Disclosure>
        )}
      </Panel>
    </section>
  );
}

// The card's heading: the dot and the word, then the one fact behind it.
function StatusLine({
  status,
  modelSources,
  id,
}: Readonly<{ status: FocusStatus; modelSources?: number; id: string }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <div className="focus-card-head">
      <Heading size="xsmall" as="h2" id={id} className="focus-card-status">
        <span className="focus-card-dot" aria-hidden="true" />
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
      {status.updated ? (
        <span className="focus-card-updated">{status.updated}</span>
      ) : null}
      {modelSources === undefined ? null : (
        <Badge tone="ai">
          {plural("standing.sources.model", modelSources, {
            count: formatNumber(modelSources, locale),
          })}
        </Badge>
      )}
    </div>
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

// The candidates that lost the slot, one row each with their own verbs.
function OtherSteps({
  steps,
  statement,
}: Readonly<{ steps: readonly FocusStep[]; statement?: string }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (steps.length === 0) {
    return null;
  }
  return (
    <Disclosure
      className="focus-card-more"
      summary={plural("focus.more", steps.length, {
        count: formatNumber(steps.length, locale),
      })}
    >
      <ul className="focus-card-more-list">
        {steps.map((other) => (
          <li key={other.key}>
            <StepBody step={other} statement={statement} />
          </li>
        ))}
      </ul>
    </Disclosure>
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
    <div className="focus-card-signal" data-driving={lit ? "" : undefined}>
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
            <Badge tone={badgeTone(step.late.tone)}>{step.late.label}</Badge>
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
            {step.sub && step.insight ? " · " : null}
            {step.insight}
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
      {snooze && (
        <Button
          variant="ghost"
          onClick={snooze.onSnooze}
          pending={snooze.pending}
        >
          {snooze.label ?? t("standing.next.snooze")}
        </Button>
      )}
      {counted && <MoreTasks more={counted} />}
    </div>
  );
}

function EvidenceLine({ evidence }: Readonly<{ evidence: FocusEvidence }>) {
  const t = useT();
  return (
    <div className="focus-card-evidence">
      <p className="focus-card-evidence-head">
        {evidence.byMargince && (
          <Badge tone="ai">{t("agentJob.margince")}</Badge>
        )}
        {evidence.head ? <span>{evidence.head}</span> : null}
        {evidence.onOpen && (
          <Button variant="link" onClick={evidence.onOpen}>
            {evidence.openLabel ?? t("standing.latest.open")}
          </Button>
        )}
      </p>
      {evidence.quote ? (
        <ClampedText text={evidence.quote} className="focus-card-quote" />
      ) : null}
    </div>
  );
}

/**
 * Text held to two lines until asked. The whole text stays in the page: the
 * clamp only shortens it, and Show more shows only when the clamp hides
 * something.
 */
export function ClampedText({
  text,
  className,
}: Readonly<{ text: string; className: string }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [setBox, clipped] = useLineClamped(open, text);
  const textId = useId();
  const toggle = (clipped || open) && (
    <button
      type="button"
      className="link-button clamped-text-toggle"
      aria-expanded={open}
      aria-controls={textId}
      onClick={() => setOpen(!open)}
    >
      {t(open ? "standing.noteLess" : "standing.noteMore")}
    </button>
  );
  return (
    <>
      <p
        ref={setBox}
        id={textId}
        className={`clamped-text ${className}`}
        data-clamped={open ? undefined : ""}
      >
        {text}
      </p>
      {toggle}
    </>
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
