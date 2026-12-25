// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import {
  type Toast,
  type ToastAction,
  type ToastOptions,
  undoAction,
  useToast,
} from "../design-system/toast";
import { useT } from "../i18n";
import { problemMessageOf } from "./problem";
import { holdSeat, SeatChangedError } from "./session";

type RetryLife = Pick<ToastOptions, "sticky" | "until">;

/** The newest choice that got an Undo, for each toast region. */
const newestChoice = new WeakMap<Toast, symbol>();

/**
 * An `undoAction` whose write lands in the reader's own state. A toast can
 * outlive the session it was shown in, and the write goes to whoever is signed
 * in. So the press asks first, and does nothing for another seat.
 *
 * A check that fails offers a Retry, which ends as an Undo does. After a newer
 * choice it offers none, as it could take that choice back. A `sticky` one is
 * always offered: its caller answers for what a late press does.
 */
export function seatUndo(
  {
    queryClient,
    toast,
    t,
  }: Readonly<{
    queryClient: QueryClient;
    toast: Toast;
    t: ReturnType<typeof useT>;
  }>,
  label: string,
  write: () => void,
  retry?: RetryLife,
): ToastAction {
  const checkSeat = holdSeat(queryClient);
  const choice = Symbol(label);
  newestChoice.set(toast, choice);
  const press = () => {
    void checkSeat().then(write, (error: unknown) => {
      if (error instanceof SeatChangedError) return;
      // The press took the only way back off screen, so the refusal carries it.
      const offered = retry?.sticky || newestChoice.get(toast) === choice;
      toast.show(problemMessageOf(error, t), {
        ...retry,
        tone: "danger",
        action: offered ? undoAction(t("common.retry"), press) : undefined,
      });
    });
  };
  return undoAction(label, press);
}

export function useSeatUndo(): (
  label: string,
  write: () => void,
  retry?: RetryLife,
) => ToastAction {
  const queryClient = useQueryClient();
  const toast = useToast();
  const t = useT();
  return (label, write, retry) =>
    seatUndo({ queryClient, toast, t }, label, write, retry);
}
