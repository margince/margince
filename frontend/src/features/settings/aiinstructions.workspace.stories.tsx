// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ToastProvider } from "../../design-system/toast";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AiWorkspaceInstructionsPanel } from "./aiinstructions";

const meta: Meta<typeof AiWorkspaceInstructionsPanel> = {
  title: "Settings/AI/AI models/Company notes for mail decisions",
  component: AiWorkspaceInstructionsPanel,
};
export default meta;
type Story = StoryObj<typeof AiWorkspaceInstructionsPanel>;

const untouchedWorkspace = {
  task: "mail_assessment",
  instruction: "",
  count_as_business: [],
  count_as_not_business: [],
  configuration: "core",
  layers: ["core"],
  updated_at: null,
};

export const WorkspaceNotes: Story = {
  render: () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { ai_routing: ["read", "update"] } })),
      "GET /ai/task-instructions/mail_assessment": () =>
        jsonResponse({
          ...untouchedWorkspace,
          instruction: "Weekly vendor bulletins are not work for us.",
          count_as_not_business: ["marketing"],
          configuration: "3f9a1c0d5be2",
          layers: ["core", "workspace"],
          updated_at: "2026-12-01T09:30:00Z",
        }),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <AiWorkspaceInstructionsPanel />
        </ToastProvider>
      </StoryProviders>
    );
  },
};

export const WorkspaceNotesDark: Story = {
  ...WorkspaceNotes,
  globals: { theme: "dark" },
};
