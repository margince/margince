/** @vitest-environment happy-dom */

// The email drawer's verbs: Reply and Forward open the composer in place of
// the drawer, and the drawer comes back when the composer closes.

import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { emailDetailKey } from "../../design-system/emailmessage";
import { threadOrder } from "../../design-system/emailthread";
import {
  messageText,
  writeMessage,
} from "../../design-system/richtext-testing";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import {
  activity202,
  installComposeClock,
  jsonResponse,
  pressSend,
  render,
  stubRoutes,
} from "../../testing/compose.testkit";
import { meFixture } from "../../testing/mefixture";
import { OpenEmailDrawer } from "./openemaildrawer";

type EmailPresentation = components["schemas"]["EmailPresentation"];

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const MESSAGE = "01a05500-0000-7000-8000-0000000000a1";
const ANA = "01a05500-0000-7000-8000-0000000000c1";
const LATEST = "01a05500-0000-7000-8000-0000000000a2";

const PRESENTATION: EmailPresentation = {
  id: MESSAGE,
  lifecycle: "delivered",
  occurred_at: "2026-09-01T09:15:00Z",
  occurred_precision: "instant",
  summary: {
    activity_id: MESSAGE,
    occurred_at: "2026-09-01T09:15:00Z",
    occurred_precision: "instant",
    version: 3,
    subject: "Angebot Q4",
    preview: "Können wir Dienstag kurz sprechen?",
    display_status: "team",
    move: "needs_reply",
    attachment_count: 0,
  },
  body: "Können wir Dienstag kurz sprechen?",
  thread_key: "t1",
  from: [{ address: "ana@brandt.example", display_name: "Ana Sommer" }],
  to: [{ address: "lars@margince.example", display_name: null }],
  cc: [],
  bcc: [],
  bcc_withheld: false,
  attachments: [],
  links: [{ entity_type: "contact", entity_id: ANA }],
  thread: { members: [], next_cursor: null },
  access: {
    content_state: "available",
    display_status: "team",
    can_change: false,
    change_mode: "none",
  },
  can_reply: true,
  can_forward: true,
  can_relink: false,
  version: 3,
};

function drawer(
  initial = PRESENTATION,
  overrides: Record<string, () => Response> = {},
) {
  const sent = stubRoutes({
    [`GET /activities/${MESSAGE}/email-presentation`]: () =>
      jsonResponse(initial),
    // The composer keeps its words as a draft; the server echoes them back.
    "PUT /mail-drafts": () =>
      jsonResponse({
        id: "md-1",
        anchor_type: "contact",
        anchor_id: ANA,
        to: [],
        cc: [],
        bcc: [],
        subject: "",
        body: "",
        html_body: null,
        version: 1,
        agent_drafted: false,
        created_at: "2026-09-01T09:20:00Z",
        updated_at: "2026-09-01T09:20:00Z",
      }),
    // The reply composer reads the message it answers.
    [`GET /activities/${MESSAGE}`]: () =>
      jsonResponse({
        ...activity202,
        id: MESSAGE,
        subject: "Angebot Q4",
        direction: "inbound",
      }),
    ...overrides,
  });
  const view = render(
    <OpenEmailDrawer
      activityId={MESSAGE}
      zone={browserZone()}
      onClose={vi.fn()}
    />,
  );
  return { ...view, sent };
}

describe("the email drawer's verbs", () => {
  it("opens a new latest message on refresh without reopening folded messages", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let current = PRESENTATION;
    const latest: EmailPresentation = {
      ...PRESENTATION,
      id: LATEST,
      body: "The revised offer works for us.",
      summary: {
        ...PRESENTATION.summary,
        activity_id: LATEST,
        occurred_at: "2026-09-02T09:15:00Z",
      },
      occurred_at: "2026-09-02T09:15:00Z",
      from: [{ address: "buyer@example.test", display_name: "Latest sender" }],
    };
    const { queryClient } = drawer(PRESENTATION, {
      [`GET /activities/${MESSAGE}/email-presentation`]: () =>
        jsonResponse(current),
      [`GET /activities/${LATEST}/email-presentation`]: () =>
        jsonResponse(latest),
    });
    await user.click(
      await screen.findByRole("button", {
        name: /^AS\s*Ana Sommer/,
        expanded: true,
      }),
    );
    current = {
      ...PRESENTATION,
      thread: { members: [latest.summary], next_cursor: null },
    };
    await act(() =>
      queryClient.invalidateQueries({ queryKey: emailDetailKey(MESSAGE) }),
    );
    expect(
      await screen.findByRole("article", { name: "Latest sender" }),
    ).toBeTruthy();
    expect(screen.queryByRole("article", { name: "Ana Sommer" })).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: /^LS\s*Latest sender/,
        expanded: true,
      }),
    );
    await act(() =>
      queryClient.invalidateQueries({ queryKey: emailDetailKey(MESSAGE) }),
    );
    expect(screen.queryByRole("article", { name: "Latest sender" })).toBeNull();
    expect(screen.queryByRole("article", { name: "Ana Sommer" })).toBeNull();
  });

  it("orders equal-time messages consistently whichever message was opened", () => {
    const sibling = { ...PRESENTATION.summary, activity_id: LATEST };
    const fromOlder = threadOrder({
      ...PRESENTATION,
      thread: { members: [sibling], next_cursor: null },
    });
    const fromNewer = threadOrder({
      ...PRESENTATION,
      id: LATEST,
      summary: sibling,
      thread: { members: [PRESENTATION.summary], next_cursor: null },
    });
    expect(fromOlder.map((message) => message.activity_id)).toEqual([
      LATEST,
      MESSAGE,
    ]);
    expect(fromNewer).toEqual(fromOlder);
  });

  it("keeps a newer withheld message and its actions private", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const newest = {
      ...PRESENTATION.summary,
      activity_id: LATEST,
      occurred_at: "2026-09-02T09:15:00Z",
    };
    drawer(
      { ...PRESENTATION, thread: { members: [newest], next_cursor: null } },
      {
        [`GET /activities/${LATEST}/email-presentation`]: () =>
          jsonResponse({
            ...PRESENTATION,
            id: LATEST,
            body: "Private newer text",
            can_reply: true,
            can_forward: true,
            access: { ...PRESENTATION.access, content_state: "withheld" },
          }),
      },
    );
    expect(
      await screen.findByText(englishCopy["email.detail.withheldReason"]),
    ).toBeTruthy();
    expect(screen.queryByText("Private newer text")).toBeNull();
    const newestRow = within(screen.getByRole("list")).getAllByRole(
      "listitem",
    )[0];
    expect(newestRow).toBeDefined();
    if (!newestRow) throw new Error("Newest message is missing");
    expect(
      within(newestRow).queryByRole("button", { name: "Reply" }),
    ).toBeNull();
    expect(
      within(newestRow).queryByRole("button", { name: "Forward" }),
    ).toBeNull();
    await user.click(
      within(newestRow).getByRole("button", { name: "Collapse" }),
    );
    expect(
      screen.queryByText(englishCopy["email.detail.withheldReason"]),
    ).toBeNull();
  });

  it.each(["newest", "older"])(
    "sends a reply to the %s message from that message's actions",
    async (target) => {
      const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
      const latest: EmailPresentation = {
        ...PRESENTATION,
        id: LATEST,
        occurred_at: "2026-09-02T09:15:00Z",
        summary: {
          ...PRESENTATION.summary,
          activity_id: LATEST,
          occurred_at: "2026-09-02T09:15:00Z",
          subject: "Updated offer",
        },
        body: "The revised offer works for us.",
        from: [
          { address: "buyer@example.test", display_name: "Latest sender" },
        ],
      };
      const { sent } = drawer(
        {
          ...PRESENTATION,
          thread: {
            members: [PRESENTATION.summary, latest.summary],
            next_cursor: null,
          },
        },
        {
          [`GET /activities/${LATEST}/email-presentation`]: () =>
            jsonResponse(latest),
          [`GET /activities/${LATEST}`]: () =>
            jsonResponse({
              ...activity202,
              id: LATEST,
              subject: "Updated offer",
              direction: "inbound",
            }),
          [`POST /activities/${LATEST}/send-email`]: () =>
            jsonResponse(activity202, 202),
          [`POST /activities/${MESSAGE}/send-email`]: () =>
            jsonResponse(activity202, 202),
        },
      );
      await screen.findByText(latest.body ?? "");
      const rows = within(screen.getByRole("list")).getAllByRole("listitem");
      expect(rows).toHaveLength(2);
      expect(rows[0].textContent).toContain("The revised offer works for us.");
      expect(rows[1].textContent).toContain(
        "Können wir Dienstag kurz sprechen?",
      );

      expect(screen.getByRole("article", { name: "Ana Sommer" })).toBeTruthy();
      const message = screen.getByRole("article", {
        name: target === "older" ? "Ana Sommer" : "Latest sender",
      });
      await user.click(within(message).getByRole("button", { name: "Reply" }));
      await screen.findByRole("dialog", {
        name: target === "older" ? "Re: Angebot Q4" : "Re: Updated offer",
      });
      await user.type(screen.getByLabelText("To"), "buyer@example.test");
      await user.tab();
      writeMessage("Body", "Let us pick this up next week.");
      await pressSend(user);
      const repliedTo = target === "older" ? MESSAGE : LATEST;
      await waitFor(() =>
        expect(
          sent.some(
            (request) =>
              request.key === `POST /activities/${repliedTo}/send-email`,
          ),
        ).toBe(true),
      );
      expect(
        await screen.findByText(englishCopy["email.thread.replied"]),
      ).toBeTruthy();
    },
  );

  it("steps aside for a reply in the thread, and comes back when it closes", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    drawer();

    await user.click(await screen.findByRole("button", { name: "Reply" }));

    expect(
      await screen.findByRole("dialog", { name: "Re: Angebot Q4" }),
    ).toBeTruthy();
    await waitFor(() =>
      expect(screen.queryByRole("dialog", { name: "Angebot Q4" })).toBeNull(),
    );

    await user.click(screen.getByRole("button", { name: "Close" }));

    expect(
      await screen.findByRole("dialog", { name: "Angebot Q4" }),
    ).toBeTruthy();
  });

  it("forwards the message as a new email carrying its words", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const { sent } = drawer();

    await user.click(await screen.findByRole("button", { name: "Forward" }));

    expect(await screen.findByDisplayValue("Fwd: Angebot Q4")).toBeTruthy();
    // The forwarded words sit under a header, below where the reader writes.
    await waitFor(() =>
      expect(messageText("Body")).toContain(englishCopy["email.forwardHeader"]),
    );
    expect(messageText("Body")).toContain("Können wir Dienstag kurz sprechen?");
    // Its draft is kept on the message it carries, apart from the record's.
    const read = new URLSearchParams(
      sent.find((call) => call.key === "GET /mail-drafts")?.query,
    );
    expect(read.get("anchor_type")).toBe("forward");
    expect(read.get("anchor_id")).toBe(MESSAGE);
  });
});

it("says a mail without text has none, and offers no translation of it", async () => {
  drawer({
    ...PRESENTATION,
    body: "",
    summary: { ...PRESENTATION.summary, preview: "" },
  });

  expect(
    await screen.findByText(englishCopy["email.thread.noText"]),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: englishCopy["readerRendering.show"] }),
  ).toBeNull();
});

it("offers a mail with text in the reader's language", async () => {
  drawer();

  expect(
    await screen.findByRole("button", {
      name: englishCopy["readerRendering.show"],
    }),
  ).toBeTruthy();
  expect(screen.queryByText(englishCopy["email.thread.noText"])).toBeNull();
});

it("leaves the To line out of a forwarded header when the mail had no recipient", async () => {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  drawer({ ...PRESENTATION, to: [] });

  await user.click(await screen.findByRole("button", { name: "Forward" }));

  await waitFor(() =>
    expect(messageText("Body")).toContain(englishCopy["email.forwardHeader"]),
  );
  expect(messageText("Body")).toContain("From: Ana Sommer");
  expect(messageText("Body")).not.toContain("To:");
});

it("books with the sender of an incoming email and carries the message as context", async () => {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  drawer(
    {
      ...PRESENTATION,
      summary: { ...PRESENTATION.summary, direction: "inbound" },
      from: [{ address: "ana@brandt.example", contact_id: ANA }],
    },
    {
      [`GET /contacts/${ANA}`]: () =>
        jsonResponse({ id: ANA, attachable: true }),
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { activity: ["read", "create"] } })),
    },
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["record.moreActions"],
    }),
  );
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["scheduling.bookContact"],
    }),
  );
  expect(window.location.hash).toBe(
    `#/book/contact-${ANA}?activity=${MESSAGE}`,
  );
});

it.each([false, undefined, "forbidden"])(
  "hides booking when the sender contact cannot take activities: %s",
  async (attachable) => {
    const { queryClient } = drawer(
      {
        ...PRESENTATION,
        summary: { ...PRESENTATION.summary, direction: "inbound" },
        from: [{ address: "ana@brandt.example", contact_id: ANA }],
      },
      {
        "GET /me": () =>
          jsonResponse(
            meFixture({
              allow: { contact: ["read"], activity: ["read", "create"] },
            }),
          ),
        [`GET /contacts/${ANA}`]: () =>
          attachable === "forbidden"
            ? jsonResponse({ title: "Forbidden", status: 403 }, 403)
            : jsonResponse({ id: ANA, attachable }),
      },
    );
    await waitFor(() =>
      expect(queryClient.getQueryState(["contact", ANA])?.status).toBe(
        attachable === "forbidden" ? "error" : "success",
      ),
    );
    expect(
      screen.queryByRole("button", {
        name: englishCopy["scheduling.bookContact"],
      }),
    ).toBeNull();
  },
);

// A message whose delivery parked is drawn as not delivered, with why. Its
// scheduled entry is named as not sent, with the way back to the queue.
describe("a message that did not arrive", () => {
  const SCHEDULED = {
    id: "01a05500-0000-7000-8000-0000000000e1",
    activity_id: MESSAGE,
    status: "sent",
    scheduled_at: "2026-09-01T09:00:00Z",
    scheduled_tz: browserZone(),
    subject: "Angebot Q4",
    to: ["ana@brandt.example"],
    version: 2,
    created_at: "2026-08-31T09:00:00Z",
    updated_at: "2026-09-01T09:00:00Z",
  };
  const outbound = (
    delivery: EmailPresentation["summary"]["delivery"],
  ): EmailPresentation => ({
    ...PRESENTATION,
    summary: {
      ...PRESENTATION.summary,
      direction: "outbound",
      move: "none",
      delivery,
    },
  });

  it("says it was not delivered and why, and that its scheduled entry was not sent", async () => {
    drawer(
      outbound({
        state: "parked",
        reason: "channel refused the file",
        reason_code: "files_not_carried",
      }),
      {
        "GET /scheduled-sends": () =>
          jsonResponse([{ ...SCHEDULED, delivery_status: "parked" }]),
      },
    );
    expect(
      await screen.findByText(englishCopy["email.notDelivered"]),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["deliveryReason.filesNotCarried"]),
    ).toBeTruthy();
    expect(screen.queryByText("channel refused the file")).toBeNull();
    expect(await screen.findByText(/^Not sent: scheduled for/)).toBeTruthy();
    expect(screen.queryByText(/^Sent from the scheduled message/)).toBeNull();
    expect(
      screen.getByRole("link", { name: englishCopy["sched.openQueue"] }),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["email.move.waitingForThem"]),
    ).toBeNull();
  });

  it("says a send the provider never confirmed is unconfirmed, not failed", async () => {
    drawer(
      outbound({
        state: "parked",
        reason: "the provider never confirmed",
        reason_code: "outcome_unknown",
      }),
      {
        "GET /scheduled-sends": () =>
          jsonResponse([
            {
              ...SCHEDULED,
              delivery_status: "parked",
              delivery_reason_code: "outcome_unknown",
            },
          ]),
      },
    );
    expect(
      await screen.findByText(englishCopy["email.deliveryUnconfirmed"]),
    ).toBeTruthy();
    expect(
      await screen.findByText(/^Not confirmed: scheduled for/),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["email.notDelivered"])).toBeNull();
    expect(screen.queryByText(/^Not sent/)).toBeNull();
  });

  it("titles a bounce as sent back, since other recipients may have it", async () => {
    drawer(
      outbound({ state: "bounced", reason: "550", reason_code: "bounced" }),
      { "GET /scheduled-sends": () => jsonResponse([]) },
    );
    expect(await screen.findByText(englishCopy["email.sentBack"])).toBeTruthy();
    expect(screen.queryByText(englishCopy["email.notDelivered"])).toBeNull();
  });

  it("reads as a sent message once its delivery went", async () => {
    drawer(outbound({ state: "sent", delivered_at: "2026-09-01T09:00:05Z" }), {
      "GET /scheduled-sends": () =>
        jsonResponse([{ ...SCHEDULED, delivery_status: "sent" }]),
    });
    expect(
      await screen.findByText(/^Sent from the scheduled message/),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["email.notDelivered"])).toBeNull();
  });
});
