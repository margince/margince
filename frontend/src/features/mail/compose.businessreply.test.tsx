/** @vitest-environment happy-dom */
import { act, cleanup, screen, waitFor } from "@testing-library/react";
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
      expect(reply.getAttribute("aria-disabled")).toBe("true");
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
    // A composer not yet open reads no channel directory.
    expect(requested().some((url) => url.includes("/channel-providers"))).toBe(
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

const DIRECTORY = {
  data: [
    carriage("telegram", true),
    carriage("whatsapp", false),
    carriage("zalo_oa", false),
  ],
};

// A read the test answers when it chooses, so the composer can be seen while
// the read is still out.
function heldRead() {
  let answer: (response: Response) => void = () => undefined;
  const response = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  return { response: () => response, answer: (r: Response) => answer(r) };
}

describe("files on a reply into a business chat", () => {
  async function openReply(
    provider: string,
    directory: () => Response | Promise<Response> = () =>
      jsonResponse(DIRECTORY),
  ) {
    const chat = { ...CHAT, channel_provider: provider };
    stubRoutes({
      "GET /activities/a-chat": () => jsonResponse(chat),
      "GET /channel-providers": directory,
    });
    const { queryClient } = render(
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
    // The foot draws the paperclip, so its absence counts once the foot is up.
    await screen.findByRole("button", { name: englishCopy["compose.send"] });
    await waitFor(() =>
      expect(
        requested().some((url) => url.includes("/channel-providers")),
      ).toBe(true),
    );
    return queryClient;
  }

  const attach = () =>
    screen.queryByRole("button", {
      name: new RegExp(englishCopy["compose.attach"]),
    });

  it.each(["whatsapp", "zalo_oa"])(
    "offers no paperclip where the channel carries no files: %s",
    async (provider) => {
      await openReply(provider);
      expect(attach()).toBeNull();
    },
  );

  it("offers the paperclip where the channel carries files", async () => {
    await openReply("telegram");
    expect(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["compose.attach"]),
      }),
    ).toBeTruthy();
  });

  it("offers no paperclip and asks no reason while the directory is still out, nor once it fails", async () => {
    const directory = heldRead();
    const queryClient = await openReply("whatsapp", directory.response);
    expect(attach()).toBeNull();
    expect(screen.queryByText(englishCopy["compose.whyMissing"])).toBeNull();

    directory.answer(jsonResponse({ title: "unavailable" }, 503));
    await waitFor(() =>
      expect(queryClient.getQueryState(["channel-providers"])?.status).toBe(
        "error",
      ),
    );
    // React Query tells its observers on the next task, so let that render land.
    await act(() => new Promise((resolve) => setTimeout(resolve, 0)));
    expect(attach()).toBeNull();
    expect(screen.queryByText(englishCopy["compose.whyMissing"])).toBeNull();
  });

  it("offers the paperclip once the directory says the channel carries files", async () => {
    const directory = heldRead();
    await openReply("telegram", directory.response);
    expect(attach()).toBeNull();

    directory.answer(jsonResponse(DIRECTORY));
    expect(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["compose.attach"]),
      }),
    ).toBeTruthy();
  });
});

describe("the reason a reply is written", () => {
  it("is not reported missing while the answered message is still being read", async () => {
    const anchor = heldRead();
    stubRoutes({
      "GET /activities/a-chat": anchor.response,
      "GET /channel-providers": () => jsonResponse(DIRECTORY),
    });
    render(
      <ChannelReplyAction
        activityId={CHAT.id}
        kind="message"
        channelProvider="whatsapp"
        entityType="contact"
        entityId="p-1"
        contactId="p-1"
        businessReply={{ anchor_id: CHAT.id }}
      />,
    );
    await userEvent
      .setup()
      .click(await screen.findByRole("button", { name: "Reply" }));
    await screen.findByRole("button", { name: englishCopy["compose.send"] });
    expect(screen.queryByText(englishCopy["compose.whyMissing"])).toBeNull();

    anchor.answer(jsonResponse({ ...CHAT, channel_provider: "whatsapp" }));
    await waitFor(() =>
      expect(
        requested().some((url) => url.includes("/channel-providers")),
      ).toBe(true),
    );
    expect(screen.queryByText(englishCopy["compose.whyMissing"])).toBeNull();
  });
  it("lets Send go while the answered message is still being read, so the server decides", async () => {
    const anchor = heldRead();
    const posted: string[] = [];
    stubRoutes({
      "GET /activities/a-chat": anchor.response,
      "GET /channel-providers": () => jsonResponse(DIRECTORY),
      "POST /activities/a-chat/send-message": () => {
        posted.push("send-message");
        return jsonResponse({}, 202);
      },
    });
    render(
      <ChannelReplyAction
        activityId={CHAT.id}
        kind="message"
        channelProvider="whatsapp"
        entityType="contact"
        entityId="p-1"
        contactId="p-1"
        businessReply={{ anchor_id: CHAT.id }}
      />,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Reply" }));
    await user.type(
      await screen.findByRole("textbox", {
        name: englishCopy["compose.body"],
      }),
      "Yes, until noon.",
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.send"] }),
    );

    await waitFor(() => expect(posted).toEqual(["send-message"]));
    expect(screen.queryByText(englishCopy["compose.missingWhy"])).toBeNull();
  });
});
