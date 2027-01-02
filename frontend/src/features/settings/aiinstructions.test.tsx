// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import {
  ToastProvider,
  ToastRegion,
  useToast,
} from "../../design-system/toast";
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

function RewritePanel() {
  return <AiRewriteNotesPanel toast={useToast()} />;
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

it("saves what the member typed and the kinds they chose", async () => {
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
  const marketing = screen.getByRole("combobox", {
    name: en["aiInstructions.kind.marketing"],
  });
  marketing.focus();
  await user.keyboard("{Enter}{ArrowDown}{Enter}");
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

it.each([
  [en["aiInstructions.decides"], [], []],
  [en["aiInstructions.notBusiness"], [], ["marketing"]],
])(
  "switches a stored business choice to %s",
  async (choice, business, excluded) => {
    const user = userEvent.setup();
    let sent: unknown;
    installFetchStub({
      "GET /me/ai-task-instructions/mail_assessment": () =>
        jsonResponse({ ...core, count_as_business: ["marketing"] }),
      "PUT /me/ai-task-instructions/mail_assessment": (body) => {
        sent = body;
        return jsonResponse(core);
      },
    });
    show();
    const field = await screen.findByRole("combobox", {
      name: en["aiInstructions.kind.marketing"],
    });
    expect(field).toHaveTextContent(en["aiInstructions.business"]);
    expect(screen.queryByText(/Configuration in use/)).not.toBeInTheDocument();
    await user.click(field);
    await user.click(await screen.findByRole("option", { name: choice }));
    await user.click(
      screen.getByRole("button", { name: en["aiInstructions.save"] }),
    );
    expect(sent).toMatchObject({
      count_as_business: business,
      count_as_not_business: excluded,
    });
  },
);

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
  expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.saved"]),
  ).toBeInTheDocument();
  expect(screen.queryByText(/Configuration in use/)).not.toBeInTheDocument();
  expect(sent).toEqual({
    instruction: "sign off with Best",
    count_as_business: [],
    count_as_not_business: [],
  });
});

it("saves rewrite notes under their own task, with no kinds and no examples", async () => {
  const user = userEvent.setup();
  let sent: unknown;
  const rewrite = { ...core, task: "rewrite" };
  installFetchStub({
    "GET /me/ai-task-instructions/rewrite": () => jsonResponse(rewrite),
    "PUT /me/ai-task-instructions/rewrite": (body) => {
      sent = body;
      return jsonResponse({ ...rewrite, instruction: "short sentences" });
    },
  });
  render(
    <StoryProviders>
      <ToastProvider>
        <RewritePanel />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
  await user.type(
    await screen.findByLabelText(en["aiInstructions.textLabel"]),
    "short sentences",
  );
  expect(screen.queryByRole("group")).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.saved"]),
  ).toBeInTheDocument();
  expect(sent).toEqual({
    instruction: "short sentences",
    count_as_business: [],
    count_as_not_business: [],
  });
});

const invoices = en["aiInstructions.example.invoices"];
const recruiting = en["aiInstructions.example.recruiting"];

function addButton(example: string) {
  return screen.getByRole("button", { name: `Add example: ${example}` });
}

async function showMailCard(instruction: string) {
  const writes = vi.fn();
  installFetchStub({
    "GET /me/ai-task-instructions/mail_assessment": () =>
      jsonResponse({ ...core, instruction }),
    "PUT /me/ai-task-instructions/mail_assessment": (body) => {
      writes(body);
      return jsonResponse(core);
    },
  });
  show();
  const box = await screen.findByLabelText<HTMLTextAreaElement>(
    en["aiInstructions.textLabel"],
  );
  return { box, writes };
}

it("adds an example to an empty box, says so, keeps focus and sends nothing", async () => {
  const user = userEvent.setup();
  const { box, writes } = await showMailCard("");
  await user.click(addButton(invoices));
  expect(box).toHaveValue(invoices);
  expect(screen.getByRole("status")).toHaveTextContent(
    `Added to your notes: ${invoices}`,
  );
  // The pressed button now refuses, and keeps the focus to say why.
  expect(addButton(invoices)).toHaveFocus();
  expect(addButton(invoices)).toHaveAttribute("aria-disabled", "true");
  expect(writes).not.toHaveBeenCalled();
});

it("announces an example again when it is added after a delete", async () => {
  const user = userEvent.setup();
  const { box } = await showMailCard("");
  const said = `Added to your notes: ${invoices}`;
  await user.click(addButton(invoices));
  expect(screen.getByRole("status")).toHaveTextContent(said);
  await user.clear(box);
  expect(screen.getByRole("status")).toBeEmptyDOMElement();
  await user.click(addButton(invoices));
  expect(screen.getByRole("status")).toHaveTextContent(said);
});

it.each([
  ["My own words.", `My own words.\n${invoices}`],
  ["My own words.\n", `My own words.\n${invoices}`],
])("adds an example on a line below %j", async (before, after) => {
  const user = userEvent.setup();
  const { box } = await showMailCard(before);
  await user.click(addButton(invoices));
  expect(box).toHaveValue(after);
});

it("refuses an example the box already holds, and offers it again once it is gone", async () => {
  const user = userEvent.setup();
  const { box } = await showMailCard(`${invoices}\n${recruiting}`);
  expect(addButton(invoices)).toHaveAttribute("aria-disabled", "true");
  expect(addButton(invoices)).toHaveAccessibleDescription(
    en["aiInstructions.exampleInNotes"],
  );
  await user.clear(box);
  expect(takesPress(addButton(invoices))).toBe(true);
});

it("counts the line break against the 600 characters", async () => {
  // An emoji is one character to the server and two UTF-16 units here.
  const room = 600 - 1 - invoices.length;
  await showMailCard(`😀${"x".repeat(room - 1)}`);
  expect(takesPress(addButton(invoices))).toBe(true);
  cleanup();
  await showMailCard("x".repeat(room + 1));
  expect(addButton(invoices)).toHaveAttribute("aria-disabled", "true");
  expect(addButton(invoices)).toHaveAccessibleDescription(
    en["aiInstructions.exampleNoRoom"],
  );
});

function showWorkspace() {
  render(
    <StoryProviders>
      <ToastProvider>
        <AiWorkspaceInstructionsPanel />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
}

it("saves the workspace notes through the workspace endpoint", async () => {
  const user = userEvent.setup();
  let sent: unknown;
  installFetchStub({
    "GET /me": () =>
      jsonResponse(meFixture({ allow: { ai_routing: ["read", "update"] } })),
    "GET /ai/task-instructions/mail_assessment": () => jsonResponse(core),
    "PUT /ai/task-instructions/mail_assessment": (body) => {
      sent = body;
      return jsonResponse({ ...core, instruction: "vendor bulletins" });
    },
  });
  showWorkspace();
  await user.type(
    await screen.findByLabelText(en["aiInstructions.workspaceTextLabel"]),
    "vendor bulletins",
  );
  await user.click(
    screen.getByRole("button", { name: en["aiInstructions.save"] }),
  );
  expect(
    await screen.findByText(en["aiInstructions.saved"]),
  ).toBeInTheDocument();
  expect(sent).toMatchObject({ instruction: "vendor bulletins" });
  expect(
    screen.getByRole("button", { name: en["aiInstructions.workspaceClear"] }),
  ).toBeInTheDocument();
});

it.each<["read" | "update"]>([["read"], ["update"]])(
  "hides the workspace card from a member holding only the %s grant",
  async (grant) => {
    let asked = false;
    installFetchStub({
      "GET /me": () => {
        asked = true;
        return jsonResponse(meFixture({ allow: { ai_routing: [grant] } }));
      },
    });
    showWorkspace();
    await waitFor(() => expect(asked).toBe(true));
    await act(async () => {});
    expect(
      screen.queryByText(en["aiInstructions.workspaceTitle"]),
    ).not.toBeInTheDocument();
  },
);
