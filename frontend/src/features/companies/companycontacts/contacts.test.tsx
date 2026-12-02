/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { LocaleProvider } from "../../../i18n";
import { de } from "../../../i18n/de";
import { en } from "../../../i18n/en";
import { meFixture } from "../../../testing/mefixture";
import { pretendReaderZone } from "../../../testing/readerzone.testkit";
import { CompanyContactsList } from "./contacts";
import { contactsFixture, stubContacts } from "./contacts.fixtures";

// Each test renders its own list; without this the previous test's rows stay in
// the document and a name-based query finds two of everything.
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.location.hash = "";
});

function render(ui: ReactNode, locale: "en" | "de" = "en") {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// The list exists so a rep can tell four states apart at a glance. These tests
// hold the part a payload cannot: that the states reach the screen as different
// words, and that the wire call carries the dials the server actually declares.

test("names each engagement state in its own words", async () => {
  stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" />);

  // Four different words, because "their mail sits unanswered", "we replied",
  // "we wrote and heard nothing" and "nobody has tried" are four different
  // next moves. A single label for two of them is the roster this list
  // replaced — and an unanswered inbound wearing "Answered" was the worst of
  // those collapses.
  expect(await screen.findByText("Needs reply")).not.toBeNull();
  expect(screen.getByText("Answered")).not.toBeNull();
  expect(screen.getByText(en["co.reach.silent"])).not.toBeNull();
  expect(screen.getByText(en["co.reach.untried"])).not.toBeNull();
  expect(screen.getByText("Went quiet")).not.toBeNull();
});

test("a contact who went quiet is never called never approached", async () => {
  stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" />);

  // The two columns are folded from different windows: the state from 90-day
  // counts, the last-touch date from the whole history. A contact whose only
  // mail arrived in June was reported "Not contacted" on the same row that
  // said "They wrote", and a rep cannot act on a row that contradicts itself.
  const row = (await screen.findByText("Annabelle Malherbe")).closest("tr");
  expect(row).not.toBeNull();
  expect(within(row as HTMLElement).getByText("Went quiet")).not.toBeNull();
  expect(
    within(row as HTMLElement).queryByText(en["co.reach.untried"]),
  ).toBeNull();
  expect(within(row as HTMLElement).getByText(/They wrote/)).not.toBeNull();
});

test("says which side the conversation is owed, not just when it moved", async () => {
  stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" />);

  // A date alone reads the same whoever sent it. The direction is the fact.
  expect((await screen.findAllByText(/They wrote/)).length).toBeGreaterThan(0);
  expect(screen.getAllByText(/Your team wrote/).length).toBeGreaterThan(0);
  expect(screen.getByText(en["co.contacts.neverInTouch"])).not.toBeNull();
});

// Two day entries on one date share one stored noon. The server's engagement
// reads that tie as answered, and the last touch must agree.
test("a day each way on one date reads as answered", async () => {
  const [answered] = contactsFixture();
  const day = "2026-08-30T12:00:00Z";
  stubContacts([
    {
      ...answered,
      last_inbound_at: day,
      last_inbound_precision: "day",
      last_outbound_at: day,
      last_outbound_precision: "day",
    },
  ]);
  render(<CompanyContactsList companyId="o-1" />);

  const row = (await screen.findByText("Dietmar Rietsch")).closest("tr");
  expect(row).not.toBeNull();
  expect(within(row as HTMLElement).getByText("Answered")).not.toBeNull();
  expect(
    within(row as HTMLElement).getByText(/Your team wrote/),
  ).not.toBeNull();
  expect(within(row as HTMLElement).queryByText(/They wrote/)).toBeNull();
});

// Fourteen hours ahead of UTC, so the stored noon is already the next day for
// this reader. A day entry still reads its own date.
test("a day entry names its own date and no clock", async () => {
  pretendReaderZone("Pacific/Kiritimati");
  const [, waiting] = contactsFixture();
  stubContacts([
    {
      ...waiting,
      last_inbound_at: "2026-08-30T12:00:00Z",
      last_inbound_precision: "day",
      last_outbound_at: undefined,
      last_outbound_precision: undefined,
    },
  ]);
  render(<CompanyContactsList companyId="o-1" />);

  const touch = await screen.findByText(
    new RegExp(`^${en["co.contacts.theyWrote"]} · `),
  );
  expect(touch.textContent).toMatch(/30\/08\/2026/);
  expect(touch.textContent).not.toMatch(/\d:\d\d/);
  expect(
    screen.queryByRole("img", { name: en["standing.ring.noInteractions"] }),
  ).toBeNull();
});

// Two instants at one stored instant have no order to read, so the server's
// engagement keeps their mail owed, and the last touch must agree.
test("a mail each way at one stored instant reads as theirs to answer", async () => {
  const [, waiting] = contactsFixture();
  const second = "2026-08-30T09:00:00Z";
  stubContacts([
    {
      ...waiting,
      last_inbound_at: second,
      last_inbound_precision: "instant",
      last_outbound_at: second,
      last_outbound_precision: "instant",
    },
  ]);
  render(<CompanyContactsList companyId="o-1" />);

  const row = (await screen.findByText("Sabine Vogel")).closest("tr");
  expect(row).not.toBeNull();
  expect(within(row as HTMLElement).getByText("Needs reply")).not.toBeNull();
  expect(within(row as HTMLElement).getByText(/They wrote/)).not.toBeNull();
});

test("asks the server for the account's own contacts and lets it choose the order", async () => {
  const calls = stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" />);

  await screen.findByText("Dietmar Rietsch");
  const url = calls.at(-1) ?? "";
  expect(url).toContain("/companies/o-1/contacts");
  // No sort on the first read: the server's own order IS the recommendation,
  // and naming one here would open the page on an alphabet.
  expect(url).not.toContain("sort=");
});

test("renders the German words under a German locale", async () => {
  stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" />, "de");

  // The engagement WORDS, not the column head: "Engagement" labels both the
  // column and its filter, and asserting it would pass on the chrome alone.
  await waitFor(() => expect(screen.getByText("Beantwortet")).not.toBeNull());
  expect(screen.getByText("Antwort nötig")).not.toBeNull();
});

test("a second press on a column asks for the reverse, and the server accepts it", async () => {
  const calls = stubContacts(contactsFixture());
  const user = userEvent.setup();
  render(<CompanyContactsList companyId="o-1" />);

  await screen.findByText("Dietmar Rietsch");
  const header = screen.getByRole("button", { name: "Sort by Last exchange" });

  // A column header is a toggle. The design system spells the reverse by
  // prefixing a minus onto the column's OWN field, so a column declared as
  // `-last_interaction` would ask for `--last_interaction` here — a value the
  // endpoint's enum never declared, answered with a 422 on a control the
  // reader was invited to press.
  await user.click(header);
  await waitFor(() => expect(calls.at(-1)).toContain("sort=-last_interaction"));
  await user.click(header);
  await waitFor(() => expect(calls.at(-1)).toContain("sort=last_interaction"));
  expect(calls.at(-1)).not.toContain("--last_interaction");
});

test("does not let a pasted cursor or limit override the paging it computed", async () => {
  const calls = stubContacts(contactsFixture());
  window.location.hash = "#/companies/o-1/contacts?cursor=garbage&limit=1";
  render(<CompanyContactsList companyId="o-1" />);

  await screen.findByText("Dietmar Rietsch");
  // The address is the reader's to edit; the paging keys are not theirs to set.
  expect(calls.at(-1)).not.toContain("cursor=garbage");
  expect(calls.at(-1)).not.toContain("limit=1&");
});

test("asks for the widest read on the page after the first", async () => {
  const user = userEvent.setup();
  const calls = stubContacts(contactsFixture(), { next_cursor: "next" });
  render(<CompanyContactsList companyId="o-1" />);

  await screen.findByText("Dietmar Rietsch");
  await user.click(screen.getByRole("button", { name: "Next" }));
  await waitFor(() => expect(calls.at(-1)).toContain("cursor=next"));
  expect(new URL(calls.at(-1) ?? "").searchParams.get("limit")).toBe("200");
});

test.each([
  ["en", en],
  ["de", de],
] as const)(
  "a contact nobody has written to reads no interactions yet, never dormant (%s)",
  async (locale, catalog) => {
    stubContacts(contactsFixture());
    render(<CompanyContactsList companyId="o-1" />, locale);

    // The bucket `none` means no qualifying interaction at all. The contact page
    // says so, and this tab must say it in the same words.
    const row = (await screen.findByText("Philipp Königs")).closest("tr");
    expect(row).not.toBeNull();
    expect(
      within(row as HTMLElement).getAllByText(
        catalog["standing.ring.noInteractions"],
      ).length,
    ).toBeGreaterThan(0);
    expect(within(row as HTMLElement).queryByText("Dormant")).toBeNull();
    expect(within(row as HTMLElement).queryByText("Ruhend")).toBeNull();
  },
);

const withheld = {
  count: 2,
  holders: [{ user_id: "u-dana", display_name: "Dana" }],
};

test("says how many contacts are hidden under the whole roster", async () => {
  stubContacts(contactsFixture());
  render(<CompanyContactsList companyId="o-1" hidden={withheld} />);

  await screen.findByText("Dietmar Rietsch");
  expect(screen.getByText("2 more you cannot see. Ask Dana.")).not.toBeNull();
});

test("drops the hidden count under a searched or narrowed list, which it does not count", async () => {
  for (const address of ["q=Dietmar", "status=waiting"]) {
    stubContacts(contactsFixture());
    window.location.hash = `#/companies/o-1/contacts?${address}`;
    render(<CompanyContactsList companyId="o-1" hidden={withheld} />);

    await waitFor(() => expect(screen.queryByText(/Loading/)).toBeNull());
    expect(screen.queryByText(/more you cannot see/)).toBeNull();
    cleanup();
  }
});
