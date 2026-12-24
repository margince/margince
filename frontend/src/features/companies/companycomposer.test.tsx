/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import { useTaskUpdate } from "../../components/taskactions";
import { useT } from "../../i18n";
import { en } from "../../i18n/en";
import { taskWriteKeys } from "../../lib/activitykeys";
import {
  company,
  company360,
  scanRoutes,
} from "../../testing/company.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { loadComposeWindow } from "../mail/compose";
import { CompanyRecordBody, type ComposeAnchor } from "./companies.body";
import { useCitedReceipt } from "./companies.chronology";
import { CompanyHeaderActions } from "./companyheaderactions";

beforeAll(async () => {
  await loadComposeWindow();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ACCOUNT: ComposeAnchor = { kind: "account", id: "p-1" };

// The page's open state, which the page may also clear on its own.
type Turn = (open: boolean) => void;

function Header({ turnedBy }: Readonly<{ turnedBy: (turn: Turn) => void }>) {
  const [open, setOpen] = useState(false);
  turnedBy(setOpen);
  return (
    <CompanyHeaderActions
      company={company}
      composerOpen={open}
      onComposerOpen={setOpen}
      drawer={null}
      onDrawer={() => {}}
      activity={{
        pending: false,
        refusedId: undefined,
        sentenceId: "log-refused",
      }}
    />
  );
}

function Body({ turnedBy }: Readonly<{ turnedBy: (turn: Turn) => void }>) {
  const [composing, setComposing] = useState<ComposeAnchor | null>(null);
  turnedBy((open) => setComposing(open ? ACCOUNT : null));
  const t = useT();
  const receipt = useCitedReceipt();
  const taskUpdate = useTaskUpdate(taskWriteKeys("company", company.id));
  return (
    <CompanyRecordBody
      company={company}
      view={company360}
      loading={false}
      failed={false}
      tab="overview"
      onTab={() => {}}
      t={t}
      receipt={receipt}
      composing={composing}
      onCompose={setComposing}
      onPerform={() => {}}
      openTaskId={null}
      onOpenTask={() => {}}
      onOpenTaskFromToday={() => {}}
      onLogActivity={() => {}}
      taskUpdate={taskUpdate}
      onOpenHistory={() => {}}
    />
  );
}

function draw(ui: (turnedBy: (turn: Turn) => void) => ReactNode) {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "create", "update"] }),
    ...scanRoutes(company360),
    "GET /mail-drafts": () => new Response(null, { status: 204 }),
  });
  let turn: Turn = () => {};
  render(
    <StoryProviders>
      {ui((next) => {
        turn = next;
      })}
    </StoryProviders>,
  );
  return (open: boolean) => act(() => turn(open));
}

it.each([
  ["the header's Email verb", Header],
  ["a suggestion on the page", Body],
])(
  "keeps the words of the composer %s opened, once the page shuts it",
  async (_, Opener) => {
    const user = userEvent.setup();
    const turn = draw((turnedBy) => <Opener turnedBy={turnedBy} />);
    expect(screen.queryByRole("dialog")).toBeNull();
    turn(true);
    await user.type(
      await screen.findByLabelText(en["compose.subject"]),
      "Fleet retrofit",
    );

    turn(false);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    turn(true);

    expect(await screen.findByDisplayValue("Fleet retrofit")).toBeTruthy();
  },
);

it("hands focus back to the Email verb when the composer closes", async () => {
  const user = userEvent.setup();
  draw((turnedBy) => <Header turnedBy={turnedBy} />);
  const verb = await screen.findByRole("button", {
    name: en["contact.action.email"],
  });
  await user.click(verb);
  await screen.findByLabelText(en["compose.subject"]);

  await user.click(screen.getByRole("button", { name: "Close" }));

  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(document.activeElement).toBe(verb);
});
