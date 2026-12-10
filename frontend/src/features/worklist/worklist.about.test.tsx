/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import {
  day,
  renderWorklist,
  row,
  stub,
  type WorklistItem,
} from "../../testing/worklist.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Every other row names and links its record on its title (`itemTitle`,
// `rowHref`); a message names its sender as text and draws no title line, so
// it is the one row that links the record it is about in its facts line.
it("links the record a message row is about", async () => {
  stub(
    day({
      queue: [
        row({
          id: "w1",
          source: "customer_waiting",
          category: "customer_waiting",
          title: "Meet next Tues?",
          subject: {
            type: "contact",
            id: "01a05500-0000-7000-8000-000000000009",
            label: "Sonya Beck",
          },
          email_summary: {
            activity_id: "mail-1",
            subject: "Meet next Tues?",
            preview: "Let's meet next Tues instead of Monday.",
            occurred_at: "2026-09-03T16:46:00Z",
            occurred_precision: "instant",
            direction: "inbound",
            counterparty: "Sonya Beck",
            attachment_count: 0,
            move: "needs_reply",
            display_status: "team",
            version: 1,
          },
        }),
      ],
      summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();

  // The pane beside the queue names her too; the row's own link is the one
  // in its chip line.
  await screen.findAllByRole("link", { name: "Sonya Beck" });
  await waitFor(() =>
    expect(document.querySelector(".task-meta a")?.getAttribute("href")).toBe(
      "/r/contacts/01a05500-0000-7000-8000-000000000009#/contacts/01a05500-0000-7000-8000-000000000009",
    ),
  );
});

// The server names the contact behind a thread even when the thread is filed
// under a deal, and says when each side last wrote: a rep reads both before
// choosing how to answer, on the row, with nothing to open.
it("names the sender behind a deal-filed thread, and which side wrote last", async () => {
  stub(
    day({
      queue: [
        row({
          id: "w2",
          source: "customer_waiting",
          category: "customer_waiting",
          title: "Re: pricing for the retrofit",
          subject: {
            type: "deal",
            id: "01a05500-0000-7000-8000-00000000000d",
            label: "Retrofit",
          },
          contact: {
            id: "01a05500-0000-7000-8000-000000000009",
            label: "Sonya Beck",
            touch: {
              last_inbound_at: "2026-09-03T09:00:00Z",
              last_outbound_at: null,
            },
          },
          email_summary: {
            activity_id: "mail-2",
            subject: "Re: pricing for the retrofit",
            preview: "Can you send the revised figures?",
            occurred_at: "2026-09-03T16:46:00Z",
            occurred_precision: "instant",
            direction: "inbound",
            counterparty: "Sonya Beck",
            attachment_count: 0,
            move: "needs_reply",
            display_status: "team",
            version: 1,
          },
        }),
      ],
      summary: { urgent: 1, due: 0, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();

  await screen.findAllByRole("link", { name: "Sonya Beck" });
  await waitFor(() =>
    expect(document.querySelector(".task-meta a")?.getAttribute("href")).toBe(
      "/r/contacts/01a05500-0000-7000-8000-000000000009#/contacts/01a05500-0000-7000-8000-000000000009",
    ),
  );
  const touch = document.querySelector(".worklist-row-touch");
  expect(touch?.textContent).toContain(
    englishCopy["worklist.pane.lastInbound"],
  );
  expect(touch?.textContent).toContain("03/09/2026");
  expect(touch?.textContent).toContain(
    "Last to this contact None you can open",
  );
});

// A message logged with only its date was not sent at any hour, so its last
// touch names the date and no clock.
it("names a date-only last touch by its date alone", async () => {
  stub(
    day({
      queue: [
        row({
          id: "t9",
          source: "task",
          category: "tasks",
          title: "Answer the paper letter",
          contact: {
            id: "01a05500-0000-7000-8000-000000000009",
            label: "Sonya Beck",
            touch: {
              last_inbound_at: "2026-09-03T12:00:00Z",
              last_inbound_precision: "day",
              last_outbound_at: null,
            },
          },
        }),
      ],
      summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();

  await screen.findByText("Answer the paper letter");
  const touch = document.querySelector(".worklist-row-touch");
  expect(touch?.textContent).toContain("03/09/2026");
  expect(touch?.textContent).not.toMatch(/\d{2}:\d{2}/);
});

// A row whose contact the reader may see but whose activity they may not:
// the name stands, and no date is claimed either way.
it("claims no moments when the server withheld them", async () => {
  stub(
    day({
      queue: [
        row({
          id: "t1",
          source: "task",
          category: "tasks",
          title: "Confirm the workshop date",
          contact: {
            id: "01a05500-0000-7000-8000-000000000009",
            label: "Sonya Beck",
          },
        }),
      ],
      summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();

  await screen.findByText("Confirm the workshop date");
  expect(document.querySelector(".worklist-row-touch")).toBeNull();
});

const ACCOUNT = "01a05500-0000-7000-8000-0000000000c0";

function accountTask(
  company: WorklistItem["company"],
  contact?: WorklistItem["contact"],
) {
  return day({
    queue: [
      row({
        id: "t2",
        source: "task",
        category: "tasks",
        title: "Send the renewal terms",
        subject: { type: "company", id: ACCOUNT, label: "Turbinenbau GmbH" },
        company,
        contact,
      }),
    ],
    summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
  });
}

// A row about an account says which side went last, in terms that name the
// account rather than a contact the row does not have.
it("says which side wrote last on a row about an account", async () => {
  stub(
    accountTask({
      id: ACCOUNT,
      touch: {
        last_inbound_at: null,
        last_outbound_at: "2026-08-28T09:00:00Z",
      },
    }),
  );
  renderWorklist();

  await screen.findByText("Send the renewal terms");
  const touch = document.querySelector(".worklist-row-touch");
  expect(touch?.textContent).toContain("Last from this company Never");
  expect(touch?.textContent).toContain(
    englishCopy["worklist.pane.lastToCompany"],
  );
  expect(touch?.textContent).not.toContain("this contact");
  expect(touch?.textContent).toContain("28/08/2026");
});

it("claims no moments for an account whose activity was withheld", async () => {
  stub(accountTask({ id: ACCOUNT }));
  renderWorklist();

  await screen.findByText("Send the renewal terms");
  expect(document.querySelector(".worklist-row-touch")).toBeNull();
});

// The pair belongs to whoever a reply would go to, so a row naming both a
// contact and their account says when the contact last wrote, not the account.
it("prefers the contact's moments to the account's on a row naming both", async () => {
  stub(
    accountTask(
      {
        id: ACCOUNT,
        touch: {
          last_inbound_at: "2026-07-14T09:00:00Z",
          last_outbound_at: "2026-08-28T09:00:00Z",
        },
      },
      {
        id: "01a05500-0000-7000-8000-000000000009",
        label: "Sonya Beck",
        touch: {
          last_inbound_at: "2026-09-03T09:00:00Z",
          last_outbound_at: null,
        },
      },
    ),
  );
  renderWorklist();

  await screen.findByText(/Send the renewal terms/);
  const touch = document.querySelector(".worklist-row-touch")?.textContent;
  expect(touch).toContain("03/09/2026");
  expect(touch).toContain("Last to this contact None you can open");
  expect(touch).not.toContain("this company");
  expect(touch).not.toContain("14/07/2026");
  expect(touch).not.toContain("28/08/2026");
});

// A follow-up on mail the rep sent says whom it went to and their company.
// Two rows with one subject can then be told apart without opening either.
it("names the recipient of a follow-up and their company", async () => {
  const contact = "01a05500-0000-7000-8000-0000000000c1";
  stub(
    day({
      queue: [
        row({
          id: "w-followup",
          source: "awaiting_reply",
          category: "tasks",
          title: "Re: Great to meet you",
          because: [{ kind: "you_wrote_last" }],
          contact: {
            id: contact,
            label: "Contact A",
            employer: {
              company_id: "01a05500-0000-7000-8000-0000000000c2",
              company_name: "Company A",
            },
          },
          email_summary: {
            activity_id: "mail-sent",
            subject: "Re: Great to meet you",
            occurred_at: "2026-09-03T16:46:00Z",
            occurred_precision: "instant",
            direction: "outbound",
            counterparty: "Contact A",
            counterparty_contact_id: contact,
            attachment_count: 0,
            move: "waiting_for_them",
            display_status: "team",
            version: 1,
          },
        }),
      ],
      summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
    }),
  );
  renderWorklist();

  expect(
    (await screen.findAllByText("Sent to Contact A")).length,
  ).toBeGreaterThan(0);
  const about = [...document.querySelectorAll(".task-meta a .chip-label")].map(
    (link) => link.textContent,
  );
  expect(about).toEqual(["Contact A", "Company A"]);
});
