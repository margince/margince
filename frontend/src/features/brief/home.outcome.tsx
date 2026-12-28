// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useLayoutEffect, useRef, useState } from "react";
import { Button } from "../../design-system/atoms";
import { useFocusHandoff } from "../../design-system/focushandoff";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { type FormKind, OutcomeForm } from "./home.outcome.forms";
import { useRecordCallOutcome } from "./home.outcome.hooks";
import { CloseAsk } from "./home.outcome.receipt";
import { OUTCOME_WORD } from "./home.outcome.words";
import type {
  CallOutcome,
  OutcomeEntry,
  OutcomeTarget,
} from "./home.outcome.write";
import "./home.outcome.css";

type View = "list" | "reached" | FormKind;
type Proposal = Readonly<{ entry: OutcomeEntry; reason: string }>;
type Opener = Readonly<{ view: View; outcome: string }>;

/**
 * How the call ended, for a deal or a lead whose action is a call. A call
 * nobody answered is one press. A call that reached the buyer is two. The row
 * changes from the answer, and the receipt stays in the day's list.
 */
export function HomeOutcome({
  target,
  onRecorded,
}: Readonly<{ target: OutcomeTarget; onRecorded?: () => void }>) {
  const t = useT();
  const title = useId();
  const root = useRef<HTMLElement>(null);
  const record = useRecordCallOutcome(onRecorded);
  const [view, setView] = useState<View>("list");
  const [proposal, setProposal] = useState<Proposal | null>(null);
  const focus = useOutcomeFocus(root, view);
  const send = (entry: OutcomeEntry) =>
    !record.isPending &&
    record.mutate(
      { entry, name: target.name },
      {
        onSuccess: (answer) => {
          if (answer.status === "confirmation_needed") {
            const reason = answer.close_proposal?.reason ?? entry.text ?? "";
            setProposal({ entry, reason });
            return;
          }
          setProposal(null);
          setView("list");
          focus.after("no_answer");
        },
      },
    );
  const go = (next: View, opener: string) => {
    setView(next);
    focus.moved(next, view, opener);
  };
  return (
    <section ref={root} className="home-outcome" aria-labelledby={title}>
      <Heading size="small" as="h3" id={title} className="home-outcome-title">
        {t("home.outcome.title")}
      </Heading>
      {proposal ? (
        <CloseAsk
          name={target.name}
          reason={proposal.reason}
          pending={record.isPending}
          error={record.error}
          onClose={() => send({ ...proposal.entry, confirmed: true })}
          onKeep={() => setProposal(null)}
        />
      ) : view === "list" || view === "reached" ? (
        <OutcomeButtons
          reached={view === "reached"}
          lead={target.item.kind === "lead"}
          busy={
            record.isPending ? (record.variables?.entry.outcome ?? true) : false
          }
          failed={record.error}
          onView={go}
          onUnreached={(outcome) =>
            send({
              item: target.item,
              outcome,
              buyer_window_ends_at: target.windowEndsAt,
            })
          }
        />
      ) : (
        <OutcomeForm
          kind={view}
          item={target.item}
          companyId={target.companyId}
          contactId={target.contactId}
          pending={record.isPending}
          error={record.error}
          onSend={send}
          onCancel={() => {
            record.reset();
            focus.leaveForm(setView);
          }}
        />
      )}
    </section>
  );
}

/**
 * Where focus goes. Inside the panel, a button that goes away hands focus to
 * the button that replaces it. Leaving a form returns focus to the button that
 * opened it. When the deal leaves the queue and the panel goes, focus lands on
 * the heading of the item now shown.
 */
function useOutcomeFocus(
  root: React.RefObject<HTMLElement | null>,
  view: View,
) {
  const wanted = useRef<string | null>(null);
  const opener = useRef<Opener | null>(null);
  const heading = useRef<HTMLElement | null>(null);
  useLayoutEffect(() => {
    heading.current =
      root.current
        ?.closest(".home-focus-body")
        ?.querySelector<HTMLElement>(".work-detail-head h2") ?? null;
    if (wanted.current === null || (view !== "list" && view !== "reached"))
      return;
    root.current
      ?.querySelector<HTMLElement>(`[data-outcome="${wanted.current}"]`)
      ?.focus();
    wanted.current = null;
  });
  useFocusHandoff(root, () => heading.current);
  return {
    after: (outcome: string) => {
      wanted.current = outcome;
    },
    moved: (next: View, from: View, button: string) => {
      if (next === "reached") wanted.current = "back";
      else if (next === "list") wanted.current = button;
      else opener.current = { view: from, outcome: button };
    },
    leaveForm: (setView: (view: View) => void) => {
      wanted.current = opener.current?.outcome ?? "no_answer";
      setView(opener.current?.view ?? "list");
    },
  };
}

const REACHED_OUTCOMES = [
  "meeting_booked",
  "follow_up_set",
  "not_interested",
] as const;

/** The first group of outcomes, or after Reached the three that need a second press. */
function OutcomeButtons({
  reached,
  lead,
  busy,
  failed,
  onView,
  onUnreached,
}: Readonly<{
  reached: boolean;
  /** A lead has no company contacts, so it has no wrong contact. */
  lead: boolean;
  busy: CallOutcome | boolean;
  failed: unknown;
  onView: (view: View, opener: string) => void;
  onUnreached: (outcome: "no_answer" | "voicemail") => void;
}>) {
  const t = useT();
  const open = (view: View, outcome: CallOutcome) => (
    <Button
      key={outcome}
      variant="ghost"
      data-outcome={outcome}
      onClick={() => onView(view, outcome)}
    >
      {t(labelFor(OUTCOME_WORD, outcome))}
    </Button>
  );
  const unreached = (outcome: "no_answer" | "voicemail") => (
    <Button
      key={outcome}
      variant="ghost"
      data-outcome={outcome}
      pending={busy === outcome}
      onClick={() => onUnreached(outcome)}
    >
      {t(labelFor(OUTCOME_WORD, outcome))}
    </Button>
  );
  return (
    <div className="home-outcome-group">
      {reached ? (
        <>
          <Button
            variant="ghost"
            data-outcome="back"
            onClick={() => onView("list", "reached")}
          >
            {t("home.outcome.back")}
          </Button>
          {REACHED_OUTCOMES.map((outcome) => open(outcome, outcome))}
        </>
      ) : (
        <>
          {unreached("no_answer")}
          {unreached("voicemail")}
          {open("call_back_later", "call_back_later")}
          {!lead && open("wrong_contact", "wrong_contact")}
          <Button
            variant="ghost"
            data-outcome="reached"
            onClick={() => onView("reached", "reached")}
          >
            {t("home.outcome.reached")}
          </Button>
        </>
      )}
      {failed ? (
        <WriteRefused titleKey="home.outcome.failed" error={failed} />
      ) : null}
    </div>
  );
}
