/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  day,
  renderWorklist,
  row,
  stub,
  type WorklistItem,
} from "../../testing/worklist.testkit";
import { openRowMenu, rowDetail } from "./worklist.row.testing";

// A row about a message opens the message, so the records it names are lines of
// its menu.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const SONYA = "01a05500-0000-7000-8000-000000000009";
const RETROFIT = "01a05500-0000-7000-8000-00000000000d";
const ACME = "01a05500-0000-7000-8000-0000000000c2";

const mail = (subject: string, counterparty: string) =>
  ({
    activity_id: "mail-1",
    subject,
    occurred_at: "2026-09-03T16:46:00Z",
    occurred_precision: "instant",
    direction: "inbound",
    counterparty,
    attachment_count: 0,
    move: "needs_reply",
    display_status: "team",
    version: 1,
  }) satisfies WorklistItem["email_summary"];

function draw(item: WorklistItem) {
  stub(day({ queue: [item] }));
  renderWorklist();
}

async function recordLinks() {
  return (await openRowMenu())
    .filter((line) => line.getAttribute("href"))
    .map((line) => [line.textContent, line.getAttribute("href")]);
}

it("leads from a message to the contact who wrote it", async () => {
  draw(
    row({
      source: "customer_waiting",
      title: "Meet next Tues?",
      subject: { type: "contact", id: SONYA, label: "Sonya Beck" },
      email_summary: mail("Meet next Tues?", "Sonya Beck"),
    }),
  );
  await screen.findByRole("button", { name: "Sonya Beck" });
  expect(rowDetail()).toBe("Meet next Tues?");
  expect(await recordLinks()).toEqual([
    [
      en["notifications.action.openContact"],
      expect.stringContaining(`#/contacts/${SONYA}`),
    ],
  ]);
});

it("names the sender of a thread filed on a deal, and leads to both", async () => {
  draw(
    row({
      source: "customer_waiting",
      title: "Re: pricing for the retrofit",
      subject: { type: "deal", id: RETROFIT, label: "Retrofit" },
      contact: { id: SONYA, label: "Sonya Beck" },
      email_summary: mail("Re: pricing for the retrofit", "Sonya Beck"),
    }),
  );
  await screen.findByRole("button", { name: "Sonya Beck" });
  expect(await recordLinks()).toEqual([
    [
      en["notifications.action.openContact"],
      expect.stringContaining(`#/contacts/${SONYA}`),
    ],
    [
      en["notifications.action.openDeal"],
      expect.stringContaining(`#/deals/${RETROFIT}`),
    ],
  ]);
});

// Two rows with one subject can then be told apart without opening either.
it("names the recipient of a follow-up and their company", async () => {
  draw(
    row({
      source: "awaiting_reply",
      title: "Re: Great to meet you",
      because: [{ kind: "you_wrote_last" }],
      contact: {
        id: SONYA,
        label: "Sonya Beck",
        employer: { company_id: ACME, company_name: "Acme GmbH" },
      },
      email_summary: {
        ...mail("Re: Great to meet you", "Sonya Beck"),
        direction: "outbound",
        move: "waiting_for_them",
      },
    }),
  );
  await screen.findByRole("button", { name: "Sonya Beck" });
  expect(rowDetail()).toBe("Re: Great to meet you · Acme GmbH");
  expect((await recordLinks()).map(([label]) => label)).toEqual([
    en["notifications.action.openContact"],
    en["notifications.action.openCompany"],
  ]);
});
