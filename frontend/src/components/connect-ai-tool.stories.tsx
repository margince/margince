// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { ConnectAiTool, ConnectAiToolCard } from "./connect-ai-tool";

function story(connectorEnabled = true) {
  return () => {
    installFetchStub({
      "GET /.well-known/oauth-protected-resource": () =>
        connectorEnabled
          ? jsonResponse({ resource: "https://margince.example/mcp" })
          : jsonResponse({ code: "not_found" }, 404),
    });
    return (
      <StoryProviders>
        <ConnectAiToolCard />
      </StoryProviders>
    );
  };
}

function choosing(...names: string[]) {
  return async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    // state: the plan is a choice the reader makes, which no arg sets
    const canvas = within(canvasElement);
    for (const name of names) {
      await userEvent.click(await canvas.findByRole("button", { name }));
    }
    const [last] = names.slice(-1);
    if (last === undefined) return;
    await waitFor(() =>
      expect(canvas.getByRole("button", { name: last })).toHaveAttribute(
        "aria-pressed",
        "true",
      ),
    );
  };
}

// Picks the AI, then where it is used; the listbox opens in the page body.
function picking(ai: string, place?: string, ...then: string[]) {
  return async ({ canvasElement }: { canvasElement: HTMLElement }) => {
    // state: the picked AI and place are a choice the reader makes, which no arg sets
    const canvas = within(canvasElement);
    const body = within(canvasElement.ownerDocument.body);
    const answers: [string, string][] = [["Which AI do you use?", ai]];
    if (place !== undefined) answers.push(["Where do you use it?", place]);
    for (const [question, answer] of answers) {
      await userEvent.click(
        await canvas.findByRole("combobox", { name: question }),
      );
      await userEvent.click(await body.findByRole("option", { name: answer }));
    }
    await choosing(...then)({ canvasElement });
    const [question, answer] = answers.slice(-1)[0] ?? [];
    if (then.length > 0 || question === undefined) return;
    await waitFor(() =>
      expect(
        canvas.getByRole("combobox", { name: question }),
      ).toHaveTextContent(answer ?? ""),
    );
  };
}

const meta: Meta<typeof ConnectAiToolCard> = {
  title: "Settings/You/AI assistants/Connect your AI tool",
  component: ConnectAiToolCard,
};
export default meta;
type Story = StoryObj<typeof ConnectAiToolCard>;

// Claude's app through the company: the admin goes first, nobody pastes anything.
export const CompanyPlan: Story = { render: story() };

// A plan the reader pays for: the address sits inside the step that asks for it.
export const OwnPlanWithAddress: Story = {
  render: story(),
  play: choosing(englishCopy["aiAccess.plan.own"]),
};

export const Unavailable: Story = {
  render: story(),
  play: picking("Copilot", undefined, englishCopy["aiAccess.plan.own"]),
};

// The "where" list open: one AI, several places to use it.
export const PlacesOpen: Story = {
  render: story(),
  play: async ({ canvasElement }) => {
    // state: the list opens only on a press of the place field
    await userEvent.click(
      await within(canvasElement).findByRole("combobox", {
        name: englishCopy["aiAccess.connect.placeQuestion"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("listbox");
  },
};

// Claude Code in an editor: the one command, and where to type it.
export const ClaudeCodeInVisualStudio: Story = {
  render: story(),
  play: picking("Claude", "Claude Code in Visual Studio"),
};

export const CopilotInVsCode: Story = {
  render: story(),
  play: picking("Copilot", "GitHub Copilot in VS Code"),
};

// Cursor is used in one place, so the card does not ask where.
export const Cursor: Story = {
  render: story(),
  play: picking("Cursor"),
};

// Lumo is used in one place, so the card does not ask where.
export const Lumo: Story = {
  render: story(),
  play: picking("Lumo"),
};

export const AnotherTool: Story = {
  render: story(),
  play: picking("Another AI tool"),
};

// Without the card, as onboarding shows it, the passport line names Settings.
export const AnotherToolOutsideSettings: Story = {
  render: () => {
    installFetchStub({
      "GET /.well-known/oauth-protected-resource": () =>
        jsonResponse({ resource: "https://margince.example/mcp" }),
    });
    return (
      <StoryProviders>
        <ConnectAiTool />
      </StoryProviders>
    );
  },
  play: picking("Another AI tool"),
};

export const ConnectorOff: Story = { render: story(false) };

export const OwnPlanDark: Story = {
  globals: { theme: "dark" },
  render: story(),
  play: picking("Gemini", undefined, englishCopy["aiAccess.plan.own"]),
};

export const LocalToolDark: Story = {
  globals: { theme: "dark" },
  render: story(),
  play: picking("ChatGPT / Codex", "Codex in a terminal or editor"),
};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(),
  play: picking("ChatGPT / Codex", undefined, englishCopy["aiAccess.plan.own"]),
};
