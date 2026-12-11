// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion
/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { writeMessage } from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import {
  type Contact360,
  mount,
  recordHeader,
  view,
} from "../../testing/contactpage.testkit";
import { jsonResponse } from "../../testing/story-utils";
import { ComposeDockProvider } from "../mail/composedock";

afterEach(() => {
  cleanup();
});

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

// A customer's message in a linked business chat that the reader may answer.
const businessChat: components["schemas"]["Activity"] = {
  occurred_precision: "instant",
  offers_email: false,
  id: "a-chat",
  kind: "message",
  channel_provider: "zalo_oa",
  thread_key: "biz:oa-1:user-1",
  direction: "inbound",
  body: "Do you sell flowers?",
  business_reply: { anchor_id: "a-chat" },
  links: [{ entity_type: "contact", entity_id: "p-1" }],
  occurred_at: "2026-08-12T12:00:00Z",
  is_done: false,
  ...CAPTURED,
};

const chatOnly: Contact360 = {
  ...view,
  contact: {
    ...view.contact,
    emails: [],
    primary_email: null,
    channel_identities: [{ provider: "zalo_oa", customer_id: "user-1" }],
    reachability: [
      { provider: "zalo_oa", reachable: true, since: "2026-07-01T08:00:00Z" },
    ],
  },
  activities: { data: [businessChat], page: { has_more: false } },
};

// Mounts the page inside the app's composer dock, as the shell does, and
// counts the sends that reach the conversation.
function mountChatOnly(): { sends: () => number } {
  let sends = 0;
  mount(
    "timeline",
    chatOnly,
    [],
    {
      // The single read carries no reply offer; only the list stamps it.
      "GET /activities/a-chat": () =>
        jsonResponse({ ...businessChat, business_reply: undefined }),
      "POST /activities/a-chat/send-message": () => {
        sends += 1;
        return jsonResponse({ ...businessChat, id: "a-sent" }, 202);
      },
    },
    undefined,
    (page) => <ComposeDockProvider>{page}</ComposeDockProvider>,
  );
  return { sends: () => sends };
}

async function sendFromComposer(user: ReturnType<typeof userEvent.setup>) {
  const dialog = await screen.findByRole("dialog");
  // The quoted chat message is named as a message, not as an email.
  expect(
    await within(dialog).findByRole("button", {
      name: en["compose.selectedShowMessage"],
    }),
  ).toBeTruthy();
  writeMessage("Body", "Yes, we do.");
  await user.click(within(dialog).getByRole("button", { name: "Send" }));
}

describe("writing to a contact reached only on a business chat", () => {
  it("sends from the Reach row's message button", async () => {
    const user = userEvent.setup();
    const page = mountChatOnly();

    await recordHeader();
    const aside = document.querySelector<HTMLElement>(".record-aside");
    if (!aside) throw new Error("the record drew no details beside the feed");
    await user.click(
      await within(aside).findByRole("button", { name: /Message on/ }),
    );
    await sendFromComposer(user);

    await waitFor(() => expect(page.sends()).toBe(1));
  });

  it("sends from the header's message verb", async () => {
    const user = userEvent.setup();
    const page = mountChatOnly();

    const header = await recordHeader();
    await user.click(
      await within(header).findByRole("button", { name: /Message on/ }),
    );
    await sendFromComposer(user);

    await waitFor(() => expect(page.sends()).toBe(1));
  });
});
