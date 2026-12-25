// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useIsMutating,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import {
  useBounceSendAgain,
  useNoticeRead,
} from "../../components/taskactions";
import { Button } from "../../design-system/atoms";
import { FieldEditDialog } from "../../design-system/fieldeditdialog";
import { InlineTextControl } from "../../design-system/inlinetext";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { invalidateApprovalViews } from "../../lib/approvals.queries";
import { unwrap } from "../../lib/problem";
import { type WorklistItem, worklistKey } from "./worklist.queries";

// The rows the reader answers where they stand. A notice and an approved change
// that did not run leave the list once seen. A bounced message is sent again to
// a corrected address.

/**
 * Saying the failure has been seen, so it leaves this reader's list. It names
 * the failure the reader saw: one recorded since is refused, and stays.
 */
export function useApprovalFailureAcknowledge(
  invalidateKeys: readonly QueryKey[],
) {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationKey: SEEN_KEY,
    mutationFn: async (seen: { id: string; failedAt: string }) => {
      unwrap(
        await api.POST("/approvals/{id}/failure-acknowledgement", {
          params: { path: { id: seen.id } },
          body: { failed_at: seen.failedAt },
        }),
        t,
      );
    },
    // Settled either way: a refusal means a newer failure, which the list
    // must show.
    onSettled: () => {
      for (const queryKey of invalidateKeys) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

/**
 * Approving the change once more, which runs the work it released again. The
 * server accepts this only for an approval whose work never ran.
 */
export function useApprovalRetry() {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationKey: RETRY_KEY,
    mutationFn: async (id: string) => {
      unwrap(
        await api.POST("/approvals/{id}/approve", {
          params: { path: { id } },
        }),
        t,
      );
    },
    // Settled either way: a retry that fails again moves the failure's time,
    // and the list must show the new one.
    //
    // Through the shared invalidator rather than a key list of its own. A
    // retry that succeeds changes the approval, and its own read is keyed
    // `["approval", id]`, which no prefix of `["approvals"]` reaches.
    onSettled: () => invalidateApprovalViews(queryClient),
  });
}

// A failed approval's two verbs. The row's id is the approval's, which both
// endpoints take. Each waits while the other's request is out: `disabled` on
// its own would drop the keyboard focus.
const RETRY_KEY = ["approval-retry"] as const;
const SEEN_KEY = ["approval-failure-seen"] as const;

export function ApprovalRetry({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const toast = useToast();
  const retry = useApprovalRetry();
  const seeing = useIsMutating({
    mutationKey: SEEN_KEY,
    predicate: ({ state }) => namesApproval(state.variables, item.id),
  });
  return (
    <Button
      action="retry"
      pending={retry.isPending}
      disabled={seeing > 0}
      onClick={() =>
        retry.mutate(item.id, {
          onSuccess: () => toast.show(t("worklist.verb.approvalRetried")),
          onError: () =>
            toast.show(t("worklist.verb.approvalRetryFailed"), {
              tone: "danger",
            }),
        })
      }
    >
      {t("worklist.verb.retry")}
    </Button>
  );
}

/** Says the failure was seen. `failedAt` is the failure the reader is shown. */
export function ApprovalFailureSeen({
  item,
  failedAt,
}: Readonly<{ item: WorklistItem; failedAt: string }>) {
  const t = useT();
  const toast = useToast();
  const acknowledge = useApprovalFailureAcknowledge([worklistKey]);
  const retrying = useIsMutating({
    mutationKey: RETRY_KEY,
    predicate: ({ state }) => state.variables === item.id,
  });
  return (
    <Button
      action="markRead"
      pending={acknowledge.isPending}
      disabled={retrying > 0}
      onClick={() =>
        acknowledge.mutate(
          { id: item.id, failedAt },
          {
            onError: () =>
              toast.show(t("worklist.verb.acknowledgeFailed"), {
                tone: "danger",
              }),
          },
        )
      }
    >
      {t("worklist.verb.acknowledge")}
    </Button>
  );
}

const namesApproval = (sent: unknown, id: string) =>
  typeof sent === "object" && sent !== null && "id" in sent && sent.id === id;

// A notice's one verb: the reader has seen it, and it leaves the lane.
// Settled here rather than routed as a link. The mutation is the notice's own
// read endpoint, and no other screen answers "I've seen this".
export function NoticeAcknowledge({ id }: Readonly<{ id: string }>) {
  const t = useT();
  const toast = useToast();
  const acknowledge = useNoticeRead([worklistKey]);
  return (
    <Button
      action="markRead"
      pending={acknowledge.isPending}
      onClick={() =>
        acknowledge.mutate(id, {
          // A rejected read leaves the button idle, which looks like a click
          // that did nothing. Without the toast the reader has no reason to
          // try again.
          onError: () =>
            toast.show(t("worklist.verb.acknowledgeFailed"), {
              tone: "danger",
            }),
        })
      }
    >
      {t("worklist.verb.acknowledge")}
    </Button>
  );
}

// A bounced message's one verb. The reader types the corrected address and the
// server sends the same message to it, so the dialog asks for nothing else.
// What the send refuses (consent withdrawn, a suppression, a seat that may not
// send) comes back as the server's own sentence on the address field.
export function BounceSendAgain({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const toast = useToast();
  const send = useBounceSendAgain([worklistKey]);
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        action="send"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        {t("worklist.verb.sendAgain")}
      </Button>
      <FieldEditDialog
        open={open}
        label={t("worklist.verb.sendAgainAddress")}
        hint={t("worklist.verb.sendAgainHint")}
        value=""
        absent
        settle={(draft) => draft.trim()}
        onClose={() => setOpen(false)}
        onSave={async (address) => {
          await send.mutateAsync({ id: item.id, address });
          toast.show(t("worklist.verb.sentAgain"));
        }}
      >
        {(field) => <InlineTextControl field={field} type="email" />}
      </FieldEditDialog>
    </>
  );
}
