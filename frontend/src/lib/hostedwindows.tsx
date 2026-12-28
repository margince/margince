// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import type { components } from "../api/schema";
import type { EmailFocus } from "./openemail";
import type { TaskUpdate } from "./taskwrite.types";

/** What the task window is handed by the page or button that opens it. */
export type HostedTaskProps = Readonly<{
  /** The task to show; null draws nothing. */
  activityId: string | null;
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
  /** Where the drawer opens in the message. */
  focus?: EmailFocus;
  /** A reply left the drawer, for a page whose own list the send changes. */
  onReplySent?: () => void;
  /** The caller's live read of the message, so the drawer reads it no second time. */
  activity?: components["schemas"]["Activity"];
}>;

/**
 * The windows the shell draws for a page or a shared part, which do not import
 * the feature that owns them. Each is a render function: the caller draws the
 * window in its own place and keeps its state. Drawn closed, its code loads.
 * The host is `WindowHost` in `app/windowhost.tsx`.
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

/** The email drawer, for a page that keeps one. Nothing where no shell hosts it. */
export function HostedEmail(props: HostedEmailProps) {
  return useHostedWindows()?.email(props) ?? null;
}

/** The task window, for a page that opens tasks. Nothing where no shell hosts it. */
export function HostedTask(props: HostedTaskProps) {
  return useHostedWindows()?.task(props) ?? null;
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
