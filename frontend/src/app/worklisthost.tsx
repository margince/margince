// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  type HostedWorklist,
  HostedWorklistProvider,
} from "../components/hostedworklist";
import { lazyBehindPage } from "../components/lazywhenasked";
import { lazy } from "../i18n/lazy";
import { useUrlParams } from "../lib/urlstate";
import { drawerOpen } from "../lib/worklistrouting";

const details = () => import("../features/worklist/taskdetailmodal");

const WorklistScreen = lazy<Readonly<{ embedded: boolean }>>(async () => ({
  default: (await import("../features/worklist/worklist")).WorklistScreen,
}));
const ItemDetailModal = lazy(async () => ({
  default: (await details()).ItemDetailModal,
}));
const MeetingDetailModal = lazy(async () => ({
  default: (await details()).MeetingDetailModal,
}));
const ActivityDetailModal = lazy(async () => ({
  default: (await details()).ActivityDetailModal,
}));
const TaskDetailPane = lazy(async () => ({
  default: (await details()).TaskDetailPane,
}));
const WorklistDetailPane = lazy(async () => ({
  default: (await details()).WorklistDetailPane,
}));

const BriefQueue = lazyBehindPage<Readonly<{ open: boolean }>>(
  async () => ({
    default: (await import("../features/brief/brief.queue")).BriefQueue,
  }),
  (props) => props.open,
);

function Drawer() {
  const [params] = useUrlParams();
  return <BriefQueue open={drawerOpen(params)} />;
}

const HOSTED: HostedWorklist = {
  list: () => <WorklistScreen embedded />,
  item: (props) => <ItemDetailModal {...props} />,
  meeting: (props) => <MeetingDetailModal {...props} />,
  activity: (props) => <ActivityDetailModal {...props} />,
  taskPane: (props) => <TaskDetailPane {...props} />,
  itemPane: (props) => <WorklistDetailPane {...props} />,
  drawer: () => <Drawer />,
};

/** The Worklist's views for Home, and Home's Worklist drawer for a record page. */
export function WorklistHost({ children }: Readonly<{ children: ReactNode }>) {
  return (
    <HostedWorklistProvider worklist={HOSTED}>
      {children}
    </HostedWorklistProvider>
  );
}
