/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { writeMessage } from "../../design-system/richtext-testing";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type { Transport } from "../../lib/contacttransports";
import { installComposeClock, pressSend } from "../../testing/compose.testkit";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

// WHICH WAY a message leaves, asked inside the one composer.
//
// The contact page used to answer this with a whole second drawer: a contact
// reachable only by mail got the shared composer and one with a chat channel got
// an older one, so the same button gave two surfaces and half the traffic lost
// the thread pane, the conversation offers and the permission preview. The dial
// lives in the shared drawer now.
//
// The rules about WHICH transports exist are `contacttransports.test.ts` — they
// are statements about reachability and anchors, and asserting them through a
// rendered composer meant mounting a drawer to find out whether a list had two
// entries. What is here is what the DRAWER does with the answer.

type Sent = { key: string; body: unknown };

const MAIL: Transport = { id: "email", label: "Email" };
const CHAT: Transport = { id: "dispact", label: "Dispact", anchorId: "a-chat" };

const ACTIVITY = {
  id: "a-chat",
  kind: "message",
  channel_provider: "dispact",
  // Inbound: the contact wrote first, which is what makes a reply a reply and
  // spares the reader the "why are you writing?" the composer asks of a message
  // with no anchor to derive from.
  direction: "inbound",
  occurred_at: "2026-08-15T08:00:00Z",
  is_done: false,
  source: "ext:dispact-connector:dispact",
  captured_by: "human:u1",
  created_at: "2026-08-15T08:00:00Z",
  updated_at: "2026-08-15T08:00:00Z",
  version: 1,
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stubRoutes(
  overrides: Record<string, () => Response | Promise<Response>> = {},
) {
  const sent: Sent[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      const key = `${method} ${url.pathname.replace(/^\/v1/, "")}`;
      let body: unknown = null;
      if (method !== "GET") {
        try {
          body = request
            ? await request.clone().json()
            : JSON.parse(String(init?.body));
        } catch {
          body = null;
        }
      }
      sent.push({ key, body });
      const override = overrides[key];
      if (override) return override();
      if (key === "GET /connectors") return jsonResponse(CONNECTED_ROSTER);
      if (key === "GET /activities/a-chat") return jsonResponse(ACTIVITY);
      if (isPreviewDoor(url.pathname)) {
        return jsonResponse(allowedPreview(previewedAddresses(body)));
      }
      return jsonResponse({ data: [] });
    }),
  );
  return sent;
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(ui, {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">{children}</LocaleProvider>
      </QueryClientProvider>
    ),
  });
}

function drawer(
  transports: readonly Transport[],
  initial?: string,
  open = true,
) {
  return (
    <ComposeWindow
      entityType="contact"
      entityId="p-1"
      contactId="p-1"
      recordAddress="dana@brandt.example"
      transports={transports}
      initialTransportId={initial}
      open={open}
      onClose={vi.fn()}
    />
  );
}

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("the composer's transport dial", () => {
  // One transport is not a decision. A dial holding a single option asks a
  // reader to confirm something they were never offered an alternative to.
  it("asks nothing when there is only one way to reach them", async () => {
    render(drawer([MAIL]));
    expect(await screen.findByLabelText("Subject")).toBeTruthy();
    expect(screen.queryByLabelText("Send via")).toBeNull();
  });

  it("offers the choice when there is one to make", async () => {
    render(drawer([MAIL, CHAT]));
    expect(await screen.findByLabelText("Send via")).toBeTruthy();
    // Mail leads, because it is the transport that can open a conversation.
    expect(screen.getByLabelText("Subject")).toBeTruthy();
  });

  // A channel carries no subject line and names no addressee — the server
  // resolves the recipient from the conversation being answered — so a composer
  // still drawing those fields would offer what the send cannot carry.
  it("withholds the mail-only fields once a channel is chosen", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(drawer([MAIL, CHAT]));

    await pickOption(user, await screen.findByLabelText("Send via"), "Dispact");

    await waitFor(() => expect(screen.queryByLabelText("Subject")).toBeNull());
    expect(screen.queryByLabelText("To")).toBeNull();
    expect(screen.queryByLabelText("Cc")).toBeNull();
  });

  // Opening ON the channel is the worklist's case: the row is about one message,
  // and the transport that message is on is the one to answer it from.
  it("opens on the transport a caller named", async () => {
    render(drawer([MAIL, CHAT], "dispact"));
    await screen.findByLabelText("Send via");
    expect(screen.queryByLabelText("Subject")).toBeNull();
  });

  // The words do not travel between transports: a subject typed for mail has
  // nowhere to go on a channel, and a body written for one conversation must not
  // arrive in another because the rep changed their mind about the medium.
  it("clears what was written when the dial moves", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    render(drawer([MAIL, CHAT]));

    await user.type(await screen.findByLabelText("Subject"), "About the offer");
    writeMessage("Body", "Here it is.");

    await pickOption(user, screen.getByLabelText("Send via"), "Dispact");
    await pickOption(user, screen.getByLabelText("Send via"), "Email");

    await waitFor(() =>
      expect((screen.getByLabelText("Subject") as HTMLInputElement).value).toBe(
        "",
      ),
    );
  });

  // The whole point of the dial: a chosen channel answers ITS conversation, so
  // the send is the anchored channel reply and not an account-started email.
  it("sends a chosen channel through the conversation it continues", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "POST /activities/a-chat/send-message": () => jsonResponse(ACTIVITY, 202),
    });
    render(drawer([MAIL, CHAT], "dispact"));

    await screen.findByLabelText("Send via");
    writeMessage("Body", "On my way.");
    await pressSend(user);

    await waitFor(() =>
      expect(
        sent.some((r) => r.key === "POST /activities/a-chat/send-message"),
      ).toBe(true),
    );
    // And never the mail door, which would send a channel message as an
    // account email — wrong transport, wrong body shape.
    expect(sent.some((r) => r.key === "POST /emails")).toBe(false);
  });

  // The box is what the composer opened as: the dial changes how the draft
  // travels, never the dialog around a writer mid-draft.
  it.each([
    ["a channel reply", "dispact", "Email", ".docked", true],
    ["mail", undefined, "Dispact", ".docked", false],
  ] as const)(
    "opens %s and keeps it when the dial moves",
    async (_, opened, next, box, mailAfter) => {
      const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
      stubRoutes();
      render(drawer([MAIL, CHAT], opened));

      const dial = await screen.findByLabelText("Send via");
      expect(screen.getByRole("dialog").matches(box)).toBe(true);
      await pickOption(user, dial, next);

      await waitFor(() =>
        expect(screen.queryByLabelText("Subject") !== null).toBe(mailAfter),
      );
      expect(screen.getByRole("dialog").matches(box)).toBe(true);
    },
  );

  // The contact page keeps its composer mounted between openings, so the dial
  // still holds the last channel when the caller opens on mail.
  it("starts each opening on the transport the caller opens it on", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "POST /emails": () => jsonResponse(ACTIVITY, 202),
    });
    const view = render(drawer([MAIL, CHAT], "dispact"));
    await screen.findByLabelText("Send via");
    view.rerender(drawer([MAIL, CHAT], "dispact", false));
    view.rerender(drawer([MAIL, CHAT]));

    await user.type(await screen.findByLabelText("Subject"), "Hello");
    expect(screen.getByRole("dialog").matches(".docked")).toBe(true);
    writeMessage("Body", "Body content");
    await pickOption(
      user,
      screen.getByLabelText(englishCopy["compose.why"]),
      "Open deal",
    );
    await pressSend(user);

    await waitFor(() =>
      expect(sent.some((r) => r.key === "POST /emails")).toBe(true),
    );
    expect(
      sent.some((r) => r.key === "POST /activities/a-chat/send-message"),
    ).toBe(false);
  });

  // The named conversation cannot be answered any more — disconnected, removed,
  // or off the end of the record's own window. Falling back silently is the
  // reader writing into a conversation they did not choose.
  it("says so when the conversation a caller named is gone", async () => {
    render(
      <ComposeWindow
        entityType="contact"
        entityId="p-1"
        contactId="p-1"
        transports={[MAIL]}
        staleThread
        open
        onClose={vi.fn()}
      />,
    );
    expect(await screen.findByText(/can no longer be answered/i)).toBeTruthy();
  });
});

// The carriage bounds a channel publishes, held in FRONT of the send. A file the
// transport cannot carry parks the delivery today (comms/gates.go
// carriageRefusal); the composer reads the same published bounds and refuses
// before staging, so the rep learns while the offer is still in front of them
// rather than from a bounced message later.
describe("a channel reply held to its carriage bounds", () => {
  // Dispact takes files, but only small ones. The offer is four times the
  // per-file cap; the survey is under it.
  const OFFER = {
    id: "att-1",
    entity_type: "contact",
    entity_id: "p-1",
    filename: "Offer_Nordwand_v3.pdf",
    byte_size: 412_000,
  };
  const SURVEY = {
    id: "att-2",
    entity_type: "contact",
    entity_id: "p-1",
    filename: "Site_note.txt",
    byte_size: 40_000,
  };
  const DIRECTORY = {
    data: [
      {
        provider: "dispact",
        label: "Dispact",
        credential_model: "workspace_bot",
        supplies_transport: true,
        attachments: {
          carries: true,
          max_files: 10,
          max_bytes_per_file: 100_000,
          max_total_bytes: 20_000_000,
          max_body_with_files: 0,
        },
      },
    ],
  };

  const withCarriage = () =>
    stubRoutes({
      "GET /attachments": () =>
        jsonResponse({ data: [OFFER, SURVEY], page: { has_more: false } }),
      "GET /channel-providers": () => jsonResponse(DIRECTORY),
      "POST /activities/a-chat/send-message": () => jsonResponse(ACTIVITY, 202),
    });

  const attach = async (
    user: ReturnType<typeof userEvent.setup>,
    name: RegExp,
  ) => {
    await user.click(await screen.findByRole("button", { name: /Attach/ }));
    await user.click(await screen.findByRole("button", { name }));
  };

  it("warns and refuses to send a file the channel cannot carry", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = withCarriage();
    render(drawer([MAIL, CHAT], "dispact"));

    await screen.findByLabelText("Send via");
    writeMessage("Body", "Here is the offer.");
    await attach(user, /^Offer_Nordwand_v3\.pdf/);

    // The reason names the file AND the transport, so the rep knows which of the
    // two to change rather than guessing.
    expect(
      await screen.findByText(
        /Offer_Nordwand_v3\.pdf exceeds the .* per-file limit on Dispact/,
      ),
    ).toBeTruthy();

    await pressSend(user);

    // A message that would only park at the door never goes to the door.
    expect(
      sent.some((r) => r.key === "POST /activities/a-chat/send-message"),
    ).toBe(false);
  });

  it("sends a file the channel can carry, by id", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = withCarriage();
    render(drawer([MAIL, CHAT], "dispact"));

    await screen.findByLabelText("Send via");
    writeMessage("Body", "Here is the note.");
    await attach(user, /^Site_note\.txt/);

    await pressSend(user);

    const req = await waitFor(() => {
      const found = sent.find(
        (r) => r.key === "POST /activities/a-chat/send-message",
      );
      expect(found).toBeTruthy();
      return found;
    });
    const body = req?.body as { attachment_ids?: string[] } | undefined;
    expect(body?.attachment_ids).toEqual(["att-2"]);
  });
});
