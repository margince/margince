// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import type { TaskUpdate } from "./taskwrite.types";

/** What the task window is handed by the button that opens it. */
export type HostedTaskProps = Readonly<{
  activityId: string;
  readOnly: boolean;
  onClose: () => void;
  /** The opener's own write, so a press in the window refreshes its page. */
  update: TaskUpdate;
}>;

/** What the email drawer is handed. It stays in the caller's tree while closed. */
export type HostedEmailProps = Readonly<{
  /** The message to show; null closes the drawer. */
  activityId: string | null;
  zone: string;
  onClose: () => void;
}>;

/**
 * The windows the shell draws for a shared part, which imports no feature.
 * Each is a render function: the caller draws the window in its own place and
 * keeps its state. The host is `WindowHost` in `app/windowhost.tsx`.
 */
export type HostedWindows = Readonly<{
  task: (props: HostedTaskProps) => ReactNode;
  email: (props: HostedEmailProps) => ReactNode;
}>;

const HostedWindowsContext = createContext<HostedWindows | null>(null);

/** The hosted windows, or null where no shell hosts them. */
export function useHostedWindows(): HostedWindows | null {
  return useContext(HostedWindowsContext);
}

export function HostedWindowsProvider({
  windows,
  children,
}: Readonly<{ windows: HostedWindows; children: ReactNode }>) {
  return (
    <HostedWindowsContext.Provider value={windows}>
      {children}
    </HostedWindowsContext.Provider>
  );
}
