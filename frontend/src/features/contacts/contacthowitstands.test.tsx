/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { wholeEnd } from "../../design-system/voiceend";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { OpenSourceProvider } from "../../lib/opensource";
import { ContactFocusCard } from "./contactfocus";

type Contact360 = components["schemas"]["Contact360"];

const AS_OF = "2026-08-13T09:00:00Z";
const REPLIED = wholeEnd("First message after 30 days without contact.");
const COOLED = wholeEnd("The relationship cooled from strong to moderate.");

// A band-only reading (nothing_needed) over a moderate band, with changes that
// point opposite ways. The verdict sentence and the ring's caption must come
// from the same change, so the card never says both.
const VIEW: Contact360 = {
  as_of: AS_OF,
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  sections_omitted: [],
  moment: {
    claim_key: "moment:nothing_needed",
    evidence_fingerprint: "f",
    rule: "nothing_needed",
    headline: "Headline",
    why_now: "Why nothing_needed",
    confidence: "observed_fact",
    evidence: [],
    recommended_action: {
      kind: "log_activity",
      label: "Log",
      state: "available",
    },
  },
  strength: {
    score: 54,
    bucket: "moderate",
    factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
    inbound_90d: 4,
    outbound_90d: 6,
  },
};

function standingText(view: Contact360): string {
  const { container } = render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ContactFocusCard
          view={view}
          onAction={() => undefined}
          onOpenTab={() => undefined}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const parts = container.querySelectorAll(".focus-card-driver");
  return Array.from(parts, (part) => part.textContent ?? "").join("\n");
}

afterEach(cleanup);

describe("the contact's Focus card", () => {
  it.each<[string, Contact360["relationship_changes"], string, string]>([
    [
      "the reply is newest",
      [
        {
          kind: "cooled",
          at: "2026-08-01T09:00:00Z",
          from_bucket: "strong",
          to_bucket: "moderate",
        },
        { kind: "replied_after_gap", at: "2026-08-10T09:00:00Z", days: 30 },
      ],
      REPLIED,
      COOLED,
    ],
    [
      "the cooling is newest",
      [
        { kind: "replied_after_gap", at: "2026-08-01T09:00:00Z", days: 30 },
        {
          kind: "cooled",
          at: "2026-08-10T09:00:00Z",
          from_bucket: "strong",
          to_bucket: "moderate",
        },
      ],
      COOLED,
      REPLIED,
    ],
  ])(
    "never pairs opposite changes on a band-only reading when %s",
    (_case, changes, shown, contrary) => {
      const text = standingText({ ...VIEW, relationship_changes: changes });
      expect(text).toContain(shown);
      expect(text).not.toContain(contrary);
    },
  );
});

it("says what the newest mail said once a status line is written", () => {
  const line =
    "Dana Buyer accepted the revised offer and asked for the contract draft by Friday.";
  const { container } = render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ContactFocusCard
          onAction={() => undefined}
          view={{
            ...VIEW,
            relationship_direction: "two_way",
            standing_line: {
              text: line,
              activity_ids: ["a-1", "a-2"],
              written_at: AS_OF,
            },
          }}
          onOpenTab={() => undefined}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const sentence = container.querySelector(".focus-card-driver");
  expect(sentence?.textContent).toBe(wholeEnd(line));
  expect(sentence?.querySelector("[data-voice]")).not.toBeNull();
  expect(container.textContent).not.toContain(
    en["contact.standing.direction.twoWay"],
  );
  expect(container.textContent).toContain("Margince · 2 sources");
});

it("opens the mail a status line was read from", () => {
  const openSource = vi.fn();
  const mail: components["schemas"]["Activity"] = {
    id: "a-1",
    kind: "email",
    occurred_at: "2026-08-12T15:00:00Z",
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    content_state: "available",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-12T15:00:00Z",
    updated_at: "2026-08-12T15:00:00Z",
  };
  const { getByRole } = render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <OpenSourceProvider openSource={openSource}>
          <ContactFocusCard
            onAction={() => undefined}
            view={{
              ...VIEW,
              activities: {
                data: [mail],
                page: { has_more: false },
              },
              standing_line: {
                text: "Dana Buyer asked for the contract draft by Friday.",
                activity_ids: ["a-1"],
                written_at: AS_OF,
              },
            }}
            onOpenTab={() => undefined}
          />
        </OpenSourceProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  fireEvent.click(getByRole("button", { name: /^Email · 12 Aug$/ }));
  expect(openSource).toHaveBeenCalledWith("a-1");
});

it("says that nobody has written as plain text", () => {
  const text = standingText({ ...VIEW, relationship_direction: "none" });
  expect(text).toContain(en["contact.standing.direction.none"]);
  expect(document.querySelector(".focus-card-driver [data-voice]")).toBeNull();
});

it("keeps the page's own reading while no status line is written", () => {
  const text = standingText({ ...VIEW, relationship_direction: "two_way" });
  expect(text).toContain(wholeEnd(en["contact.standing.direction.twoWay"]));
  expect(document.querySelector(".focus-card [data-voice]")).not.toBeNull();
});
