// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type ComponentProps,
  createContext,
  type ReactNode,
  useContext,
} from "react";
import type { WorklistItem } from "../lib/worklisttypes";
import type { TaskDetailPanel } from "./taskactions";
import type { TaskHomeLook } from "./taskdetail.home";

type RowDetailProps = Readonly<{ item: WorklistItem; onClose: () => void }>;

/** A task in a panel of the caller's own, with the row it was opened from. */
export type HostedTaskPaneProps = Omit<
  ComponentProps<typeof TaskDetailPanel>,
  "openerFor" | "why" | "home"
> &
  Readonly<{ item?: WorklistItem; home: TaskHomeLook }>;

/**
 * The Worklist's views that Home shows, and Home's Worklist drawer for a page
 * that opens it. The host is `WorklistHost` in `app/worklisthost.tsx`. All but
 * `drawer` suspend while their code loads, so the caller holds their place.
 */
export type HostedWorklist = Readonly<{
  /** The list itself, inside the caller's drawer. */
  list: () => ReactNode;
  /** What a row asks, in a drawer. */
  item: (props: RowDetailProps) => ReactNode;
  /** The meeting behind a row that asks for its outcome, in a drawer. */
  meeting: (props: RowDetailProps) => ReactNode;
  /** One activity by its id, in a drawer. */
  activity: (
    props: Readonly<{ activityId: string; onClose: () => void }>,
  ) => ReactNode;
  taskPane: (props: HostedTaskPaneProps) => ReactNode;
  /** Any other row's detail; `beside` holds the caller's own verbs. */
  itemPane: (
    props: Readonly<{ item: WorklistItem; beside?: ReactNode }>,
  ) => ReactNode;
  /** Home's Worklist drawer, which the address opens over any page. */
  drawer: () => ReactNode;
}>;

const HostedWorklistContext = createContext<HostedWorklist | null>(null);

/** The hosted views, or null where no shell hosts them. */
export function useHostedWorklist(): HostedWorklist | null {
  return useContext(HostedWorklistContext);
}

/** Home's Worklist drawer over a record. Nothing where no shell hosts it. */
export function HostedWorklistDrawer() {
  return useHostedWorklist()?.drawer() ?? null;
}

export function HostedWorklistProvider({
  worklist,
  children,
}: Readonly<{ worklist: HostedWorklist; children: ReactNode }>) {
  return (
    <HostedWorklistContext.Provider value={worklist}>
      {children}
    </HostedWorklistContext.Provider>
  );
}
