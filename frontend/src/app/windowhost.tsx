// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { lazyWhenAsked } from "../components/lazywhenasked";
import { lazy } from "../i18n/lazy";
import {
  type HostedEmailProps,
  type HostedTaskProps,
  type HostedWindows,
  HostedWindowsProvider,
} from "../lib/hostedwindows";

const OpenEmailDrawer = lazyWhenAsked<HostedEmailProps>(
  async () => ({
    default: (await import("../features/mail/openemaildrawer")).OpenEmailDrawer,
  }),
  (props) => Boolean(props.activityId),
);
const TaskDetailModal = lazy<HostedTaskProps>(async () => ({
  default: (await import("../features/worklist/taskdetailmodal"))
    .TaskDetailModal,
}));

// Render functions the caller calls, not components it draws, so they hold no
// hooks; the lazy windows hold them.
const HOSTED: HostedWindows = {
  task: (props) => (
    <Suspense fallback={null}>
      <TaskDetailModal {...props} />
    </Suspense>
  ),
  email: (props) => <OpenEmailDrawer {...props} />,
};

/** The task window and the email drawer for every shared part under the shell. */
export function WindowHost({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <HostedWindowsProvider windows={HOSTED}>{children}</HostedWindowsProvider>
  );
}
