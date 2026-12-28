// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { armHoverIntent } from "../../design-system/hoverintent-testing";
import { LocaleProvider } from "../../i18n";
import {
  ChannelReplyProvider,
  type HostedComposer,
} from "../../lib/channelreply";
import {
  installComposeClock,
  render as renderInShell,
  stubRoutes,
} from "../../testing/compose.testkit";
import { ShellWindows } from "../../testing/shellwindows";
import { RecordEmailVerb } from "./recordemail";

afterEach(() => {
  cleanup();
});

describe("the header's Email verb refused by the page", () => {
  const WHY = "You do not have permission to log activities on this record.";

  it("shows the page's sentence in its tooltip and is described by that sentence alone", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ShellWindows>
            <RecordEmailVerb
              entityType="deal"
              entityId="deal-1"
              disabledReasonId="page-why"
              reasonTip={WHY}
            />
            <p id="page-why">{WHY}</p>
          </ShellWindows>
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const email = screen.getByRole("button", { name: "Email" });
    expect(email).toHaveProperty("disabled", true);
    expect(email.getAttribute("aria-describedby")).toBe("page-why");
    expect(screen.getAllByText(WHY)).toHaveLength(1);

    const host = email.closest(".icon-action");
    if (!(host instanceof HTMLElement)) {
      throw new Error("the Email verb lost its tooltip host");
    }
    await user.hover(host);
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `Email. ${WHY}`,
    );
  });
});

describe("the composer the Email verb opens", () => {
  beforeEach(installComposeClock);
  afterEach(() => vi.unstubAllGlobals());

  const verb = (entityId: string) => (
    <RecordEmailVerb
      entityType="deal"
      entityId={entityId}
      recordAddress="dana@acme.test"
    />
  );
  const subject = () => screen.findByLabelText<HTMLInputElement>("Subject");
  // The page draws the verb for the record it is on, as a move between records does.
  function Page() {
    const [record, setRecord] = useState("deal-1");
    return (
      <>
        {verb(record)}
        <button type="button" onClick={() => setRecord("deal-2")}>
          Next record
        </button>
      </>
    );
  }

  it("gives focus back to the verb when it closes", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    renderInShell(verb("deal-1"));
    const email = screen.getByRole("button", { name: "Email" });
    await user.click(email);
    const composer = await screen.findByRole("dialog");
    expect(await within(composer).findByText("dana@acme.test")).toBeTruthy();

    await user.click(within(composer).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(email));
  });

  it("starts afresh on the next record, and keeps no words of the last", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    renderInShell(<Page />);
    await user.click(screen.getByRole("button", { name: "Email" }));
    await user.type(await subject(), "For the first deal");

    await user.click(screen.getByRole("button", { name: "Next record" }));
    await waitFor(async () => expect((await subject()).value).toBe(""));
  });

  it("is asked for on the first press and stays for its exit", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const host: HostedComposer = {
      reply: () => null,
      relink: () => null,
      compose: ({ open, onClose }) => (
        <button type="button" onClick={onClose}>
          {open ? "Composer open" : "Composer leaving"}
        </button>
      ),
    };
    renderInShell(
      <ChannelReplyProvider composer={host}>
        {verb("deal-1")}
      </ChannelReplyProvider>,
    );
    expect(screen.queryByRole("button", { name: /^Composer/ })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Email" }));
    await user.click(screen.getByRole("button", { name: "Composer open" }));
    expect(
      screen.getByRole("button", { name: "Composer leaving" }),
    ).toBeTruthy();
  });

  it("leaves no verb behind where no shell hosts it", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">{verb("deal-1")}</LocaleProvider>
      </QueryClientProvider>,
    );
    expect(screen.queryByRole("button")).toBeNull();
  });
});
