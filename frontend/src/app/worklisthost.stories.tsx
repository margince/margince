// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Suspense } from "react";
import {
  HostedWorklistDrawer,
  useHostedWorklist,
} from "../components/hostedworklist";
import { announceAddressChanged } from "../lib/router";
import { homeDeals, taskRow } from "../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { systemTask } from "../testing/systemtext.fixture";
import { WorklistHost } from "./worklisthost";

const TASK = taskRow("t1", "Send the promised rollout comparison");

function Shown({ view }: Readonly<{ view: "drawer" | "item" }>) {
  const worklist = useHostedWorklist();
  return view === "drawer" ? (
    <HostedWorklistDrawer />
  ) : (
    <Suspense fallback={null}>
      {worklist?.item({ item: TASK, onClose: () => {} })}
    </Suspense>
  );
}

const meta: Meta<typeof Shown> = {
  title: "Shell/Worklist host",
  component: Shown,
  beforeEach: ({ args }) => {
    const before = window.location.hash;
    window.location.hash =
      args.view === "drawer" ? "#/contacts/c-1?queue=1" : "#/home";
    announceAddressChanged();
    return () => {
      window.location.hash = before;
      announceAddressChanged();
    };
  },
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(homeDeals([], [TASK])),
      [`GET /activities/${TASK.id}`]: () =>
        jsonResponse({
          ...systemTask,
          id: TASK.id,
          subject: TASK.title,
          system_display: undefined,
        }),
    });
    return (
      <StoryProviders>
        <WorklistHost>
          <Shown {...args} />
        </WorklistHost>
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof Shown>;

/** The drawer the address opens over a record. */
export const DrawerOverRecord: Story = { args: { view: "drawer" } };
/** What a row asks, opened from Home. */
export const RowDetail: Story = { args: { view: "item" } };
