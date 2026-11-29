// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { informationReport } from "./systemhealth.fixtures";
import { HealthChecks, healthGroups } from "./systemhealthchecks";

const meta = {
  title: "Settings/System/System health/Check groups",
  component: HealthChecks,
  args: {
    groups: healthGroups(informationReport.sources, informationReport.findings),
  },
  render: (args) => {
    installFetchStub({ "GET /me": meRoute({ ai_diagnostics: ["read"] }) });
    return (
      <StoryProviders>
        <HealthChecks {...args} />
      </StoryProviders>
    );
  },
} satisfies Meta<typeof HealthChecks>;
export default meta;
type Story = StoryObj<typeof meta>;
export const WithInformation: Story = {};
