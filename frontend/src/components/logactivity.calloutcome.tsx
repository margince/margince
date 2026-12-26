// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import { type Choice, ChoiceList } from "../design-system/choicelist";
import { type Translator, useT } from "../i18n";
import {
  type ActivityDraft,
  CALL_OUTCOMES,
  type CallOutcome,
} from "../lib/activitybody";
import { CALL_OUTCOME_LABEL } from "../lib/calloutcome";
import type { EntityKind } from "../lib/entity";
import { labelFor } from "../lib/labelfor";
import { owesFirstReply } from "../lib/leadassessment";
import { leadKey } from "../lib/leadkeys";
import { unwrap } from "../lib/problem";

/**
 * How the call ended, picked with one click. On a lead still waiting for its
 * first reply, a line under the answers says what the picked one does to it.
 */
export function CallOutcomeField({
  draft,
  entityType,
  entityId,
  onChange,
}: Readonly<{
  draft: Pick<ActivityDraft, "kind" | "callOutcome">;
  entityType?: EntityKind;
  entityId?: string;
  onChange: (patch: Pick<ActivityDraft, "callOutcome">) => void;
}>) {
  const t = useT();
  if (draft.kind !== "call") return null;
  // "No outcome" first: the question always holds an answer, and a call saved
  // without an outcome is a whole call.
  const choices: Choice<CallOutcome | "">[] = [
    { value: "", label: t("log.callOutcomeNone") },
    ...CALL_OUTCOMES.map((outcome) => ({
      value: outcome,
      label: t(labelFor(CALL_OUTCOME_LABEL, outcome)),
    })),
  ];
  return (
    <div className="field">
      <ChoiceList
        legend={t("log.callOutcome")}
        layout="row"
        choices={choices}
        value={draft.callOutcome}
        onChange={(callOutcome) => onChange({ callOutcome })}
      />
      {entityType === "lead" && entityId && (
        <LeadReplyNote leadId={entityId} outcome={draft.callOutcome} />
      )}
    </div>
  );
}

function LeadReplyNote({
  leadId,
  outcome,
}: Readonly<{ leadId: string; outcome: CallOutcome | "" }>) {
  const t = useT();
  const { data: lead } = useQuery({
    queryKey: leadKey(leadId),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/leads/{id}", {
          signal,
          params: { path: { id: leadId } },
        }),
      ),
  });
  if (!lead || !owesFirstReply(lead)) return null;
  // The region stands before and after its words, so each change is read out.
  return (
    <p className="t-caption" role="status">
      {replyNote(outcome, t)}
    </p>
  );
}

function replyNote(outcome: CallOutcome | "", t: Translator) {
  switch (outcome) {
    case "":
      return t("log.callOutcomeAnswers");
    case "reached":
    case "put_through":
      return null;
    default:
      return t("log.callOutcomeReplyStays");
  }
}
