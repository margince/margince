// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ComponentProps, useId, useLayoutEffect, useRef } from "react";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { IconAction } from "../../design-system/iconaction";
import {
  ClipboardList,
  Lightbulb,
  type LineIcon,
  Milestone,
  Moon,
  Plus,
  Reply,
  Send,
  ShieldCheck,
  Split,
  Target,
  Timer,
} from "../../design-system/icons";
import { takesPress } from "../../design-system/pressable";
import { QuietVerbs } from "../../design-system/verbvolume";
import { Voice } from "../../design-system/voice";
import { WorkRow } from "../../design-system/workrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanMutate } from "../../lib/capability";
import { labelFor, valueFor } from "../../lib/labelfor";
import type { Company360 } from "./company360";
import { EvidenceSources } from "./evidencesources";
import "./companysuggestedsteps.css";

export type Suggestion = components["schemas"]["Company360Suggestion"];

type CreateTaskRequest = components["schemas"]["CreateTaskRequest"];

export type SuggestionAction = NonNullable<Suggestion["action"]>;

const KIND_ICONS: Record<Suggestion["kind"], LineIcon> = {
  no_reply: Send,
  stalled_deal: Timer,
  no_next_step: Milestone,
  lifecycle_conflict: Split,
  gone_dormant: Moon,
  commitment_unmet: ClipboardList,
  question_unanswered: Reply,
  risk_raised: ShieldCheck,
  need_raised: Target,
};

type OpeningKind = Exclude<SuggestionAction["kind"], "add_task">;

const OPENING_LABELS: Record<OpeningKind, MessageKey> = {
  draft_reply: "co.suggest.act.draftReply",
  open_deal: "co.suggest.act.openDeal",
};

// Only the reply makes the model write: its composer drafts on open.
const OPENING_VARIANT: Record<OpeningKind, "ai" | "ghost"> = {
  draft_reply: "ai",
  open_deal: "ghost",
};

/**
 * The names this page already holds, for citations the server could not name.
 *
 * The writer names a record when it had the name at hand; nothing invents one.
 * But an account's own 360 holds its contacts and its deals. Printing "contact"
 * beside a reason, while the roster below names that contact, is the page
 * failing to read itself. Only records this view carries are named; anything
 * else answers undefined and falls back to the kind.
 */
export function recordNamesIn(view?: Company360) {
  const names = new Map<string, string>();
  for (const contact of view?.contacts?.data ?? []) {
    names.set(`contact:${contact.contact_id}`, contact.full_name);
  }
  for (const deal of view?.deals?.data ?? []) {
    names.set(`deal:${deal.deal_id}`, deal.name);
  }
  const company = view?.company;
  if (company) {
    names.set(`company:${company.id}`, company.display_name);
  }
  return (entityType: string, entityId: string) =>
    names.get(`${entityType}:${entityId}`);
}

/**
 * The task a suggestion can become. The server prepared the body; without one
 * there is no verb, because a press that posted nothing would do nothing.
 */
function taskBodyOf({
  action,
  task,
}: Suggestion): CreateTaskRequest | undefined {
  if (action?.kind !== "add_task") return task;
  return action.blocked_reason ? undefined : (task ?? action.task ?? undefined);
}

/** The first live control of the row after `row`, else of the row before. */
function neighbourVerb(row: Element | null): HTMLElement | null {
  const beside = row?.nextElementSibling ?? row?.previousElementSibling;
  const controls = beside?.querySelectorAll<HTMLElement>("a[href], button");
  return [...(controls ?? [])].find(takesPress) ?? null;
}

/** One suggestion: the ask in its bubble, why, what it rests on, and its verbs. */
export function SuggestedStep({
  suggestion,
  adding,
  added,
  onAddTask,
  onPerform,
  defer,
  ...basis
}: Readonly<{
  suggestion: Suggestion;
  /** This row's task is being written. Another row's write leaves it free. */
  adding: boolean;
  /** Its task was made and the row could not leave: a second press would make another. */
  added: boolean;
  /** Absent for a reader who may not file a task on the company. */
  onAddTask?: (suggestion: Suggestion, body: CreateTaskRequest) => void;
  /** Opens what lies above the section: the composer, the deal's page. */
  onPerform: (action: SuggestionAction) => void;
  defer: { onDefer: () => void; pending?: boolean };
}> &
  Omit<ComponentProps<typeof EvidenceSources>, "evidence" | "said" | "dated">) {
  const t = useT();
  const askId = useId();
  const verbs = useRef<HTMLSpanElement>(null);
  const row = useRef<Element | null>(null);
  useLayoutEffect(() => {
    row.current = verbs.current?.closest("li") ?? null;
  });
  useFocusHandoff(verbs, () => neighbourVerb(row.current));
  const mayWrite = useCanMutate();
  const { action, kind, reason } = suggestion;
  const ask = suggestion.title ?? t(`co.suggest.kind.${kind}`);
  // The server blocks an action for this reader's seat or role alone.
  const opening =
    action &&
    action.kind !== "add_task" &&
    !action.blocked_reason &&
    (mayWrite || action.kind === "open_deal")
      ? { action, kind: action.kind }
      : undefined;
  const body = taskBodyOf(suggestion);
  const add = onAddTask && body && (() => onAddTask(suggestion, body));
  return (
    <WorkRow
      mark={{
        icon: valueFor(KIND_ICONS, kind, Lightbulb),
        tone: "ai",
        label: t("co.suggest.byline"),
      }}
      title={
        <Voice inline id={askId}>
          {ask}
        </Voice>
      }
      actions={
        (mayWrite || opening) && (
          <QuietVerbs>
            {/* ds:ignore display: contents, the row spaces the verbs */}
            <span className="co-suggest-verbs" ref={verbs}>
              {opening && (
                <Button
                  variant={valueFor(OPENING_VARIANT, opening.kind, "ghost")}
                  aria-describedby={askId}
                  onClick={() => onPerform(opening.action)}
                >
                  {t(labelFor(OPENING_LABELS, opening.kind))}
                </Button>
              )}
              {add && !opening && (
                <Button
                  variant="primary"
                  aria-describedby={askId}
                  reason={added ? t("tasks.added") : undefined}
                  pending={adding}
                  onClick={add}
                >
                  <Plus aria-hidden="true" />
                  {t("co.suggest.act.addTask")}
                </Button>
              )}
              {add && opening && (
                <IconAction
                  variant="bare"
                  icon={<Plus aria-hidden="true" />}
                  label={t("tasks.addAsNamed", { title: ask })}
                  reason={added ? t("tasks.added") : undefined}
                  pending={adding}
                  onClick={add}
                />
              )}
              {mayWrite && (
                <IconAction
                  variant="bare"
                  action="dismiss"
                  label={t("record.setAside.verbNamed", { title: ask })}
                  pending={defer.pending}
                  onClick={defer.onDefer}
                />
              )}
            </span>
          </QuietVerbs>
        )
      }
    >
      <div className="co-suggest-case">
        <span>{reason}</span>
        <EvidenceSources
          {...basis}
          evidence={suggestion.evidence}
          said={`${ask}\n${reason}`}
          dated={
            suggestion.due_at && suggestion.due_precision
              ? { at: suggestion.due_at, precision: suggestion.due_precision }
              : undefined
          }
        />
      </div>
    </WorkRow>
  );
}
