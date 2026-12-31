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
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { mailPreview } from "../../testing/controllermail.fixtures";
import { meFixture } from "../../testing/mefixture";
import { installFetchStub, meRoute } from "../../testing/story-utils";
import {
  day,
  jsonResponse,
  renderWorklist,
  row,
} from "../../testing/worklist.testkit";
import { NoticeCasesCard } from "./noticecases";

beforeEach(() => {
  // After the duty's deadline and in its year, so the date prints without one.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-09-01T09:00:00Z"));
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const CONTACT = "01a05500-0000-7000-8000-0000000000aa";
const OWED = row({
  id: "01a05500-0000-7000-8000-0000000000cc",
  source: "notice_case",
  kind: "art14",
  due_at: "2026-02-28T09:00:00Z",
  owner: { kind: "unassigned" },
  acquisition: {
    kind: "mailbox_history",
    occurred_at: null,
    captured_at: "2026-01-28T09:00:00Z",
    captured_by: "connector:gmail",
    captured_by_name: null,
  },
  subject: { type: "contact", id: CONTACT, label: "Steve Leichsenring" },
});

function dutyDay(duty = OWED) {
  return day({
    queue: [duty],
    summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
  });
}

// The server a writer meets: the queue with one duty, a /me that may update
// contacts, and every write recorded.
function stubDuty(duty = OWED, seat: "full" | "read" = "full") {
  const writes: { path: string; body: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = String(request ? request.url : input);
      const path = url.split("?")[0];
      const method = request?.method ?? init?.method ?? "GET";
      if (path.endsWith("/worklist")) {
        return jsonResponse(dutyDay(duty));
      }
      if (path.endsWith(`/privacy/notice-case-reviews/${OWED.id}`)) {
        return jsonResponse({
          id: OWED.id,
          contact_id: CONTACT,
          rule: "art14",
          due_at: "2026-02-28T09:00:00Z",
          state: "open",
          owner_user_id: null,
          attempts: 0,
          created_at: "2026-01-28T09:00:00Z",
        });
      }
      if (path.endsWith(`/contacts/${CONTACT}/consent/mail-preview`)) {
        const kind = new URL(url).searchParams.get("kind");
        return jsonResponse(
          mailPreview(
            kind === "privacy_notice"
              ? "privacy_notice"
              : "record_confirmation",
            "de",
            { to_address: "steve@kps.test" },
          ),
        );
      }
      if (path.endsWith("/me")) {
        return jsonResponse(
          meFixture({
            seat,
            allow: {
              contact: ["read", "update"],
              privacy_request: ["read", "update"],
            },
          }),
        );
      }
      if (method === "POST") {
        const text = request ? await request.text() : String(init?.body ?? "");
        writes.push({ path, body: text ? JSON.parse(text) : null });
        return jsonResponse({
          delivered_to: "steve@kps.test",
          expires_at: "2026-10-27T00:00:00Z",
          queued: true,
          sendable: true,
        });
      }
      return jsonResponse({ data: [] });
    }),
  );
  return writes;
}

// The duty is discharged from the drawer its Worklist row opens.
async function openDuty(user = userEvent.setup()) {
  renderWorklist();
  const opener = await screen.findByRole("button", {
    name: "Steve Leichsenring",
  });
  await user.click(opener);
  const drawer = await screen.findByRole("dialog", {
    name: "Steve Leichsenring",
  });
  return { user, opener, drawer };
}

describe("a privacy-notice duty in the Worklist", () => {
  it("says what the duty is and sends the notice from the row's own drawer", async () => {
    const writes = stubDuty();
    const { user } = await openDuty();

    expect(await screen.findByText(en["noticeDuty.what"])).toBeTruthy();
    expect(
      await screen.findByRole("button", {
        name: en["noticeDuty.askConfirm"],
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: en["noticeDuty.end"] }),
    ).toBeTruthy();

    await user.click(
      screen.getByRole("button", { name: en["noticeDuty.sendNotice"] }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["notice.sendTitle"],
    });
    expect(
      await within(dialog).findByText(
        "Informationen zur Verarbeitung Ihrer personenbezogenen Daten",
      ),
    ).toBeTruthy();
    expect(writes).toEqual([]);

    await user.click(
      within(dialog).getByRole("button", { name: en["notice.sendConfirm"] }),
    );
    expect(await screen.findByText(/Sent to steve@kps.test/)).toBeTruthy();
    expect(writes).toEqual([
      {
        path: expect.stringMatching(
          new RegExp(`/contacts/${CONTACT}/consent/privacy-notice$`),
        ),
        body: { language: "de" },
      },
    ]);
  });

  it("previews the confirmation request before asking, and Escape sends nothing", async () => {
    const writes = stubDuty();
    const { user, drawer } = await openDuty();

    await user.click(
      await screen.findByRole("button", {
        name: en["noticeDuty.askConfirm"],
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["controllerMail.confirmTitle"],
    });
    expect(
      await within(dialog).findByText("Ihre Kontaktdaten prüfen"),
    ).toBeTruthy();
    await user.keyboard("{Escape}");

    // Escape closes the preview alone; the duty stays open behind it.
    await waitFor(() => expect(dialog.isConnected).toBe(false));
    expect(writes).toEqual([]);
    expect(
      within(drawer).getByRole("button", { name: en["noticeDuty.sendNotice"] }),
    ).toBeTruthy();
  });

  it("starts on the drawer's title and gives focus back to the row on close", async () => {
    stubDuty();
    const { user, opener, drawer } = await openDuty();
    await screen.findByText(en["noticeDuty.what"]);
    expect(document.activeElement).toBe(
      within(drawer).getByRole("heading", {
        name: "Steve Leichsenring",
        level: 2,
      }),
    );
    await user.keyboard("{Escape}");
    await waitFor(() => expect(drawer.isConnected).toBe(false));
    expect(document.activeElement).toBe(opener);
  });

  it("keeps the way to the contact in the drawer", async () => {
    stubDuty();
    const { drawer } = await openDuty();
    const [contact] = await within(drawer).findAllByRole("link", {
      name: "Steve Leichsenring",
    });
    expect(contact?.getAttribute("href")).toContain(`#/contacts/${CONTACT}`);
  });

  it("says what the deadline rests on: how, when, who recorded it, and the rule", async () => {
    stubDuty();
    const { drawer } = await openDuty();

    const recorded = await screen.findByText(/Via Gmail$/);
    const facts = recorded.closest("dl");
    if (!(facts instanceof HTMLElement)) throw new Error("no fact list");
    expect(
      within(facts).getByText(en["notice.acq.mailboxHistory"]),
    ).toBeTruthy();
    expect(within(facts).getByText(en["noticeDuty.dateUnknown"])).toBeTruthy();
    // Who claimed it comes from the case, not from whose queue the row sits in.
    expect(
      await within(facts).findByText(en["notice.unassigned"]),
    ).toBeTruthy();
    expect(within(facts).getByText(en["notice.rule.art14"])).toBeTruthy();
    expect(within(facts).getByText(en["notice.ruleHint.art14"])).toBeTruthy();
    // The deadline itself heads them.
    expect(
      drawer.querySelector('[data-testid="why-now"]')?.textContent,
    ).toMatch(/due (Saturday )?28 February/);
  });

  it("says a duty with no evidence row has none, rather than a bare date", async () => {
    stubDuty({ ...OWED, acquisition: null });
    await openDuty();

    expect(await screen.findByText(en["notice.noAcquisition"])).toBeTruthy();
    expect(screen.queryByText(en["noticeDuty.obtainedOn"])).toBeNull();
  });

  it("offers a read seat no verb, even with the contact grant", async () => {
    stubDuty(OWED, "read");
    await openDuty();

    // The case read answers only once /me has, so the seat is known here.
    expect(await screen.findByText(en["notice.unassigned"])).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["noticeDuty.sendNotice"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["noticeDuty.askConfirm"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["noticeDuty.end"] }),
    ).toBeNull();
  });
});

it("reads a linked duty directly and invalidates the contact after sending", async () => {
  stubDuty();
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["contact360", CONTACT], { cached: true });
  const user = userEvent.setup();
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <NoticeCasesCard caseId={OWED.id} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await user.click(
    await screen.findByRole("button", { name: en["noticeDuty.sendNotice"] }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    await within(dialog).findByRole("button", {
      name: en["notice.sendConfirm"],
    }),
  );
  await screen.findByText(/Sent to steve@kps.test/);
  expect(client.getQueryState(["contact360", CONTACT])?.isInvalidated).toBe(
    true,
  );
  const calls = vi.mocked(fetch).mock.calls;
  expect(
    calls.some(([input]) =>
      String(input instanceof Request ? input.url : input)
        .split("?")[0]
        .endsWith("/worklist"),
    ),
  ).toBe(false);
});

it("shows an unavailable linked case without offering a send", async () => {
  installFetchStub({
    "GET /me": meRoute({
      privacy_request: ["read"],
      contact: ["read", "update"],
    }),
    "GET /privacy/notice-case-reviews/missing": () =>
      new Response(
        JSON.stringify({
          status: 404,
          type: "not_found",
          title: "Case unavailable",
        }),
        { status: 404, headers: { "Content-Type": "application/json" } },
      ),
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <NoticeCasesCard caseId="missing" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await screen.findByRole("alert");
  expect(
    screen.queryByRole("button", { name: en["noticeDuty.sendNotice"] }),
  ).toBeNull();
});
