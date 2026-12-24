// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ToastProvider, useToast } from "../../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AiDraftNotesPanel, AiInstructionsPanel } from "./aiinstructions";

const meta: Meta<typeof AiInstructionsPanel> = {
  title: "Settings/You/Account/Mail decision instructions",
  component: AiInstructionsPanel,
};
export default meta;
type Story = StoryObj<typeof AiInstructionsPanel>;

function Panel() {
  return <AiInstructionsPanel toast={useToast()} />;
}

function render(saved: Record<string, unknown>) {
  return () => {
    installFetchStub({
      "GET /me/ai-task-instructions/mail_assessment": () => jsonResponse(saved),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <Panel />
        </ToastProvider>
      </StoryProviders>
    );
  };
}

export const NothingAdded: Story = {
  render: render({
    task: "mail_assessment",
    instruction: "",
    count_as_business: [],
    count_as_not_business: [],
    configuration: "core",
    layers: ["core"],
    updated_at: null,
  }),
};

export const WithOwnInstructions: Story = {
  render: render({
    task: "mail_assessment",
    instruction: "Mail from the shared admin inbox is not work for me.",
    count_as_business: ["schedule"],
    count_as_not_business: ["marketing", "cold"],
    configuration: "3f9a1c0d5be2",
    layers: ["core", "member"],
    updated_at: "2026-12-01T09:30:00Z",
  }),
};

function DraftPanel() {
  return <AiDraftNotesPanel toast={useToast()} />;
}

export const DraftNotes: Story = {
  render: () => {
    installFetchStub({
      "GET /me/ai-task-instructions/draft_reply": () =>
        jsonResponse({
          task: "draft_reply",
          instruction: "Greet by first name and sign off with Best.",
          count_as_business: [],
          count_as_not_business: [],
          configuration: "7c1e0d5be29f",
          layers: ["core", "member"],
          updated_at: "2026-12-01T09:30:00Z",
        }),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <DraftPanel />
        </ToastProvider>
      </StoryProviders>
    );
  },
};
