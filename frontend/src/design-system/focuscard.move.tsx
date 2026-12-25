// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { Badge, Button } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { useFoldBody } from "./focuscard.fold";
import type { FocusMore, FocusSnooze, FocusStep } from "./focuscard.steps";
import { usePeek } from "./peek";
import { badgeTone } from "./readingtone";
import { useTooltip } from "./tooltip";
import { Voice } from "./voice";

/** What the card says behind its face: why Margince raises the step, and the
 *  driver a step's fact took the place of. */
export type FocusBehind = Readonly<{ why?: ReactNode; driver?: ReactNode }>;

/**
 * The step in the slot: its line, what the reader needs before they act, and
 * its verbs. A step that states a fact has no line here, since the status line
 * says it. `behind` is given on a card with no Breakdown to hold it, and is
 * plain there, since the face holds one bubble. `voiced` gives that bubble to
 * open work, when the status line leaves it free.
 */
export function LeadStep({
  step,
  statement,
  more,
  behind,
  voiced,
  others,
}: Readonly<{
  step: FocusStep;
  statement?: string;
  more?: FocusMore;
  behind?: FocusBehind;
  voiced: boolean;
  others: readonly FocusStep[];
}>) {
  const said =
    step.says === "fact" || (step.titleInVerb && step.action && !statement);
  const text = !said || hasText(step, behind);
  const verbs = { step, statement, hideVerbs: Boolean(statement), more };
  const acts = text || hasVerbs(verbs);
  if (!acts && others.length === 0) {
    return null;
  }
  return (
    <div className="focus-card-step">
      {acts && (
        <div className="focus-card-move-body">
          {text && (
            <div className="focus-card-move-text">
              {!said && (
                <p className="focus-card-move">
                  <StepTitle step={step} voiced={voiced} />
                  <LateBadge late={step.late} />
                </p>
              )}
              <StepText step={step} />
              {behind?.why && (
                <span className="focus-card-sub">{behind.why}</span>
              )}
              {behind?.driver && (
                <span className="focus-card-sub">{behind.driver}</span>
              )}
            </div>
          )}
          <StepVerbs {...verbs} />
        </div>
      )}
      <OtherSteps steps={others} statement={statement} />
    </div>
  );
}

function hasText(step: FocusStep, behind?: FocusBehind): boolean {
  return Boolean(
    step.detail || step.sub || step.insight || behind?.why || behind?.driver,
  );
}

function StepTitle({
  step: { title, says },
  voiced = false,
}: Readonly<{ step: FocusStep; voiced?: boolean }>) {
  if (says === "suggestion") {
    return (
      <Voice as="span" kind="suggestion">
        {title}
      </Voice>
    );
  }
  return says === "fact" || voiced ? (
    <Voice inline>{title}</Voice>
  ) : (
    <span>{title}</span>
  );
}

/** How late the step is, after its words wherever they stand. */
export function LateBadge({ late }: Readonly<Pick<FocusStep, "late">>) {
  return late ? (
    <Badge job="status" tone={badgeTone(late.tone)}>
      {late.label}
      {late.on && <span className="focus-card-late-on"> {late.on}</span>}
    </Badge>
  ) : null;
}

function StepText({ step }: Readonly<{ step: FocusStep }>) {
  return (
    <>
      {step.detail && (
        <span className="focus-card-detail" title={step.detail}>
          {step.detail}
        </span>
      )}
      {(step.sub || step.insight) && (
        <span className="focus-card-sub">
          {step.sub}
          {step.insight && (
            <>
              {" "}
              <span className="focus-card-insight">{step.insight}</span>
            </>
          )}
        </span>
      )}
    </>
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
                <StepRow step={other} statement={statement} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

// A step behind "+N more": its reason stays in the row, since the Breakdown
// speaks for the step in the slot alone.
function StepRow({
  step,
  statement,
}: Readonly<{ step: FocusStep; statement?: string }>) {
  return (
    <div className="focus-card-row">
      <div className="focus-card-move-text">
        <p className="focus-card-row-title">
          <StepTitle step={step} />
          <LateBadge late={step.late} />
        </p>
        <StepText step={step} />
        {step.why && <span className="focus-card-sub">{step.why}</span>}
      </div>
      <StepVerbs step={step} hideVerbs={Boolean(statement)} />
    </div>
  );
}

type Verbs = Readonly<{
  step: FocusStep;
  statement?: string;
  hideVerbs: boolean;
  more?: FocusMore;
}>;

function hasVerbs({ step, statement, hideVerbs, more }: Verbs): boolean {
  return Boolean(
    statement ||
      step.open ||
      (!hideVerbs && step.action) ||
      step.snooze ||
      more?.count,
  );
}

// A reader who may not take the verbs gets the statement in their place. The
// verbs that only open a place and the set-aside stay: neither writes a record.
function StepVerbs(verbs: Verbs) {
  const t = useT();
  if (!hasVerbs(verbs)) {
    return null;
  }
  const { step, statement, hideVerbs, more } = verbs;
  const action = hideVerbs ? undefined : step.action;
  const { open, snooze } = step;
  const counted = more && more.count > 0 ? more : undefined;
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
