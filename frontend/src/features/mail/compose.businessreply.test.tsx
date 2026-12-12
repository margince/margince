/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  type Activity,
  activity202,
  jsonResponse,
  render,
  stubRoutes,
} from "../../testing/compose.testkit";
import { ChannelReplyAction } from "./compose";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

type BusinessReply = NonNullable<Activity["business_reply"]>;

const CHAT: Activity = {
  ...activity202,
  id: "a-chat",
  kind: "message",
  channel_provider: "telegram",
  thread_key: "telegram:biz:880001:990001",
  direction: "inbound",
  body: "Do you deliver on Saturday?",
  links: [{ entity_type: "contact", entity_id: "p-1" }],
};

function requested(): string[] {
  return vi
    .mocked(fetch)
    .mock.calls.map(([input]) =>
      String(input instanceof Request ? input.url : input),
    );
}

function draw(rowId: string, businessReply: BusinessReply) {
  stubRoutes({
    "GET /activities/a-chat": () => jsonResponse(CHAT),
  });
  return render(
    <ChannelReplyAction
      activityId={rowId}
      kind={rowId === CHAT.id ? "message" : "task"}
      channelProvider="telegram"
      entityType="contact"
      entityId="p-1"
      contactId="p-1"
      businessReply={businessReply}
    />,
  );
}

describe("a reply into a linked business chat", () => {
  it.each([
    "not_reader",
    "needs_human",
    "no_reply_right",
    "window_closed",
    "account_offline",
  ] as const)(
    "stays visible and says why when it is refused: %s",
    async (refusal) => {
      draw(CHAT.id, { anchor_id: CHAT.id, refusal });

      const reply = await screen.findByRole("button", { name: "Reply" });
      expect(reply.hasAttribute("disabled")).toBe(true);
      expect(
        screen.getByText(englishCopy[`compose.businessReply.${refusal}`]),
      ).toBeTruthy();
    },
  );

  it("offers the reply without asking whether the bot reaches the customer, and anchors it on the offered message", async () => {
    const user = userEvent.setup();
    draw("a-task", { anchor_id: CHAT.id });

    const reply = await screen.findByRole("button", { name: "Reply" });
    expect(requested().some((url) => url.includes("/contacts/p-1"))).toBe(
      false,
    );
    await user.click(reply);

    await screen.findByRole("dialog");
    expect(requested().some((url) => url.includes("/activities/a-chat"))).toBe(
      true,
    );
    expect(requested().some((url) => url.includes("/activities/a-task"))).toBe(
      false,
    );
  });
});

// The directory publishes which channels carry files: Telegram does, while
// WhatsApp and Zalo take text only.
function carriage(provider: string, carries: boolean) {
  return {
    provider,
    label: { telegram: "Telegram", whatsapp: "WhatsApp", zalo_oa: "Zalo" }[
      provider
    ],
    credential_model: "workspace_bot",
    supplies_transport: true,
    attachments: {
      carries,
      max_files: carries ? 10 : 0,
      max_bytes_per_file: 0,
      max_total_bytes: 0,
      max_body_with_files: 0,
    },
  };
}

describe("files on a reply into a business chat", () => {
  async function openReply(provider: string) {
    const chat = { ...CHAT, channel_provider: provider };
    stubRoutes({
      "GET /activities/a-chat": () => jsonResponse(chat),
      "GET /channel-providers": () =>
        jsonResponse({
          data: [
            carriage("telegram", true),
            carriage("whatsapp", false),
            carriage("zalo_oa", false),
          ],
        }),
    });
    render(
      <ChannelReplyAction
        activityId={chat.id}
        kind="message"
        channelProvider={provider}
        entityType="contact"
        entityId="p-1"
        contactId="p-1"
        businessReply={{ anchor_id: chat.id }}
      />,
    );
    await userEvent
      .setup()
      .click(await screen.findByRole("button", { name: "Reply" }));
    await screen.findByRole("dialog");
    await waitFor(() =>
      expect(
        requested().some((url) => url.includes("/channel-providers")),
      ).toBe(true),
    );
  }

  it.each(["whatsapp", "zalo_oa"])(
    "offers no paperclip where the channel carries no files: %s",
    async (provider) => {
      await openReply(provider);
      await waitFor(() =>
        expect(screen.queryByRole("button", { name: /Attach/ })).toBeNull(),
      );
    },
  );

  it("offers the paperclip where the channel carries files", async () => {
    await openReply("telegram");
    expect(await screen.findByRole("button", { name: /Attach/ })).toBeTruthy();
  });
});
