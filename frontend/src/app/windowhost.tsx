// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { lazy } from "../i18n/lazy";
import {
  type HostedEmailProps,
  type HostedTaskProps,
  type HostedWindows,
  HostedWindowsProvider,
} from "../lib/hostedwindows";

// Not held back until asked: a page that draws a closed window loads its code
// behind the page, so the first press opens it with no wait.
const OpenEmailDrawer = lazy<HostedEmailProps>(async () => ({
  default: (await import("../features/mail/openemaildrawer")).OpenEmailDrawer,
}));
const TaskDetailModal = lazy<HostedTaskProps>(async () => {
  const { TaskDetailModal: Modal } = await import(
    "../features/worklist/taskdetailmodal"
  );
  return {
    default: ({ activityId, ...props }) =>
      activityId === null ? null : <Modal {...props} activityId={activityId} />,
  };
});

// Render functions the caller calls, not components it draws, so they hold no
// hooks; the lazy windows hold them.
const HOSTED: HostedWindows = {
  task: (props) => (
    <Suspense fallback={null}>
      <TaskDetailModal {...props} />
    </Suspense>
  ),
  email: (props) => (
    <Suspense fallback={null}>
      <OpenEmailDrawer {...props} />
    </Suspense>
  ),
};

/** The task window and the email drawer for every shared part under the shell. */
export function WindowHost({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <HostedWindowsProvider windows={HOSTED}>{children}</HostedWindowsProvider>
  );
}
