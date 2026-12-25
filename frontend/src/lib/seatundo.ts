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

/**
 * An `undoAction` whose write lands in the reader's own state. A toast can
 * outlive the session it was shown in, and the write goes to whoever is signed
 * in. So the press asks first, and does nothing for another seat. A Retry in its
 * place ends with `until`, as the message it replaces does.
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
  until?: ToastOptions["until"],
): ToastAction {
  const checkSeat = holdSeat(queryClient);
  const press = () => {
    void checkSeat().then(write, (error: unknown) => {
      if (error instanceof SeatChangedError) return;
      // The press took the only way back off screen, so the refusal carries it.
      toast.show(problemMessageOf(error, t), {
        tone: "danger",
        sticky: true,
        action: undoAction(t("common.retry"), press),
        until,
      });
    });
  };
  return undoAction(label, press);
}

export function useSeatUndo(): (
  label: string,
  write: () => void,
  until?: ToastOptions["until"],
) => ToastAction {
  const queryClient = useQueryClient();
  const toast = useToast();
  const t = useT();
  return (label, write, until) =>
    seatUndo({ queryClient, toast, t }, label, write, until);
}
