// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { ToastProvider, useToast } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import {
  AiDraftNotesPanel,
  AiInstructionsPanel,
  AiRewriteNotesPanel,
  AiWorkspaceInstructionsPanel,
} from "./aiinstructions";
import { ExampleNotes } from "./aiinstructions.examples";

const meta: Meta<typeof AiInstructionsPanel> = {
  title: "Settings/You/Account/Mail decision instructions",
  component: AiInstructionsPanel,
};
export default meta;
type Story = StoryObj<typeof AiInstructionsPanel>;

function Panel() {
  return <AiInstructionsPanel toast={useToast()} />;
}

const untouched = {
  task: "mail_assessment",
  instruction: "",
  count_as_business: [],
  count_as_not_business: [],
  configuration: "core",
  layers: ["core"],
  updated_at: null,
};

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

export const NothingAdded: Story = { render: render(untouched) };

export const NothingAddedDark: Story = {
  ...NothingAdded,
  globals: { theme: "dark" },
};

export const NothingAddedPhone: Story = {
  ...NothingAdded,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const ExampleAdded: Story = {
  render: render(untouched),
  play: async ({ canvasElement }) => {
    // browser: keys, Enter adds an example and Tab goes on to the next one
    const canvas = within(canvasElement);
    const named = (example: string) =>
      canvas.getByRole("button", { name: `Add example: ${example}` });
    const box = await canvas.findByLabelText(en["aiInstructions.textLabel"]);
    box.focus();
    await userEvent.tab();
    await expect(named(en["aiInstructions.example.newsletters"])).toHaveFocus();
    await userEvent.keyboard("{Enter}");
    await expect(
      named(en["aiInstructions.example.newsletters"]),
    ).toHaveAttribute("aria-disabled", "true");
    await userEvent.tab();
    await expect(named(en["aiInstructions.example.recruiting"])).toHaveFocus();
  },
};

export const NoRoomForExamples: Story = {
  render: render({
    ...untouched,
    instruction: "Mail about the office move is not work for me. ".repeat(12),
  }),
};

export const WithOwnInstructions: Story = {
  render: render({
    task: "mail_assessment",
    instruction: "Weekly vendor bulletins are not work for me.",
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

function RewritePanel() {
  return <AiRewriteNotesPanel toast={useToast()} />;
}

export const RewriteNotes: Story = {
  render: () => {
    installFetchStub({
      "GET /me/ai-task-instructions/rewrite": () =>
        jsonResponse({
          ...untouched,
          task: "rewrite",
          instruction: "Short sentences and plain words.",
          configuration: "5b2f0d5be2aa",
          layers: ["core", "member"],
          updated_at: "2026-12-01T09:30:00Z",
        }),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <RewritePanel />
        </ToastProvider>
      </StoryProviders>
    );
  },
};

export const WorkspaceNotes: Story = {
  render: () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { ai_routing: ["read", "update"] } })),
      "GET /ai/task-instructions/mail_assessment": () =>
        jsonResponse({
          ...untouched,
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

function examplesBeside(text: string): Story {
  return {
    render: () => (
      <StoryProviders>
        <ExampleNotes text={text} maxLength={600} onAdd={() => undefined} />
      </StoryProviders>
    ),
  };
}

export const ExamplesNoneAdded = examplesBeside("");

export const ExamplesOneAdded = examplesBeside(
  en["aiInstructions.example.invoices"],
);

export const ExamplesNoRoom = examplesBeside("x".repeat(600));
