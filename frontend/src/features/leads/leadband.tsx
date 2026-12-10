// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { leadWriteKeys } from "../../lib/leadkeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import type { LeadWriter } from "./leads";
import { type LeadEnding, leadEnding } from "./leadstanding";

type Lead = components["schemas"]["Lead"];

const TERMINAL_SENTENCE: Record<LeadEnding, MessageKey> = {
  merged: "lead.terminalMerged",
  archived: "lead.terminalArchived",
  promoted: "lead.terminalPromoted",
  disqualified: "lead.terminalDisqualified",
};

// The one sentence this page says about the lead taking no changes, with the
// ending it names. A live lead that is somebody else's prints the writer's
// own sentence instead.
//
// Every control the closure refuses points at the element that carries it by
// id. A screen reader reaches it from each of them without the sentence being
// printed beside all six.
export function terminalSentence(
  lead: Lead,
  writer: LeadWriter,
  t: ReturnType<typeof useT>,
): string | undefined {
  if (!writer.readOnlyReason) {
    return undefined;
  }
  const ending = leadEnding(lead);
  return ending ? t(TERMINAL_SENTENCE[ending]) : writer.readOnlyReason;
}

// The band under the strip: a write the lead refused. A lead not this reader's
// says so in the View only pill, and a closed lead on its Focus card.
// RecordView draws a band for anything it is handed, so nothing to say is
// `undefined`, never an empty fragment.
export function leadBand({
  writer,
}: Readonly<{ writer: LeadWriter }>): ReactNode | undefined {
  // The owner's write is not read here: its dialog states its own refusal.
  const refusal = writer.patch.error;
  if (!refusal) {
    return undefined;
  }
  // The page's one write serves both columns and every tab, so what it
  // REFUSES is stated where both are visible.
  return <WriteRefused titleKey="lead.writeRefused" error={refusal} />;
}

/**
 * ReopenAction puts a disqualified lead back on the open ladder.
 *
 * The page could say "Disqualified: <reason>" and could not offer the way
 * back. A judgement that somebody is not worth pursuing is exactly the kind
 * that changes — the budget arrives, the champion returns — and with no way
 * back the operator re-keys the lead, which loses its history and its score
 * along with its reason.
 *
 * No reason field, unlike the demote beside it. The demote asks for one
 * because it unwinds a contact and a reader of that trail needs to know why;
 * reopening restores a status the trail already holds, and there is nothing a
 * caller could say that the server does not read for itself.
 */
export function ReopenAction({ lead }: Readonly<{ lead: Lead }>) {
  const t = useT();
  const id = lead.id;
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const reopen = useMutation({
    mutationFn: async () => {
      return unwrap(
        await api.POST("/leads/{id}/reopen", {
          params: { path: { id } },
        }),
        t,
      );
    },
    onSuccess: () => {
      for (const key of leadWriteKeys(id)) {
        queryClient.invalidateQueries({ queryKey: key });
      }
      setOpen(false);
    },
  });
  // The server asks for both grants, since reopening un-archives the row. An
  // archived lead is never `writable`, so that flag cannot be this gate.
  const mayUpdate = useCanWrite("lead", "update");
  const mayUnarchive = useCanWrite("lead", "delete");
  const close = () => {
    setOpen(false);
    reopen.reset();
  };
  // The promoted closure is the demote's to reverse.
  if (
    !lead.archived_at ||
    lead.status !== "disqualified" ||
    !mayUpdate ||
    !mayUnarchive
  ) {
    return null;
  }
  return (
    <>
      <Button action="reopen" onClick={() => setOpen(true)}>
        {t("lead.reopen")}
      </Button>
      <ConfirmModal
        open={open}
        onClose={close}
        title={t("lead.reopenDialog")}
        confirmLabel={t("lead.reopenConfirm")}
        onConfirm={() => reopen.mutate()}
        pending={reopen.isPending}
        error={reopen.isError ? problemMessageOf(reopen.error, t) : undefined}
      >
        <p className="t-body">{t("lead.reopenExplain")}</p>
      </ConfirmModal>
    </>
  );
}
