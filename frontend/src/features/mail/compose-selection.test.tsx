/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { takesPress } from "../../design-system/pressable";
import {
  messageText,
  writeMessage,
} from "../../design-system/richtext-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { draftButton } from "../../testing/composedraft.testkit";
import { CONNECTED_ROSTER } from "../../testing/mailroster.testkit";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
} from "../../testing/sendpermission.testkit";
import { ComposeWindow } from "./composewindow";

type Activity = components["schemas"]["Activity"];
function email(
  id: string,
  subject: string,
  direction: "inbound" | "outbound" = "inbound",
): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    id,
    kind: "email",
    subject,
    body: `Full text of ${subject}.\n\nA second paragraph beyond the preview.`,
    direction,
    thread_key: "pricing",
    occurred_at: "2026-09-01T09:00:00Z",
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: "2026-09-01T09:00:00Z",
    updated_at: "2026-09-01T09:00:00Z",
    content_state: "available",
    email_summary: {
      activity_id: id,
      subject,
      preview: "Short preview",
      counterparty: "Ada",
      occurred_at: "2026-09-01T09:00:00Z",
      occurred_precision: "instant",
      direction,
      display_status: "team",
      attachment_count: 0,
      move: "needs_reply",
      version: 1,
    },
  };
}
const first = email("a1", "Pricing");
const second = email("a2", "Re: Delivery", "outbound");
function json(body: unknown) {
  return new Response(JSON.stringify(body), {
    headers: { "Content-Type": "application/json" },
  });
}

function setup(
  draftReply?: () => Promise<Response>,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  anchor = first,
  activityId?: string,
) {
  const requests: { path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request
          ? input
          : new Request(new URL(String(input), "https://test.local"), init);
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      const body: unknown =
        request.method === "GET" ? undefined : await request.clone().json();
      if (request.method !== "GET") requests.push({ path, body });
      if (isPreviewDoor(path))
        return json(allowedPreview(previewedAddresses(body)));
      if (path.endsWith("/draft-email"))
        return draftReply
          ? draftReply()
          : json({
              subject: "Re: Delivery",
              body: "The generated reply.",
              to: ["ada@example.test"],
            });
      if (path.endsWith("/reply-recipient"))
        return json({ address: "ada@example.test", mailbox_user_ids: [] });
      if (path === "/activities/a1") return json(anchor);
      if (path === "/activities/a2") return json(second);
      if (path === "/activities")
        return json({ data: [anchor, second], page: { has_more: false } });
      if (path === "/connectors") return json(CONNECTED_ROSTER);
      if (path === "/voice-profiles") return json({ data: [] });
      return json({});
    }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ComposeWindow
          activityId={activityId}
          entityType="contact"
          entityId="c1"
          contactId="c1"
          open
          onClose={vi.fn()}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return requests;
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type User = ReturnType<typeof userEvent.setup>;

// The record's threads sit in a menu behind the bar above the fields. Opens it
// when it is shut, and reads inside it so the bar's own line never matches.
async function threadMenu(user: User) {
  const shown = () =>
    document.querySelector<HTMLElement>(".compose-threadmenu");
  if (!shown()) {
    await user.click(
      await screen.findByRole("button", {
        name: /(Continue a thread|Change)$/,
      }),
    );
  }
  const menu = shown();
  if (!menu) throw new Error("the thread menu is shut");
  return within(menu);
}

async function pick(user: User, name: RegExp) {
  const menu = await threadMenu(user);
  await user.click(menu.getByRole("button", { name }));
}

// A message of the marked thread, by its row under the thread.
async function pickMessage(user: User, name: RegExp) {
  const menu = await threadMenu(user);
  await user.click(
    within(menu.getByRole("listitem", { name })).getByRole("button", {
      name: /Pricing/,
    }),
  );
}

it("requires a purpose for a new AI email, then sends that purpose to the contact writer", async () => {
  const user = userEvent.setup();
  const requests = setup();
  const draft = draftButton();
  expect(draft.hasAttribute("disabled")).toBe(true);
  await user.type(
    screen.getByPlaceholderText(englishCopy["compose.newIntent"]),
    "Offer a discovery call",
  );
  await user.click(draft);
  await waitFor(() =>
    expect(requests).toContainEqual({
      path: "/contacts/c1/draft-email",
      body: { intent: "Offer a discovery call" },
    }),
  );
});

it("selects the exact message, normalizes the reply subject, and restores each draft when switching", async () => {
  const user = userEvent.setup();
  const requests = setup();
  writeMessage("Body", "My new email");
  await pick(user, /Pricing/);
  await waitFor(() => {
    expect(screen.getByDisplayValue("Re: Pricing")).toBeTruthy();
    expect(messageText("Body")).toBe("");
  });
  writeMessage("Body", "Answer to pricing");
  await pick(user, /Re: Delivery/);
  await waitFor(() => {
    expect(screen.getByDisplayValue("Re: Delivery")).toBeTruthy();
    expect(messageText("Body")).toBe("");
  });
  expect(screen.getByText(/Following up on/)).toBeTruthy();
  await user.click(draftButton());
  await waitFor(() => expect(messageText("Body")).toBe("The generated reply."));
  expect(
    requests.some((request) => request.path === "/activities/a2/draft-email"),
  ).toBe(true);
  // Back to the first message, through its row under the marked thread.
  await pickMessage(user, /^Pricing/);
  await waitFor(() => expect(messageText("Body")).toBe("Answer to pricing"));
  const menu = await threadMenu(user);
  expect(
    menu.getByRole("button", { name: /Pricing/ }).getAttribute("aria-pressed"),
  ).toBe("true");
  await user.click(menu.getByRole("button", { name: "New email" }));
  await waitFor(() => expect(messageText("Body")).toBe("My new email"));
  // Three switches, each through the thread menu, wait more than the default
  // ceiling covers.
}, 30_000);

it("ignores a delayed draft after selecting another message", async () => {
  const user = userEvent.setup();
  let finish: ((response: Response) => void) | undefined;
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const requests = setup(
    () =>
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
    client,
  );
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  await user.click(draftButton());
  await waitFor(() =>
    expect(
      requests.some((request) => request.path === "/activities/a1/draft-email"),
    ).toBe(true),
  );
  await pick(user, /Re: Delivery/);
  await screen.findByDisplayValue("Re: Delivery");
  writeMessage("Body", "Keep my follow-up");
  finish?.(
    json({
      subject: "Re: Pricing",
      body: "Late answer",
      to: ["wrong@example.test"],
    }),
  );
  await waitFor(() => expect(client.isMutating()).toBe(0));
  expect(messageText("Body")).toBe("Keep my follow-up");
  expect(screen.queryByText("wrong@example.test")).toBeNull();
});

it("previews full paragraphs without changing the reply target", async () => {
  const user = userEvent.setup();
  setup();
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  const menu = await threadMenu(user);
  fireEvent.click(
    within(menu.getByRole("listitem", { name: /Re: Delivery/ })).getByRole(
      "button",
      { name: "Preview" },
    ),
  );
  expect(await screen.findByText(/Full text of Re: Delivery\./)).toBeTruthy();
  expect(
    screen.getByText(/A second paragraph beyond the preview\./),
  ).toBeTruthy();
  expect(screen.getByDisplayValue("Re: Pricing")).toBeTruthy();
});

it("keeps edits made while the selected email's AI draft is in flight", async () => {
  const user = userEvent.setup();
  let finish: ((response: Response) => void) | undefined;
  setup(
    () =>
      new Promise<Response>((resolve) => {
        finish = resolve;
      }),
  );
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  await user.click(draftButton());
  await waitFor(() => expect(finish).toBeTypeOf("function"));
  writeMessage("Body", "My answer written while waiting");
  finish?.(json({ subject: "Re: Pricing", body: "Late generated text" }));
  await screen.findByText(englishCopy["compose.draftKept"]);
  expect(messageText("Body")).toBe("My answer written while waiting");
});

it("frees Send once a switch leaves the reply whose Cc held refused text", async () => {
  const user = userEvent.setup();
  setup();
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  await user.click(screen.getByRole("button", { name: "Cc and Bcc" }));
  await user.type(screen.getByRole("combobox", { name: "Cc" }), "nope{Enter}");
  const send = () =>
    screen.getByRole<HTMLButtonElement>("button", { name: "Send" });
  expect(send().getAttribute("aria-disabled")).toBe("true");

  await pick(user, /Re: Delivery/);
  await screen.findByDisplayValue("Re: Delivery");

  // The new thread is checked first; its answer frees Send.
  await waitFor(() => expect(takesPress(send())).toBe(true));
  expect(screen.queryByText(/Not an email address/)).toBeNull();
});

it("preserves recipient choices and instructions separately for each reply", async () => {
  const user = userEvent.setup();
  setup();
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  await user.click(screen.getByRole("button", { name: "Cc and Bcc" }));
  await user.type(
    screen.getByRole("combobox", { name: "Cc" }),
    "finance@example.test{Enter}",
  );
  await user.type(
    screen.getByRole("combobox", { name: "Bcc" }),
    "archive@example.test{Enter}",
  );
  draftButton();
  await user.type(
    screen.getByPlaceholderText(englishCopy["compose.replyIntent"]),
    "Confirm the price",
  );
  await pick(user, /Re: Delivery/);
  await screen.findByDisplayValue("Re: Delivery");
  expect(screen.queryByText("finance@example.test")).toBeNull();
  expect(screen.queryByText("archive@example.test")).toBeNull();
  await pickMessage(user, /^Pricing/);
  expect(screen.getByText("finance@example.test")).toBeTruthy();
  expect(screen.getByText("archive@example.test")).toBeTruthy();
  expect(screen.getByDisplayValue("Confirm the price")).toBeTruthy();
});

it("leaves a subjectless reply editable without inserting a display placeholder", async () => {
  setup(undefined, undefined, email("a1", ""), "a1");
  await screen.findByText(/Replying to/);
  expect(
    screen.getByRole("textbox", { name: "Subject" }).getAttribute("value"),
  ).toBe("");
});

it("retries a failed selected-message read before enabling reply drafting", async () => {
  const user = userEvent.setup();
  setup();
  const fetcher = vi.mocked(fetch);
  const original = fetcher.getMockImplementation();
  if (!original) throw new Error("Missing test transport");
  let failed = false;
  fetcher.mockImplementation((input, init) => {
    const url = input instanceof Request ? input.url : String(input);
    if (url.endsWith("/activities/a1") && !failed) {
      failed = true;
      return Promise.resolve(
        new Response(JSON.stringify({ title: "Unavailable" }), {
          status: 503,
          headers: { "Content-Type": "application/problem+json" },
        }),
      );
    }
    return original(input, init);
  });
  await pick(user, /Pricing/);
  const menu = await threadMenu(user);
  await menu.findByText(englishCopy["state.failed"]);
  expect(draftButton().hasAttribute("disabled")).toBe(true);
  await user.click(menu.getByRole("button", { name: "Retry" }));
  await screen.findByDisplayValue("Re: Pricing");
  expect(draftButton().hasAttribute("disabled")).toBe(false);
});

it("keeps withheld thread entries unreadable and unavailable as reply targets", async () => {
  const user = userEvent.setup();
  setup(
    undefined,
    undefined,
    { ...first, content_state: "withheld", body: undefined },
    "a2",
  );
  await screen.findByDisplayValue("Re: Delivery");
  const menu = await threadMenu(user);
  const held = within(await menu.findByRole("listitem", { name: /Pricing/ }));
  expect(held.queryByRole("button")).toBeNull();
  expect(held.queryByText(/Full text/)).toBeNull();
});

it("files a delayed upload on the draft that started it, even after switching", async () => {
  const user = userEvent.setup();
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  setup(undefined, client);
  const fetcher = vi.mocked(fetch);
  const original = fetcher.getMockImplementation();
  if (!original) throw new Error("Missing test transport");
  let finish: ((response: Response) => void) | undefined;
  fetcher.mockImplementation((input, init) => {
    if (input === "/v1/attachments" && init?.method === "POST") {
      return new Promise<Response>((resolve) => {
        finish = resolve;
      });
    }
    return original(input, init);
  });
  await pick(user, /Pricing/);
  await screen.findByDisplayValue("Re: Pricing");
  await user.click(screen.getByRole("button", { name: /Attach/ }));
  await user.upload(
    screen.getByLabelText("Upload file"),
    new File(["Offer"], "pricing.txt", { type: "text/plain" }),
  );
  await waitFor(() => expect(finish).toBeTypeOf("function"));
  await pick(user, /Re: Delivery/);
  await screen.findByDisplayValue("Re: Delivery");
  finish?.(json({ id: "file-a", filename: "pricing.txt", byte_size: 5 }));
  await waitFor(() => expect(client.isMutating()).toBe(0));
  expect(screen.queryByText(/pricing.txt/)).toBeNull();
  await pickMessage(user, /^Pricing/);
  expect(await screen.findByText(/pricing.txt/)).toBeTruthy();
  // Two switches through the thread menu and an upload wait more than the
  // default ceiling covers.
}, 30_000);
