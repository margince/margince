// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { lazyBehindPage, lazyWhenAsked } from "../components/lazywhenasked";
import { lazy } from "../i18n/lazy";
import {
  type HostedDecisionProps,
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

const approvals = () => import("../features/automations/approvaldrawer");
// A list draws one per row, so its code waits for the first press.
const DecisionDrawer = lazyWhenAsked<HostedDecisionProps>(
  async () => ({ default: (await approvals()).ApprovalDecisionDrawer }),
  (props) => props.open,
);
const DecisionCard = lazy(async () => ({
  default: (await approvals()).ApprovalDecision,
}));

// Render functions the caller calls, not components it draws, so they hold no
// hooks; the lazy windows hold them.
const HOSTED: HostedWindows = {
  task: (props) => <TaskDetailModal {...props} />,
  email: (props) => <OpenEmailDrawer {...props} />,
  decision: (props) => <DecisionDrawer {...props} />,
  decisionCard: (approvalId) => (
    <Suspense fallback={null}>
      <DecisionCard approvalId={approvalId} />
    </Suspense>
  ),
};

/** The windows of other features, for every page and shared part under the shell. */
export function WindowHost({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <HostedWindowsProvider windows={HOSTED}>{children}</HostedWindowsProvider>
  );
}
