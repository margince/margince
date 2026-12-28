// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { lazyBehindPage } from "../components/lazywhenasked";
import {
  type HostedEmailProps,
  type HostedTaskProps,
  type HostedWindows,
  HostedWindowsProvider,
} from "../lib/hostedwindows";

const OpenEmailDrawer = lazyBehindPage<HostedEmailProps>(
  async () => ({
    default: (await import("../features/mail/openemaildrawer")).OpenEmailDrawer,
  }),
  (props) => props.activityId !== null,
);
const TaskDetailModal = lazyBehindPage<HostedTaskProps>(
  async () => {
    const { TaskDetailModal: Modal } = await import(
      "../features/worklist/taskdetailmodal"
    );
    return {
      default: ({ activityId, ...props }) =>
        activityId === null ? null : (
          <Modal {...props} activityId={activityId} />
        ),
    };
  },
  (props) => props.activityId !== null,
);

// Render functions the caller calls, not components it draws, so they hold no
// hooks; the lazy windows hold them.
const HOSTED: HostedWindows = {
  task: (props) => <TaskDetailModal {...props} />,
  email: (props) => <OpenEmailDrawer {...props} />,
};

/** The task window and the email drawer for every shared part under the shell. */
export function WindowHost({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <HostedWindowsProvider windows={HOSTED}>{children}</HostedWindowsProvider>
  );
}
