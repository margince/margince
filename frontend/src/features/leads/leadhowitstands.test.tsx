/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import type { RecordTimeline } from "../../design-system/recordtimeline";
import type { Locale } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadHowItStands } from "./leadhowitstands";
import type { Lead } from "./leads";
import { useLeadPatch } from "./leads.patch";

afterEach(cleanup);

type Activity = components["schemas"]["Activity"];

const AS_OF = "2026-06-20T15:00:00Z";

const lead: Lead = {
  id: "l-1",
  full_name: "Jonas Petersen",
  email: "jonas@nordwind.example",
  company_name: "Nordwind Logistik",
  status: "contacted",
  score: 72,
  source: "manual",
  captured_by: "human:u-1",
  writable: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-20T08:00:00Z",
};

function meeting(over: Partial<Activity>): Activity {
  return {
    id: "a-meeting",
    kind: "meeting",
    subject: "Depot site visit",
    meeting_status: "booked",
    occurred_at: "2026-06-24T09:00:00Z",
    occurred_precision: "instant",
    offers_email: false,
    source: "manual",
    captured_by: "human:u-1",
    is_done: false,
    created_at: "2026-06-18T08:00:00Z",
    updated_at: "2026-06-18T08:00:00Z",
    ...over,
  };
}

const thread = (activities: Activity[]): RecordTimeline => ({
  activities,
  hasNextPage: false,
  isFetchingNextPage: false,
  fetchNextPage: () => undefined,
  isPending: false,
  isSuccess: true,
  isError: false,
  refetch: () => undefined,
});

function Standing({
  activities,
  record,
}: Readonly<{ activities: Activity[]; record: Lead }>) {
  const writer = useLeadPatch(record, record.id, () => undefined);
  return (
    <LeadHowItStands
      lead={record}
      writer={writer}
      terminalReasonId="lead-terminal"
      thread={thread(activities)}
      asOf={AS_OF}
      onQualify={() => undefined}
      onDisqualify={() => undefined}
    />
  );
}

function standing(
  activities: Activity[],
  record: Lead = lead,
  locale: Locale = "en",
) {
  installFetchStub({
    "GET /me": meRoute({ lead: ["read", "update"] }),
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
      <Standing activities={activities} record={record} />
    </StoryProviders>,
  );
}

async function nextMeetingCard() {
  const label = await screen.findByText(
    englishCopy["lead.figure.nextMeeting"],
    {
      selector: ".stat-card-label-text",
    },
  );
  return label.closest(".stat-card");
}

it("names the booked meeting in the next-meeting figure", async () => {
  standing([meeting({})]);
  expect((await nextMeetingCard())?.textContent).toContain("Depot site visit");
});

it("keeps naming a meeting known only by its day, with no clock time, after noon UTC", async () => {
  standing([
    meeting({
      occurred_at: "2026-06-20T12:00:00Z",
      occurred_precision: "day",
    }),
  ]);
  const card = await nextMeetingCard();
  expect(card?.textContent).toContain("Depot site visit");
  expect(card?.textContent).not.toMatch(/\d{1,2}:\d{2}/);
});

it("reads a built-in closing reason in the reader's language", async () => {
  standing(
    [],
    {
      ...lead,
      status: "disqualified",
      disqualify_reason_id: "r-budget",
      disqualify_reason: "No budget",
    },
    "de",
  );
  expect(
    await screen.findByText(/Geschlossen: Kein Budget\./),
  ).toBeInTheDocument();
});
