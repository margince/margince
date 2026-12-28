// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ComponentProps, useState } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import {
  jsonResponse,
  type Routes,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { HideLaterMailAction } from "./hidelatermailaction";

afterEach(cleanup);

type Presentation = ComponentProps<typeof HideLaterMailAction>["presentation"];

const SENDER = "news@example.com";
const RULE = {
  id: "r1",
  scope: "sender",
  value: SENDER,
  created_at: "2026-09-01T09:15:00Z",
};
const IN_PLACE = en["hideRules.senderInPlace"].replace("{name}", SENDER);

const OWN_INBOUND: Presentation = {
  access: {
    content_state: "available",
    display_status: "team",
    can_change: true,
    change_mode: "thread_contribution",
  },
  summary: {
    activity_id: "a1",
    occurred_at: "2026-09-01T09:15:00Z",
    occurred_precision: "instant",
    version: 1,
    display_status: "team",
    move: "none",
    attachment_count: 0,
    direction: "inbound",
  },
  from: [{ address: SENDER }],
};

const me = (action: "read" | "update") => () =>
  jsonResponse(meFixture({ allow: { activity: [action] } }));

function openEmail(routes: Routes = {}, before: unknown[] = []) {
  const calls = stubApi({
    "GET /me": me("update"),
    "GET /capture/hide-rules": () => jsonResponse({ data: before }),
    "POST /capture/hide-rules": () => jsonResponse(RULE),
    "DELETE /capture/hide-rules/r1": () => new Response(null, { status: 204 }),
    ...routes,
  });
  function Drawer() {
    const [open, setOpen] = useState(true);
    return (
      <>
        {open && <HideLaterMailAction presentation={OWN_INBOUND} />}
        <button type="button" onClick={() => setOpen(false)}>
          Close
        </button>
      </>
    );
  }
  render(
    <ToastProvider>
      <Drawer />
      <ToastRegion />
    </ToastProvider>,
  );
  return calls;
}

const press = async (user: ReturnType<typeof userEvent.setup>) =>
  user.click(await screen.findByText(en["hideRules.senderAction"]));

describe("hiding later mail from an open email", () => {
  it("makes a rule for the sender and leaves the open thread alone", async () => {
    const calls = openEmail();
    await press(userEvent.setup());

    expect(await screen.findByText(IN_PLACE)).toBeVisible();
    const writes = calls.filter(({ method }) => method !== "GET");
    expect(writes).toHaveLength(1);
    expect(writes[0]).toMatchObject({
      method: "POST",
      body: { scope: "sender", value: SENDER },
    });
  });

  it("takes the new rule back from its Undo once the drawer is closed", async () => {
    const calls = openEmail();
    const user = userEvent.setup();
    await press(user);
    await screen.findByText(IN_PLACE);
    await user.click(screen.getByText("Close"));
    await user.click(screen.getByRole("button", { name: en["common.undo"] }));

    expect(await screen.findByText(en["hideRules.removed"])).toBeVisible();
    expect(calls.some(({ method }) => method === "DELETE")).toBe(true);
  });

  it("offers no Undo for a rule the reader had before", async () => {
    openEmail({}, [RULE]);
    await press(userEvent.setup());

    expect(await screen.findByText(IN_PLACE)).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["common.undo"] }),
    ).toBeNull();
  });

  describe("when the list of rules is full", () => {
    const FULL = en["hideRules.full"].replace("{max}", "200");
    const message = "a seat keeps at most 200 rules; lift one first";
    const refused = () =>
      jsonResponse(
        {
          title: "Unprocessable",
          status: 422,
          code: "validation_error",
          detail: message,
          details: {
            errors: [{ field: "value", code: "invalid_hide_rule", message }],
          },
        },
        422,
      );

    it("says so once, under the button", async () => {
      openEmail({ "POST /capture/hide-rules": refused });
      await press(userEvent.setup());

      expect(await screen.findByText(FULL)).toBeVisible();
      expect(screen.getAllByText(FULL)).toHaveLength(1);
    });

    it("says so in a toast once the drawer is closed", async () => {
      let answer = (_: Response) => {};
      const calls = openEmail({
        "POST /capture/hide-rules": () =>
          new Promise<Response>((resolve) => {
            answer = resolve;
          }),
      });
      const user = userEvent.setup();
      await press(user);
      await waitFor(() =>
        expect(calls.some(({ method }) => method === "POST")).toBe(true),
      );
      await user.click(screen.getByText("Close"));
      answer(refused());

      expect(await screen.findByText(FULL)).toBeVisible();
    });
  });

  // The first action is drawn, so an absent second one is its own decision and
  // not a session still loading.
  it.each<{ name: string; presentation: Presentation }>([
    {
      name: "mail the reader sent",
      presentation: {
        ...OWN_INBOUND,
        summary: { ...OWN_INBOUND.summary, direction: "outbound" },
      },
    },
    {
      name: "mail that did not come through the reader's mailbox",
      presentation: {
        ...OWN_INBOUND,
        access: {
          ...OWN_INBOUND.access,
          can_change: false,
          change_mode: "none",
        },
      },
    },
    {
      name: "an email somebody logged by hand",
      presentation: {
        ...OWN_INBOUND,
        access: { ...OWN_INBOUND.access, change_mode: "message_audience" },
      },
    },
    {
      name: "mail with no sender to show",
      presentation: { ...OWN_INBOUND, from: [] },
    },
  ])("offers nothing for $name", async ({ presentation }) => {
    stubApi({ "GET /me": me("update") });
    render(
      <>
        <HideLaterMailAction presentation={OWN_INBOUND} />
        <HideLaterMailAction presentation={presentation} />
      </>,
    );

    await screen.findByText(en["hideRules.senderAction"]);
    expect(screen.getAllByText(en["hideRules.senderAction"])).toHaveLength(1);
  });

  it("offers nothing to a reader who may not change mail", async () => {
    const calls = stubApi({ "GET /me": me("read") });
    render(<HideLaterMailAction presentation={OWN_INBOUND} />);

    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    expect(screen.queryByText(en["hideRules.senderAction"])).toBeNull();
  });
});
