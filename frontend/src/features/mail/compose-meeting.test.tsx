// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion
/** @vitest-environment happy-dom */
import { focusManager } from "@tanstack/react-query";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { writeMessage } from "../../design-system/richtext-testing";
import { ToastProvider } from "../../design-system/toast";
import { en as englishCopy } from "../../i18n/en";
import {
  installComposeClock,
  jsonResponse,
  pickWhy,
  pressSend,
  problemResponse,
  render,
  type Sent,
  stubRoutes,
  WHY_ASK,
} from "../../testing/compose.testkit";
import { meFixture } from "../../testing/mefixture";
import { MEETING_NOTE } from "./composemeeting";
import { ComposeWindow } from "./composewindow";

// The reason picker offers five answers. "Met in person" notes the meeting
// on the contact before the send. The line under the pick says what the answer
// does: only Marketing adds an unsubscribe link.

const MEETING = "POST /contacts/c-1/consent/qualifying-events";

// A rep who may write the contact, which noting a meeting on it needs.
const CONTACT_WRITER = {
  "GET /contacts/c-1": () =>
    jsonResponse({ id: "c-1", owner_id: "someone", writable: true }),
  "GET /me": () =>
    jsonResponse(
      meFixture({
        allow: {
          activity: ["read", "create", "update"],
          contact: ["read", "update"],
        },
      }),
    ),
};

function Composer({
  entityType = "contact",
}: Readonly<{ entityType?: string }>) {
  return (
    <ToastProvider>
      <ComposeWindow
        entityType={entityType as "contact"}
        entityId="c-1"
        contactId="c-1"
        recordAddress="a@x.com"
        open
        onClose={() => {}}
      />
    </ToastProvider>
  );
}

async function openAndWrite(
  user: UserEvent,
  entityType?: string,
  to = "a@x.com",
) {
  render(<Composer entityType={entityType} />);
  await screen.findByRole("combobox", { name: WHY_ASK });
  await user.type(screen.getByLabelText("To"), to);
  await user.tab();
  await user.type(screen.getByLabelText("Subject"), "Good to meet you");
  writeMessage("Body", "As promised at the fair, here is the overview.");
}

const count = (sent: Sent[], key: string) =>
  sent.filter((entry) => entry.key === key).length;

beforeEach(installComposeClock);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("we met in person", () => {
  it("asks nothing more than the pick", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes(CONTACT_WRITER);
    await openAndWrite(user);
    await pickWhy(user, "Met in person");

    expect(screen.queryByRole("textbox", { name: /where/i })).toBeNull();
    expect(screen.queryByLabelText("Date")).toBeNull();
  });

  it("notes the meeting first, then sends it as a requested follow-up", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () => jsonResponse({ id: "q-1" }, 201),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);

    await waitFor(() => expect(count(sent, "POST /emails")).toBe(1));
    const keys = sent.map((entry) => entry.key);
    expect(keys.indexOf(MEETING)).toBeLessThan(keys.indexOf("POST /emails"));
    expect(sent.find((entry) => entry.key === MEETING)?.body).toMatchObject({
      kind: "in_person",
      note: MEETING_NOTE,
    });
    expect(
      sent.find((entry) => entry.key === "POST /emails")?.body,
    ).toMatchObject({ communication_context: "requested_followup" });
  });

  it("notes one meeting once when the send is pressed again after a refusal", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () => jsonResponse({ id: "q-1" }, 201),
      "POST /emails": () =>
        problemResponse({ title: "Unavailable", status: 503 }, 503),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);
    await waitFor(() => expect(count(sent, "POST /emails")).toBe(1));
    await pressSend(user);

    await waitFor(() => expect(count(sent, "POST /emails")).toBe(2));
    expect(count(sent, MEETING)).toBe(1);
  });

  it("sends nothing when the meeting could not be noted, and gives the server's reason for a 403", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () =>
        problemResponse(
          { title: "Forbidden", detail: "Approval token missing", status: 403 },
          403,
        ),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);

    expect(await screen.findByText(/Approval token missing/)).toBeTruthy();
    expect(screen.queryByText(englishCopy["compose.met.failed"])).toBe(null);
    expect(screen.queryByText(englishCopy["compose.readOnly.contact"])).toBe(
      null,
    );
    expect(count(sent, "POST /emails")).toBe(0);
  });

  it("asks the server once after a 403 until the rep picks the meeting again", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () =>
        problemResponse(
          { title: "Forbidden", detail: "Approval token missing", status: 403 },
          403,
        ),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);
    await screen.findByText(/Approval token missing/);
    await pressSend(user);

    expect(screen.getByText(/Approval token missing/)).toBeTruthy();
    expect(count(sent, MEETING)).toBe(1);
    expect(count(sent, "POST /emails")).toBe(0);

    await pickWhy(user, "They asked for it");
    await pickWhy(user, "Met in person");
    await pressSend(user);
    await waitFor(() => expect(count(sent, MEETING)).toBe(2));
  });

  it("drops the server's reason once the rep picks another reason", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () =>
        problemResponse(
          { title: "Forbidden", detail: "Approval token missing", status: 403 },
          403,
        ),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);
    await screen.findByText(/Approval token missing/);

    await pickWhy(user, "They asked for it");
    expect(screen.queryByText(/Approval token missing/)).toBe(null);
  });

  it("keeps the meeting and notes it first when a re-read of the row fails", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let failing = false;
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      "GET /contacts/c-1": () =>
        failing
          ? problemResponse({ title: "Unavailable", status: 503 }, 503)
          : jsonResponse({ id: "c-1", owner_id: "someone", writable: true }),
      [MEETING]: () => jsonResponse({ id: "q-1" }, 201),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    const reads = count(sent, "GET /contacts/c-1");
    failing = true;
    focusManager.setFocused(false);
    focusManager.setFocused(true);
    await waitFor(() =>
      expect(count(sent, "GET /contacts/c-1")).toBeGreaterThan(reads),
    );
    await pressSend(user);

    await waitFor(() => expect(count(sent, "POST /emails")).toBe(1));
    const keys = sent.map((entry) => entry.key);
    expect(keys.indexOf(MEETING)).toBeGreaterThan(-1);
    expect(keys.indexOf(MEETING)).toBeLessThan(keys.indexOf("POST /emails"));
  });

  it("keeps the server's reason for a 403 when the re-read after it fails", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let failing = false;
    const sent = stubRoutes({
      ...CONTACT_WRITER,
      "GET /contacts/c-1": () =>
        failing
          ? problemResponse({ title: "Unavailable", status: 503 }, 503)
          : jsonResponse({ id: "c-1", owner_id: "someone", writable: true }),
      [MEETING]: () => {
        failing = true;
        return problemResponse(
          { title: "Forbidden", detail: "Approval token missing", status: 403 },
          403,
        );
      },
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    const reads = count(sent, "GET /contacts/c-1");
    await pressSend(user);

    await waitFor(() =>
      expect(count(sent, "GET /contacts/c-1")).toBeGreaterThan(reads),
    );
    expect(await screen.findByText(/Approval token missing/)).toBeTruthy();
    expect(count(sent, "POST /emails")).toBe(0);
  });

  it("keeps the try-again line for a meeting that failed for another reason", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes({
      ...CONTACT_WRITER,
      [MEETING]: () =>
        problemResponse({ title: "Unavailable", status: 503 }, 503),
    });
    await openAndWrite(user);
    await pickWhy(user, "Met in person");
    await pressSend(user);

    expect(
      await screen.findByText(englishCopy["compose.met.failed"]),
    ).toBeTruthy();
  });

  it("shows the server's own message for a 403 on the send of a contact the member may change", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes({
      ...CONTACT_WRITER,
      "POST /emails": () =>
        problemResponse(
          { title: "Forbidden", detail: "Approval token missing", status: 403 },
          403,
        ),
    });
    await openAndWrite(user);
    await pickWhy(user, "They asked for it");
    await pressSend(user);

    expect(await screen.findByText(/Approval token missing/)).toBeTruthy();
    expect(screen.queryByText(englishCopy["compose.readOnly.contact"])).toBe(
      null,
    );
  });

  it("is not offered where the composer has no contact to note it on", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes(CONTACT_WRITER);
    await openAndWrite(user, "company");
    await user.click(screen.getByRole("combobox", { name: WHY_ASK }));

    expect(
      screen.queryByRole("option", { name: englishCopy["compose.why.met"] }),
    ).toBe(null);
    expect(
      screen.getByRole("option", { name: englishCopy["compose.why.asked"] }),
    ).toBeTruthy();
  });
});

describe("a meeting is noted only on the contact the mail goes to", () => {
  it("is not offered when the mail goes to someone other than the record", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes(CONTACT_WRITER);
    await openAndWrite(user, "contact", "bob@x.com");
    await user.click(screen.getByRole("combobox", { name: WHY_ASK }));

    expect(
      screen.queryByRole("option", { name: englishCopy["compose.why.met"] }),
    ).toBe(null);
  });

  it("is not offered once someone else is copied", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes(CONTACT_WRITER);
    await openAndWrite(user);
    await user.click(screen.getByRole("button", { name: "Cc and Bcc" }));
    await user.type(screen.getByLabelText("Cc"), "bob@x.com");
    await user.tab();
    await user.click(screen.getByRole("combobox", { name: WHY_ASK }));

    expect(
      screen.queryByRole("option", { name: englishCopy["compose.why.met"] }),
    ).toBe(null);
  });
});

describe("what each answer does to the message", () => {
  it("says only Marketing adds an unsubscribe link", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes();
    await openAndWrite(user);

    await pickWhy(user, "Marketing");
    expect(
      await screen.findByText(
        /Adds an unsubscribe link and the company footer/,
      ),
    ).toBeTruthy();

    await pickWhy(user, "Existing customer");
    expect(
      await screen.findByText(englishCopy["compose.whyHint.customer"]),
    ).toBeTruthy();
    expect(screen.queryByText(/Adds an unsubscribe link/)).toBe(null);
  });
});

describe("a contact the member may only read", () => {
  const READ_ONLY = {
    ...CONTACT_WRITER,
    "GET /contacts/c-1": () =>
      jsonResponse({ id: "c-1", owner_id: "u-owner", writable: false }),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: "u-owner", display_name: "Mira Voss" }] }),
    "GET /records/contact/c-1/edit-access-request": () =>
      new Response(null, { status: 204 }),
  };

  it("says so, keeps Send off and offers no meeting", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes(READ_ONLY);
    await openAndWrite(user);

    const notice = await screen.findByText(
      englishCopy["compose.readOnly.contact"],
    );
    expect(notice.closest('[role="status"]')).toBe(null);
    const ask = await screen.findByRole("button", {
      name: /Ask Mira Voss for edit access/,
    });
    expect(ask.classList.contains("btn-ghost")).toBe(true);
    const send = screen.getByRole("button", { name: /^send/i });
    expect(send.hasAttribute("disabled")).toBe(true);
    await user.click(screen.getByRole("combobox", { name: WHY_ASK }));
    expect(
      screen.queryByRole("option", { name: englishCopy["compose.why.met"] }),
    ).toBe(null);
    expect(count(sent, "POST /emails")).toBe(0);
  });

  it("shows no read-only line for a contact the member may change", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    stubRoutes(CONTACT_WRITER);
    await openAndWrite(user);

    expect(screen.queryByText(englishCopy["compose.readOnly.contact"])).toBe(
      null,
    );
    await user.click(screen.getByRole("combobox", { name: WHY_ASK }));
    expect(
      screen.getByRole("option", { name: englishCopy["compose.why.met"] }),
    ).toBeTruthy();
  });

  it("turns Send on when the row becomes writable while the window is open", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let writable = false;
    stubRoutes({
      ...READ_ONLY,
      "GET /contacts/c-1": () =>
        jsonResponse({ id: "c-1", owner_id: "u-owner", writable }),
    });
    await openAndWrite(user);
    await screen.findByText(englishCopy["compose.readOnly.contact"]);

    writable = true;
    focusManager.setFocused(false);
    focusManager.setFocused(true);

    await waitFor(() =>
      expect(screen.queryByText(englishCopy["compose.readOnly.contact"])).toBe(
        null,
      ),
    );
    const send = screen.getByRole("button", { name: /^send/i });
    expect(send.hasAttribute("disabled")).toBe(false);
  });

  it("trusts no row once a re-read fails", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    let failing = false;
    stubRoutes({
      ...READ_ONLY,
      "GET /contacts/c-1": () =>
        failing
          ? problemResponse({ title: "Unavailable", status: 503 }, 503)
          : jsonResponse({ id: "c-1", owner_id: "u-owner", writable: false }),
    });
    await openAndWrite(user);
    await screen.findByText(englishCopy["compose.readOnly.contact"]);

    failing = true;
    focusManager.setFocused(false);
    focusManager.setFocused(true);

    await waitFor(() =>
      expect(screen.queryByText(englishCopy["compose.readOnly.contact"])).toBe(
        null,
      ),
    );
  });
});
