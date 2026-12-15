/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import {
  messageText,
  writeMessage,
} from "../../design-system/richtext-testing";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  emptyPage,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import {
  activity202,
  ChannelReplyHost,
  installComposeClock,
  NO_VOICE_PROFILE,
} from "../../testing/compose.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import { BriefScreen } from "./brief";

vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

beforeEach(() => installComposeClock());

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.localStorage.clear();
  window.sessionStorage.clear();
  window.location.hash = "";
});

const mailRow = (id: string, over: Partial<HomeDealRow> = {}): HomeDealRow =>
  dealRow(id, "act_now", {
    action: { kind: "email", label: { verb: "Write", object: "Ana" } },
    source: { kind: "request", ref: { type: "activity", id: `mail-${id}` } },
    contact: {
      id: `contact-${id}`,
      name: "Ana Kessler",
      has_phone: false,
      has_email: true,
      call: { permitted: false, verdict: "unknown", consent_recorded: false },
      email: { permitted: true, verdict: "allowed", consent_recorded: true },
      missing: [],
    },
    ...over,
  } as Partial<HomeDealRow>);

type SendAnswer = () => Response | Promise<Response>;

/** Home with a mail row and a second deal, and the server's answers to the send in order. */
function stubHome(
  sends: SendAnswer[],
  first = mailRow("a"),
  second = dealRow("b", "act_now", { rank: 2 }),
  over: Parameters<typeof stubApi>[0] = {},
) {
  let left = false;
  const keys: (string | null)[] = [];
  const calls = stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([
          left
            ? { ...first, state: "waiting", counts_for_today: false }
            : first,
          second,
        ]),
      ),
    "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
    "GET /voice-profiles": () => jsonResponse(NO_VOICE_PROFILE),
    "GET /shared-mailboxes/replyable": () => jsonResponse({ data: [] }),
    "GET /activities": () => jsonResponse(emptyPage),
    "GET /deals/a": () => jsonResponse({ id: "a", name: "Deal a" }),
    "POST /emails:sign-off": () => jsonResponse({}),
    "PUT /mail-drafts": (body) =>
      jsonResponse({
        ...(body as object),
        id: "draft-a",
        version: 1,
        agent_drafted: false,
        created_at: "2026-08-31T05:00:00Z",
        updated_at: "2026-08-31T05:00:00Z",
      }),
    "GET /mail-drafts": () => new Response(null, { status: 204 }),
    "GET /activities/mail-a": () =>
      jsonResponse({ ...activity202, id: "mail-a", direction: "inbound" }),
    "GET /activities/mail-a/reply-recipient": () =>
      jsonResponse({ address: "ana@kessler.test", mailbox_user_ids: [] }),
    "POST /activities/mail-a/draft-email": () =>
      jsonResponse({
        subject: "Re: Q3",
        body: "Guten Tag Frau Kessler,",
        to: ["ana@kessler.test"],
        ai_generated: true,
        ai_disclosure: "Drafted with AI assistance. Review before sending.",
        draft_ref: "vd-a",
      }),
    ...over,
  });
  const passOn = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = new Request(input, init);
      if (!request.url.endsWith("/activities/mail-a/send-email")) {
        return passOn(input, init);
      }
      keys.push(request.headers.get("Idempotency-Key"));
      const answer = await (sends[keys.length - 1] ?? sends.at(-1))?.();
      if (!answer) throw new Error("no answer stubbed");
      left = answer.ok;
      return answer;
    }),
  );
  return { calls, keys };
}

const accepted: SendAnswer = () =>
  jsonResponse({ ...activity202, id: "sent-1" }, 202);

async function openDraft() {
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: /^Work through \d+$/ }),
  );
  const pane = await screen.findByRole("region", {
    name: en["home.draft.title"],
  });
  await user.click(
    await within(pane).findByRole("button", { name: en["compose.draftReply"] }),
  );
  await waitFor(() => expect(messageText("Body")).toContain("Guten Tag"));
  return { user, pane };
}

const sendButton = (pane: HTMLElement) =>
  within(pane).getByRole("button", { name: en["home.draft.sendReply"] });

it("asks the model for nothing until the seller presses its draft control", async () => {
  const { calls } = stubHome([accepted]);
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: /^Work through \d+$/ }),
  );
  const pane = await screen.findByRole("region", {
    name: en["home.draft.title"],
  });
  await within(pane).findByRole("button", { name: en["compose.draftReply"] });
  expect(calls.some((call) => call.path.endsWith("/draft-email"))).toBe(false);
  expect(messageText("Body")).toBe("");
});

it("sends nothing on Enter or Cmd+Enter in the draft, and the arrows stay in the text", async () => {
  const { keys } = stubHome([accepted]);
  const { user, pane } = await openDraft();
  await user.click(
    within(pane).getByRole("button", { name: en["compose.editDraft"] }),
  );
  const body = within(pane).getByRole("textbox", { name: "Body" });
  expect(document.activeElement).toBe(body);
  for (const key of [
    { key: "Enter" },
    { key: "Enter", metaKey: true },
    { key: "Enter", ctrlKey: true },
    { key: "ArrowDown" },
  ]) {
    fireEvent.keyDown(body, key);
  }
  expect(keys).toEqual([]);
  expect(
    within(screen.getByRole("dialog")).getByRole("heading", {
      name: "Deal a",
    }),
  ).not.toBeNull();
});

it("sends on Send reply, moves on to the next row and lists the mail as Sent without Undo", async () => {
  const { keys } = stubHome([accepted]);
  const { user, pane } = await openDraft();
  expect(within(pane).getByText("ana@kessler.test")).not.toBeNull();
  await waitFor(() =>
    expect(sendButton(pane).hasAttribute("disabled")).toBe(false),
  );
  await user.click(sendButton(pane));
  expect(
    await within(screen.getByRole("dialog")).findByRole("heading", {
      name: "Deal b",
    }),
  ).not.toBeNull();
  expect(keys).toHaveLength(1);
  const log = screen.getByRole("region", { name: en["home.outcome.logged"] });
  expect(within(log).getByText("Sent: Deal a")).not.toBeNull();
  expect(within(log).queryByRole("button")).toBeNull();
});

it("asks again with the same key when the connection is cut, and holds the words until it knows", async () => {
  let answer: (response: Response) => void = () => {};
  const { keys } = stubHome([
    () => Promise.reject(new TypeError("Failed to fetch")),
    () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      }),
  ]);
  const { user, pane } = await openDraft();
  await waitFor(() =>
    expect(sendButton(pane).hasAttribute("disabled")).toBe(false),
  );
  await user.click(sendButton(pane));
  await waitFor(() =>
    expect(
      screen.getAllByText(en["compose.checkingSent"]).length,
    ).toBeGreaterThan(1),
  );
  expect(
    within(pane)
      .getByRole("textbox", { name: "Body" })
      .getAttribute("contenteditable"),
  ).not.toBe("true");
  await vi.advanceTimersByTimeAsync(2_500);
  await waitFor(() => expect(keys).toHaveLength(2));
  expect(keys[0]).not.toBeNull();
  expect(keys[1]).toBe(keys[0]);
  answer(jsonResponse({ ...activity202, id: "sent-1" }, 202));
  expect(
    await within(screen.getByRole("dialog")).findByRole("heading", {
      name: "Deal b",
    }),
  ).not.toBeNull();
  expect(keys).toHaveLength(2);
});

it("keeps the words when the seller leaves right after typing them", async () => {
  const { calls } = stubHome([accepted]);
  const { user } = await openDraft();
  writeMessage("Body", "Guten Tag Frau Kessler, danke");
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  await user.click(within(queue).getByRole("button", { name: /Deal b/ }));
  await waitFor(() =>
    expect(
      calls.filter((call) => call.method === "PUT").at(-1)?.body,
    ).toMatchObject({ body: "Guten Tag Frau Kessler, danke" }),
  );
});

it("shows a deal with another open request again after the mail", async () => {
  stubHome([accepted], mailRow("a", { more_requests: 1 }));
  const { user, pane } = await openDraft();
  await waitFor(() =>
    expect(sendButton(pane).hasAttribute("disabled")).toBe(false),
  );
  await user.click(sendButton(pane));
  await waitFor(() =>
    expect(
      screen.queryByRole("region", { name: en["home.draft.title"] }),
    ).toBeNull(),
  );
  expect(screen.getByText("Sent: Deal a")).not.toBeNull();
});

it("keeps words typed while an earlier save was still out", async () => {
  let land: () => void = () => {};
  const held = new Promise<void>((resolve) => {
    land = resolve;
  });
  let version = 0;
  const { calls } = stubHome([accepted], undefined, undefined, {
    "PUT /mail-drafts": async (body) => {
      version += 1;
      const mine = version;
      if (mine === 1) await held;
      return jsonResponse({
        ...(body as object),
        id: "draft-a",
        version: mine,
        agent_drafted: false,
        created_at: "2026-08-31T05:00:00Z",
        updated_at: "2026-08-31T05:00:00Z",
      });
    },
  });
  const puts = () => calls.filter((call) => call.method === "PUT");
  const { user } = await openDraft();
  await vi.advanceTimersByTimeAsync(1_200);
  await waitFor(() => expect(puts()).toHaveLength(1));
  writeMessage("Body", "The last words");
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  await user.click(within(queue).getByRole("button", { name: /Deal b/ }));
  expect(puts()).toHaveLength(1);
  land();
  await waitFor(() => expect(puts()).toHaveLength(2));
  expect(puts()[1]?.body).toMatchObject({ body: "The last words" });
});

it("offers no new conversation when the message to answer cannot be read", async () => {
  stubHome([accepted], undefined, undefined, {
    "GET /activities/mail-a": () => jsonResponse({ status: 503 }, 503),
  });
  const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
  render(
    <ChannelReplyHost>
      <BriefScreen />
    </ChannelReplyHost>,
  );
  await user.click(
    await screen.findByRole("button", { name: /^Work through \d+$/ }),
  );
  expect(await screen.findByText(en["compose.threadFailed"])).not.toBeNull();
  expect(
    screen.queryByRole("region", { name: en["home.draft.title"] }),
  ).toBeNull();
});

it("leaves the next deal's draft open when an earlier mail is known to have left", async () => {
  let answer: (response: Response) => void = () => {};
  const { keys } = stubHome(
    [
      () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    ],
    undefined,
    mailRow("b", { rank: 2, source: { kind: "none" } }),
    {
      "GET /deals/b": () => jsonResponse({ id: "b", name: "Deal b" }),
      "GET /deals/b/coverage": () => jsonResponse({ stakeholders: [] }),
    },
  );
  const { user, pane } = await openDraft();
  await waitFor(() =>
    expect(sendButton(pane).hasAttribute("disabled")).toBe(false),
  );
  await user.click(sendButton(pane));
  await waitFor(() => expect(keys).toHaveLength(1));
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  await user.click(within(queue).getByRole("button", { name: /Deal b/ }));
  await vi.advanceTimersByTimeAsync(400);
  await waitFor(() =>
    expect(
      screen.getByRole("region", { name: en["home.draft.title"] }),
    ).not.toBeNull(),
  );
  writeMessage("Body", "Hello b");
  answer(jsonResponse({ ...activity202, id: "sent-1" }, 202));
  expect(await screen.findByText("Sent: Deal a")).not.toBeNull();
  expect(messageText("Body")).toBe("Hello b");
});

it("stays on the next row when Home lists the answered deal again for another reason", async () => {
  const first = mailRow("a");
  const second = dealRow("b", "act_now", { rank: 2 });
  const home = stubHome([accepted], first, second, {
    "GET /home/deals": () => {
      const again = dealRow("a", "review");
      return jsonResponse(
        homeDeals([home.keys.length > 0 ? again : first, second]),
      );
    },
  });
  const { user, pane } = await openDraft();
  await waitFor(() =>
    expect(sendButton(pane).hasAttribute("disabled")).toBe(false),
  );
  await user.click(sendButton(pane));
  expect(await screen.findByText("Sent: Deal a")).not.toBeNull();
  const queue = screen.getByRole("list", { name: en["brief.queue.title"] });
  await waitFor(() =>
    expect(
      within(queue).getByRole("button", { name: /Deal a.*Review/ }),
    ).not.toBeNull(),
  );
  expect(
    within(screen.getByRole("dialog")).getByRole("heading", {
      name: "Deal b",
    }),
  ).not.toBeNull();
});
