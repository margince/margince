/** @vitest-environment happy-dom */

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import { CompanyZoneProvider } from "../../lib/companyzone";
import { renderWithQueryClient } from "../../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { OpenActivityDrawer } from "./activitydrawer";

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});
it.each([403, 404])(
  "explains unavailable activity after a %s read",
  async (status) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /activities/source": () =>
        jsonResponse(
          {
            type: `urn:margince:problem:${status === 403 ? "permission_denied" : "not_found"}`,
            status,
            code: status === 403 ? "permission_denied" : "not_found",
            title: "Unavailable",
          },
          status,
        ),
    });
    renderWithQueryClient(
      <OpenActivityDrawer
        activityId="source"
        zone={browserZone()}
        onClose={() => {}}
      />,
    );
    expect(
      await screen.findByText(englishCopy["activity.detail.withheldReason"]),
    ).toBeTruthy();
    expect(screen.queryByRole("button", { name: /retry/i })).toBeNull();
  },
);
it("labels archived evidence while keeping its permitted text", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "note",
        subject: "Pricing discussion",
        body: "The buyer asked for a revised quote.",
        occurred_at: "2026-07-01T09:00:00Z",
        archived_at: "2026-07-02T09:00:00Z",
        content_state: "available",
        links: [],
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Archived")).toBeTruthy();
  expect(screen.getByText("The buyer asked for a revised quote.")).toBeTruthy();
});
it("names the company's day a task with only a date is due", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "task",
        subject: "Call Anna about pricing",
        occurred_at: "2026-12-01T09:00:00Z",
        content_state: "available",
        due_at: "2026-12-03T22:59:59Z",
        due_has_time: false,
        links: [],
      }),
  });
  // The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
  renderWithQueryClient(
    <CompanyZoneProvider zone="Europe/Berlin">
      <OpenActivityDrawer
        activityId="source"
        zone="Asia/Ho_Chi_Minh"
        onClose={() => {}}
      />
    </CompanyZoneProvider>,
  );
  expect(await screen.findByText(/Due 03\/12\/2026/)).toBeTruthy();
});
it.each([
  [true, 1],
  [false, 0],
])(
  "marks words AI polished as AI-assisted (ai_assisted %s)",
  async (assisted, badges) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /activities/source": () =>
        jsonResponse({
          id: "source",
          kind: "task",
          subject: "Call Anna about pricing",
          occurred_at: "2026-07-01T09:00:00Z",
          content_state: "available",
          ai_assisted: assisted,
          links: [],
        }),
    });
    renderWithQueryClient(
      <OpenActivityDrawer
        activityId="source"
        zone={browserZone()}
        onClose={() => {}}
      />,
    );
    expect(
      await screen.findAllByText("Call Anna about pricing"),
    ).not.toHaveLength(0);
    expect(screen.queryAllByText("AI-assisted")).toHaveLength(badges);
  },
);
it("lists the activity's files and offers an upload while it is live", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "meeting",
        subject: "Kickoff",
        occurred_at: "2026-07-01T09:00:00Z",
        content_state: "available",
        writable: true,
        links: [],
      }),
    "GET /attachments": () =>
      jsonResponse({
        data: [
          {
            id: "att-price",
            entity_type: "activity",
            entity_id: "source",
            filename: "price-list-2026.pdf",
            created_at: "2026-07-01T09:00:00Z",
          },
        ],
        page: { has_more: false, next_cursor: null },
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  const link = await screen.findByRole("link", {
    name: /price-list-2026\.pdf/,
  });
  expect(link.getAttribute("href")).toBe("/v1/attachments/att-price");
  expect(
    screen.getByRole("button", { name: englishCopy["docs.add.action"] }),
  ).toBeTruthy();
});
it("reads out the value of a field the workspace added to activities", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /custom-fields": () =>
      jsonResponse({
        data: [
          {
            id: "cf-visit-type",
            object: "activity",
            label: "Visit type",
            slug: "visit_type",
            type: "picklist",
            options: ["on_site", "remote"],
            status: "active",
            column_name: "cf_visit_type",
            show_in_create: true,
            created_by: "human:u-1",
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
        page: { has_more: false },
      }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "meeting",
        subject: "Plant walk-through",
        occurred_at: "2026-07-01T09:00:00Z",
        content_state: "available",
        links: [],
        cf_visit_type: "on_site",
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Visit type")).toBeTruthy();
  expect(screen.getByText("on_site")).toBeTruthy();
});

it("names a meeting's outside guests beside the contacts who attended", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "meeting",
        subject: "Quarterly review",
        occurred_at: "2026-07-01T09:00:00Z",
        content_state: "available",
        links: [],
        guests: [
          { address: "ana@client.example", display_name: "Ana Client" },
          { address: "ben@client.example", display_name: "" },
        ],
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Attendees")).toBeTruthy();
  expect(screen.getByTitle("ana@client.example").textContent).toBe(
    "Ana Client",
  );
  expect(screen.getByTitle("ben@client.example").textContent).toBe(
    "ben@client.example",
  );
});

it("labels each guest's answer, and counts the guests a crowd leaves out", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "meeting",
        subject: "Quarterly review",
        occurred_at: "2026-07-01T09:00:00Z",
        content_state: "available",
        links: [],
        guests_left_out: 50,
        guests: [
          {
            address: "ana@client.example",
            display_name: "Ana",
            response: "declined",
          },
          {
            address: "ben@client.example",
            display_name: "Ben",
            response: "tentative",
          },
          {
            address: "cleo@client.example",
            display_name: "Cleo",
            response: "needs_action",
          },
          {
            address: "dan@client.example",
            display_name: "Dan",
            response: "accepted",
          },
          { address: "eve@client.example", display_name: "Eve" },
        ],
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Attendees")).toBeTruthy();
  const line = screen.getByTitle("ana@client.example").parentElement;
  expect(line?.textContent).toContain("Ana Declined");
  expect(line?.textContent).toContain("Ben Maybe");
  expect(line?.textContent).toContain("Cleo No answer");
  expect(line?.textContent).not.toContain("Accepted");
  expect(line?.textContent).toContain("Dan, Eve");
  expect(line?.textContent).toContain("and 50 more guests not listed");
});
it("shows a website form's fields under their labels instead of the note's text", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/form": () =>
      jsonResponse({
        id: "form",
        kind: "note",
        subject: "Website form: Contact",
        body: "Consent: not ticked\n\n> Please call me\n>\n> Email: ada@visitor.example",
        occurred_at: "2026-10-28T13:33:00Z",
        content_state: "available",
        source_system: "web_form",
        links: [],
        web_form: {
          message: "Please call me",
          email: "ada@visitor.example",
          extra: [{ name: "budget", value: "10k" }],
          page_url: "javascript:alert(1)",
          campaign: [
            { name: "utm_source", value: "newsletter" },
            { name: "ref", value: "partner" },
          ],
          consent: { ticked: false, wording: "You may contact me." },
        },
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="form"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  await screen.findByText("Please call me");
  const term = (name: string) =>
    screen.getByText(name, { selector: "dt" }).nextElementSibling?.textContent;
  expect(term("Message")).toBe("Please call me");
  expect(term("Email")).toBe("ada@visitor.example");
  expect(term("budget")).toBe("10k");
  expect(term(englishCopy["activity.webForm.utmSource"])).toBe("newsletter");
  expect(term("ref")).toBe("partner");
  expect(term("Consent")).toContain("Not agreed");
  expect(term("Consent")).toContain("You may contact me.");
  // A page address that is no web address stays text, never a link.
  expect(term("Page")).toBe("javascript:alert(1)");
  expect(screen.queryByRole("link", { name: /javascript/ })).toBeNull();
  expect(screen.queryByText(/Consent: not ticked/)).toBeNull();
});

it("shows a ticked website form consent as agreed, with its policy and the page as a link", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/form": () =>
      jsonResponse({
        id: "form",
        kind: "note",
        subject: "Website form: Website quote request",
        body: "> Second send, right after Back",
        occurred_at: "2026-10-28T13:33:00Z",
        content_state: "available",
        source_system: "web_form",
        links: [],
        web_form: {
          message: "Second send, right after Back",
          extra: [],
          page_url: "https://www.example.com/quote",
          campaign: [],
          consent: {
            ticked: true,
            wording: "I agree that Brandt Automotive may contact me.",
            policy_version: "2026-10",
          },
        },
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="form"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText("Agreed")).toBeTruthy();
  expect(screen.getByText("Policy 2026-10")).toBeTruthy();
  expect(
    screen.getByRole("link", { name: "www.example.com/quote" }),
  ).toBeTruthy();
});

it("names a meeting logged by its day with the date alone, never a clock time", async () => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/day": () =>
      jsonResponse({
        id: "day",
        kind: "meeting",
        subject: "Site visit",
        occurred_at: "2024-10-18T10:00:00Z",
        occurred_precision: "day",
        content_state: "available",
        links: [],
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="day"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  const when = (await screen.findByText("When")).parentElement;
  expect(when?.textContent).toMatch(/18\/10\/2024/);
  expect(when?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it.each([
  ["connect", "Notes are attached. Connect meeting notes to read them."],
  [
    "notes_account_mismatch",
    "Notes are attached. Connect meeting notes with the same Google account as your calendar.",
  ],
])("explains a pending notes document with %s", async (concern, sentence) => {
  installFetchStub({
    "GET /me": meRoute({ activity: ["read"] }),
    "GET /activities/source": () =>
      jsonResponse({
        id: "source",
        kind: "meeting",
        subject: "Discovery call",
        occurred_at: "2026-11-14T10:00:00Z",
        content_state: "available",
        meeting_notes_connection: concern,
        links: [],
      }),
  });
  renderWithQueryClient(
    <OpenActivityDrawer
      activityId="source"
      zone={browserZone()}
      onClose={() => {}}
    />,
  );
  expect(await screen.findByText(sentence)).toBeTruthy();
  expect(
    screen.getByRole("button", {
      name: englishCopy["connectors.notes.connect"],
    }),
  ).toBeTruthy();
});
