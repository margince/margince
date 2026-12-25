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
import { isValidElement } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { stable } from "../../format/collate";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { KNOWN_SOURCES, rowHref } from "../../lib/worklistcopy";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { findRowMenu, row } from "../../testing/worklist.testkit";
import { reviewView } from "./worklist.destinations";
import { rowActivityId, rowSourceUnavailable } from "./worklist.noticesource";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";
import { rowAnswer } from "./worklist.row.answer";
import { linksIn } from "./worklist.row.testing";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type ContextCase = {
  item: WorklistItem;
  via: "route" | "activity" | "inline" | "group";
};
function record(
  source: WorklistItem["source"],
  type: NonNullable<WorklistItem["subject"]>["type"],
): ContextCase {
  return {
    item: row({
      source,
      actions: ["open"],
      subject: { type, id: "record-one", label: "Named record" },
    }),
    via: "route",
  };
}
function activity(source: WorklistItem["source"]): ContextCase {
  return {
    item: row({ source, id: "activity-one", actions: ["open"] }),
    via: "activity",
  };
}
function queue(source: WorklistItem["source"]): ContextCase {
  return { item: row({ source }), via: "route" };
}

const CONTEXT = {
  approval: {
    item: row({ source: "approval", actions: ["decide"] }),
    via: "inline",
  },
  dedupe_candidate: {
    item: row({
      source: "dedupe_candidate",
      actions: ["merge"],
      pair: {
        evidence: [],
        left: { id: "one", label: "First contact" },
        right: { id: "two", label: "Second contact" },
      },
    }),
    via: "inline",
  },
  contact_case: {
    item: row({
      source: "contact_case",
      actions: ["merge"],
      contact_case: {
        anchor_id: "one",
        revision: "r1",
        members: [
          { id: "one", label: "First contact" },
          { id: "two", label: "Second contact" },
        ],
        owners: ["Ana"],
        can_merge: true,
        merge_mode: "ordinary",
      },
    }),
    via: "inline",
  },
  deal_suggestion: record("deal_suggestion", "company"),
  tag_suggestion: record("tag_suggestion", "contact"),
  task: activity("task"),
  brief_item: record("brief_item", "deal"),
  conversation_claim: {
    item: row({
      source: "conversation_claim",
      actions: ["open"],
      subject: { type: "contact", id: "buyer", label: "Mira" },
      source_record: {
        type: "activity",
        id: "promise-source",
        label: "Pricing call",
      },
    }),
    via: "activity",
  },
  customer_waiting: record("customer_waiting", "contact"),
  lead_response: record("lead_response", "lead"),
  deal_at_risk: record("deal_at_risk", "deal"),
  meeting: activity("meeting"),
  relationship_decay: record("relationship_decay", "contact"),
  failed_approval: record("failed_approval", "contact"),
  dsr: queue("dsr"),
  notice_case: record("notice_case", "contact"),
  capture_health: queue("capture_health"),
  booking_health: queue("booking_health"),
  domain_question: {
    item: row({
      source: "domain_question",
      id: "example.test",
      actions: ["keep", "discard"],
    }),
    via: "inline",
  },
  ai_work_health: queue("ai_work_health"),
  bounce: record("bounce", "contact"),
  undelivered: record("undelivered", "contact"),
  automation_run: queue("automation_run"),
  notice: {
    item: row({
      source: "notice",
      actions: ["open"],
      subject: { type: "activity", id: "source", label: "Review call" },
    }),
    via: "activity",
  },
  introduction_request: record("introduction_request", "contact"),
  recipient_suggestion: {
    item: row({
      source: "recipient_suggestion",
      actions: ["decide"],
      source_record: { type: "activity", id: "mail-one" },
      conversation_suggestions: [
        {
          address: "new@buyer.test",
          display_name: "New Buyer",
          activity_id: "mail-one",
        },
      ],
    }),
    via: "inline",
  },
  meeting_outcome: activity("meeting_outcome"),
  weekly_commitment: {
    item: row({ source: "weekly_commitment" }),
    via: "inline",
  },
  awaiting_reply: record("awaiting_reply", "contact"),
  meeting_follow_up: record("meeting_follow_up", "contact"),
  batch: {
    item: row({
      source: "batch",
      category: "decisions",
      batch: { key: "uncertain_contact", count: 2 },
    }),
    via: "group",
  },
} satisfies Record<WorklistItem["source"], ContextCase>;

it("covers the generated source vocabulary without shortening it", () => {
  expect(Object.keys(CONTEXT).sort(stable)).toEqual(
    Object.keys(KNOWN_SOURCES).sort(stable),
  );
});
it.each(Object.entries(CONTEXT))(
  "gives %s a working context destination",
  (source, { item, via }) => {
    expect(item.source).toBe(source);
    expect(rowSourceUnavailable(item)).toBe(false);
    if (via === "route") {
      expect(rowHref(item)).toMatch(/^#\//);
    } else if (via === "activity") {
      expect(rowActivityId(item)).toBeTruthy();
    } else if (via === "group") {
      expect(reviewView(item)).toBe("decisions");
    } else {
      const answer = rowAnswer(item, {
        working: false,
        offered: () => false,
        answer: () => {
          throw new Error("A context read must not write");
        },
      });
      expect(
        [answer.primary, answer.equals, answer.below].some(isValidElement),
      ).toBe(true);
    }
  },
);
const BUYER = {
  id: "buyer",
  label: "Mira Vogel",
  touch: {
    last_inbound_at: "2026-08-20T09:00:00Z",
    last_outbound_at: "2026-08-18T09:00:00Z",
  },
} satisfies WorklistItem["contact"];

function openRow(item: WorklistItem) {
  installFetchStub({
    "GET /me": meRoute({
      activity: ["read"],
      contact: ["read"],
      deal: ["read"],
    }),
    "GET /contacts/buyer/360": () =>
      jsonResponse({ contact: { id: "buyer" }, ...BUYER.touch }),
    "GET /contacts/record-one/360": () =>
      jsonResponse({ contact: { id: "record-one" }, ...BUYER.touch }),
    "GET /tag-suggestions/row-1": () => jsonResponse({}, 404),
    ...Object.fromEntries(
      ["activity-one", "source", "mail-one", "promise-source"].map((id) => [
        `GET /activities/${id}`,
        () =>
          jsonResponse({
            id,
            kind: item.source === "task" ? "task" : "meeting",
            subject: "Named activity",
            occurred_at: "2026-08-10T09:00:00Z",
            occurred_precision: "instant",
            content_state: "available",
            links: [],
            version: 1,
          }),
      ]),
    ),
  });
  const onReview = vi.fn();
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <WorklistRow item={item} owner="" onReview={onReview} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const way = document.querySelector<HTMLElement>(".work-row-way");
  if (!way) throw new Error(`${item.source}: the row opens nothing`);
  return { way, onReview };
}

it.each(Object.values(CONTEXT))(
  "opens $item.source with why it is listed, the last contact each way and a way to the record",
  async ({ item, via }) => {
    const user = userEvent.setup();
    const { way, onReview } = openRow({
      ...item,
      because: [{ kind: "no_next_step" }],
      contact: BUYER,
    });
    await user.click(way);
    if (via === "group") {
      // A group opens the list of its members, where each has details of its own.
      expect(onReview).toHaveBeenCalledOnce();
      return;
    }
    let drawer = await screen.findByRole("dialog");
    // A message says nothing of the list, so its row's menu opens the details.
    if (rowActivityId(item) && rowActivityId(item) !== item.id) {
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await user.click(await findRowMenu());
      await user.click(
        screen.getByRole("button", { name: en["worklist.row.details"] }),
      );
      drawer = await screen.findByRole("dialog");
    }
    const reason = new RegExp(en["worklist.because.no_next_step"], "i");
    expect((await within(drawer).findAllByText(reason)).length).toBeGreaterThan(
      0,
    );
    await waitFor(() => expect(drawer.textContent).toMatch(/20 Aug|20\/08/));
    expect(drawer.textContent).toMatch(/18 Aug|18\/08/);
    if (via === "route") expect(linksIn(drawer)).not.toHaveLength(0);
  },
);
it.each(Object.keys(CONTEXT))(
  "reads a typed %s activity reference even without a subject line",
  (source) => {
    const fixture = Object.values(CONTEXT).find(
      ({ item }) => item.source === source,
    );
    if (!fixture) throw new Error("Missing census fixture");
    const item = {
      ...fixture.item,
      source_record: { type: "activity", id: "unnamed-source" },
    } satisfies WorklistItem;
    if (["task", "meeting", "meeting_outcome"].includes(source)) {
      expect(rowActivityId(item)).toBe(item.id);
    } else {
      expect(rowActivityId(item)).toBe("unnamed-source");
      expect(rowSourceUnavailable(item)).toBe(false);
    }
  },
);
