// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import type { HomeDealRow } from "../../lib/homedeals";
import { labelFor } from "../../lib/labelfor";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { type FormKind, OutcomeForm } from "./home.outcome.forms";
import { CloseAsk } from "./home.outcome.receipt";
import { OUTCOME_WORD } from "./home.outcome.words";
import {
  buyerWindowOf,
  type CallOutcome,
  type CallOutcomeResult,
  type OutcomeEntry,
  useRecordCallOutcome,
} from "./home.outcome.write";
import { rememberOutcome } from "./home.outcomelog";
import "./home.outcome.css";

type View = "list" | "reached" | FormKind;
type Proposal = Readonly<{ entry: OutcomeEntry; reason: string }>;

/**
 * How the call ended, for a deal whose action is a call. A call nobody
 * answered is one press. A call that reached the buyer is two. The row changes
 * from the answer, and the receipt stays in the day's list.
 */
export function HomeOutcome({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const t = useT();
  const zone = useViewerZone();
  const seat = useViewerId();
  const title = useId();
  const record = useRecordCallOutcome();
  const [view, setView] = useState<View>("list");
  const [proposal, setProposal] = useState<Proposal | null>(null);
  const send = (entry: OutcomeEntry) =>
    record.mutate(entry, {
      onSuccess: (answer) => {
        if (answer.status === "confirmation_needed") {
          const reason = answer.close_proposal?.reason ?? entry.text ?? "";
          setProposal({ entry, reason });
          return;
        }
        keepReceipt(seat, zone, deal, entry, answer);
        setProposal(null);
        setView("list");
      },
    });
  return (
    <section className="home-outcome" aria-labelledby={title}>
      <Heading size="small" as="h3" id={title} className="home-outcome-title">
        {t("home.outcome.title")}
      </Heading>
      {proposal ? (
        <CloseAsk
          name={deal.name}
          reason={proposal.reason}
          pending={record.isPending}
          error={record.error}
          onClose={() => send({ ...proposal.entry, confirmed: true })}
          onKeep={() => setProposal(null)}
        />
      ) : view === "list" || view === "reached" ? (
        <OutcomeButtons
          reached={view === "reached"}
          busy={record.isPending ? (record.variables?.outcome ?? true) : false}
          failed={record.error}
          onView={setView}
          onUnreached={(outcome) =>
            send({
              dealId: deal.id,
              outcome,
              buyer_window_ends_at: buyerWindowOf(deal.due),
            })
          }
        />
      ) : (
        <OutcomeForm
          kind={view}
          dealId={deal.id}
          companyId={deal.company?.id}
          contactId={deal.contact?.id}
          pending={record.isPending}
          error={record.error}
          onSend={send}
          onCancel={() => {
            record.reset();
            setView("list");
          }}
        />
      )}
    </section>
  );
}

const REACHED_OUTCOMES = [
  "meeting_booked",
  "follow_up_set",
  "not_interested",
] as const;

/** The first group of outcomes, or after Reached the three that need a second press. */
function OutcomeButtons({
  reached,
  busy,
  failed,
  onView,
  onUnreached,
}: Readonly<{
  reached: boolean;
  busy: CallOutcome | boolean;
  failed: unknown;
  onView: (view: View) => void;
  onUnreached: (outcome: "no_answer" | "voicemail") => void;
}>) {
  const t = useT();
  const open = (view: View, outcome: CallOutcome) => (
    <Button key={outcome} variant="ghost" onClick={() => onView(view)}>
      {t(labelFor(OUTCOME_WORD, outcome))}
    </Button>
  );
  const unreached = (outcome: "no_answer" | "voicemail") => (
    <Button
      key={outcome}
      variant="ghost"
      pending={busy === outcome}
      disabled={busy !== false}
      onClick={() => onUnreached(outcome)}
    >
      {t(labelFor(OUTCOME_WORD, outcome))}
    </Button>
  );
  return (
    <div className="home-outcome-group">
      {reached ? (
        <>
          <Button variant="ghost" onClick={() => onView("list")}>
            {t("home.outcome.back")}
          </Button>
          {REACHED_OUTCOMES.map((outcome) => open(outcome, outcome))}
        </>
      ) : (
        <>
          {unreached("no_answer")}
          {unreached("voicemail")}
          {open("call_back_later", "call_back_later")}
          {open("wrong_contact", "wrong_contact")}
          <Button variant="ghost" onClick={() => onView("reached")}>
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

function keepReceipt(
  seat: string | undefined,
  zone: string,
  deal: HomeDealRow,
  entry: OutcomeEntry,
  answer: CallOutcomeResult,
) {
  if (!answer.receipt) return;
  const unreached =
    entry.outcome === "no_answer" || entry.outcome === "voicemail";
  rememberOutcome(seat, zone, {
    call_id: answer.receipt.call_id,
    deal_id: deal.id,
    deal_name: deal.name,
    outcome: entry.outcome,
    at: new Date().toISOString(),
    ...(unreached
      ? {
          attempts: answer.attempts,
          next_at: answer.next_attempt_at ?? undefined,
          next_has_time: answer.next_attempt_has_time,
          propose_email: answer.propose_email,
          window_missed: answer.window_cannot_be_met,
        }
      : {}),
  });
}
