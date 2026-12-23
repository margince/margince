// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { Locale } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadFocusCard } from "./leadfocus";
import type { Lead } from "./leads";
import { useLeadPatch } from "./leads.patch";
import { lead } from "./leads.testkit";
import { timeline } from "./leadtimeline.testkit";

afterEach(cleanup);

const AS_OF = "2026-06-06T15:00:00Z";

function Card({ record }: Readonly<{ record: Lead }>) {
  const writer = useLeadPatch(record, record.id, () => undefined);
  return (
    <LeadFocusCard
      lead={record}
      writer={writer}
      thread={timeline([])}
      asOf={AS_OF}
    />
  );
}

function focus(
  record: Lead,
  locale: Locale = "en",
  grants: GrantSpec["lead"] = ["read", "update"],
  routes: Parameters<typeof installFetchStub>[0] = {},
) {
  installFetchStub({
    ...routes,
    "GET /me": meRoute({ lead: grants, activity: ["read", "create"] }),
    "GET /lead-disqualify-reasons": () =>
      jsonResponse({
        data: [
          {
            id: "r-budget",
            label: "No budget",
            label_key: "leadReasons.builtin.no_budget",
            sort_order: 30,
            active: true,
            system: true,
            lead_count: 1,
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          },
        ],
      }),
  });
  render(
    <StoryProviders locale={locale}>
      <Card record={record} />
    </StoryProviders>,
  );
}

it("heads an untouched lead with its wait and offers the call that touches it", async () => {
  focus({ ...lead, status: "new", owner_id: "u-1" });
  expect(
    await screen.findByRole("heading", {
      name: new RegExp(englishCopy["lead.focus.noTouch"]),
    }),
  ).toHaveTextContent("Added 5 days ago");
  expect(screen.getByText(englishCopy["lead.focus.firstTouch"])).toBeVisible();
  expect(
    await screen.findByRole("button", {
      name: englishCopy["lead.focus.logCall"],
    }),
  ).toBeVisible();
});

// The head beside the card carries Qualify and Email; the card never repeats them.
it("leaves Qualify and Email to the head", async () => {
  focus({ ...lead, status: "new" });
  await screen.findByRole("heading", {
    name: new RegExp(englishCopy["lead.focus.noTouch"]),
  });
  expect(
    screen.queryByRole("button", { name: englishCopy["lead.promote"] }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: englishCopy["record.verb.email"] }),
  ).toBeNull();
});

// A rep may not change an unowned lead, so who takes it is all the card asks.
it("asks who takes a lead nobody owns, and nothing else until then", async () => {
  const claimed = vi.fn(() => jsonResponse({}));
  focus(
    { ...lead, status: "new", owner_id: null, writable: false },
    "en",
    ["read", "update"],
    { "POST /records/lead/l-1/claim": claimed },
  );
  const button = await screen.findByRole("button", {
    name: englishCopy["lead.claim.action"],
  });
  expect(screen.getByText(englishCopy["lead.claim.title"])).toBeVisible();
  expect(
    screen.getByRole("button", { name: englishCopy["record.assign.action"] }),
  ).toBeVisible();
  expect(
    screen.queryByRole("button", { name: englishCopy["lead.focus.logCall"] }),
  ).toBeNull();
  fireEvent.click(button);
  await waitFor(() => expect(claimed).toHaveBeenCalledOnce());
});

it("says so when the claim does not land", async () => {
  focus(
    { ...lead, status: "new", owner_id: null, writable: false },
    "en",
    ["read", "update"],
    {
      "POST /records/lead/l-1/claim": () =>
        jsonResponse({ title: "Conflict", status: 409 }, 409),
    },
  );
  fireEvent.click(
    await screen.findByRole("button", {
      name: englishCopy["lead.claim.action"],
    }),
  );
  expect(
    await screen.findByText(englishCopy["lead.claim.refused"]),
  ).toBeVisible();
});

it("gives a reader who may not change the lead a statement, not a verb", async () => {
  focus({ ...lead, status: "new", writable: false }, "en", ["read"]);
  await screen.findByRole("heading", {
    name: new RegExp(englishCopy["lead.focus.noTouch"]),
  });
  expect(
    screen.queryByRole("button", { name: englishCopy["lead.focus.logCall"] }),
  ).toBeNull();
});

it("never repeats the status word the header chip shows", async () => {
  focus({ ...lead, status: "contacted", first_response_at: null });
  const heading = await screen.findByRole("heading", {
    name: new RegExp(englishCopy["lead.focus.noTouch"]),
  });
  expect(heading).not.toHaveTextContent(englishCopy["lead.statusContacted"]);
});

it("reads a built-in closing reason in the reader's language", async () => {
  focus(
    {
      ...lead,
      status: "disqualified",
      archived_at: "2026-06-05T09:00:00Z",
      disqualify_reason_id: "r-budget",
      disqualify_reason: "No budget",
    },
    "de",
  );
  expect(
    await screen.findByText(/Geschlossen: Kein Budget./),
  ).toBeInTheDocument();
});
