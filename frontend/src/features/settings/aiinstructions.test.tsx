// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AiDraftNotesPanel, AiInstructionsPanel } from "./aiinstructions";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const core = {
  task: "mail_assessment",
  instruction: "",
  count_as_business: [],
  count_as_not_business: [],
  configuration: "core",
  layers: ["core"],
  updated_at: null,
};

function Panel() {
  return <AiInstructionsPanel toast={useToast()} />;
}

function DraftPanel() {
  return <AiDraftNotesPanel toast={useToast()} />;
}

function show() {
  render(
    <StoryProviders>
      <ToastProvider>
        <Panel />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
}

it("saves what the member typed and the kinds they ticked", async () => {
  const user = userEvent.setup();
  let sent: unknown;
  installFetchStub({
    "GET /me/ai-task-instructions/mail_assessment": () => jsonResponse(core),
    "PUT /me/ai-task-instructions/mail_assessment": (body) => {
      sent = body;
      return jsonResponse({ ...core, instruction: "ignore notices" });
    },
  });
  show();
  await user.type(
    await screen.findByLabelText(en["aiInstructions.textLabel"]),
    "ignore notices",
  );
  await user.click(
    within(
      screen.getByRole("group", { name: en["aiInstructions.businessLegend"] }),
    ).getByLabelText(en["aiInstructions.kind.marketing"]),
  );
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.saved"]),
  ).toBeInTheDocument();
  expect(sent).toMatchObject({
    instruction: "ignore notices",
    count_as_business: ["marketing"],
  });
});

it("shows the refusal when the save is refused", async () => {
  const user = userEvent.setup();
  installFetchStub({
    "GET /me/ai-task-instructions/mail_assessment": () => jsonResponse(core),
    "PUT /me/ai-task-instructions/mail_assessment": () =>
      new Response(
        JSON.stringify({
          status: 403,
          code: "permission_denied",
          detail: "No.",
        }),
        {
          status: 403,
          headers: { "content-type": "application/problem+json" },
        },
      ),
  });
  show();
  await user.type(
    await screen.findByLabelText(en["aiInstructions.textLabel"]),
    "x",
  );
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.failed"]),
  ).toBeInTheDocument();
});

it("saves draft notes as text alone, with no kinds of mail", async () => {
  const user = userEvent.setup();
  let sent: unknown;
  const draft = { ...core, task: "draft_reply" };
  installFetchStub({
    "GET /me/ai-task-instructions/draft_reply": () => jsonResponse(draft),
    "PUT /me/ai-task-instructions/draft_reply": (body) => {
      sent = body;
      return jsonResponse({ ...draft, instruction: "sign off with Best" });
    },
  });
  render(
    <StoryProviders>
      <ToastProvider>
        <DraftPanel />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
  await user.type(
    await screen.findByLabelText(en["aiInstructions.textLabel"]),
    "sign off with Best",
  );
  expect(
    screen.queryByRole("group", { name: en["aiInstructions.businessLegend"] }),
  ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.saved"]),
  ).toBeInTheDocument();
  expect(sent).toEqual({
    instruction: "sign off with Best",
    count_as_business: [],
    count_as_not_business: [],
  });
});
