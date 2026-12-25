// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryClient, useQueryClient } from "@tanstack/react-query";
import {
  type Toast,
  type ToastAction,
  undoAction,
  useToast,
} from "../design-system/toast";
import { useT } from "../i18n";
import { problemMessageOf } from "./problem";
import { holdSeat, SeatChangedError } from "./session";

/**
 * An `undoAction` whose write lands in the reader's own state. A toast can
 * outlive the session it was shown in, and the write goes to whoever is signed
 * in. So the press asks first, and does nothing for another seat.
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
      });
    });
  };
  return undoAction(label, press);
}

export function useSeatUndo(): (
  label: string,
  write: () => void,
) => ToastAction {
  const queryClient = useQueryClient();
  const toast = useToast();
  const t = useT();
  return (label, write) => seatUndo({ queryClient, toast, t }, label, write);
}
