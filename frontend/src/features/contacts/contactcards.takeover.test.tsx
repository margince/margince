/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactCommitmentsCard } from "./contactcards";

// The screen reads the browser's zone here, so the suite names it.
beforeEach(() => pretendReaderZone(UTC_ZONE));

type Contact360 = components["schemas"]["Contact360"];
type ConversationClaim = components["schemas"]["ConversationClaim"];

// A promise one of us made that nobody was asked to keep: open, no task, no
// taker. The card offers it to a reader who may hold tasks.

const OWNERLESS: ConversationClaim = {
  id: "c-1",
  kind: "commitment_ours",
  body: "Send the signed contract",
  source_activity_id: "a-1",
  occurred_precision: "instant",
  source_quote: "We will send the signed contract by Friday.",
  status: "open",
  needs_review: false,
  due_at: null,
};

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

function view(claims: ConversationClaim[], tasks: string[] = []): Contact360 {
  return {
    as_of: "2026-08-25T12:00:00Z",
    contact: { id: "p-1", full_name: "Dana Buyer", ...CAPTURED },
    sections_omitted: [],
    claims,
    next_steps: {
      data: tasks.map((id) => ({
        offers_email: false,
        id,
        kind: "task",
        subject: "Send the signed contract",
        occurred_at: "2026-08-25T12:00:00Z",
        occurred_precision: "instant",
        is_done: false,
        ...CAPTURED,
      })),
      page: { has_more: false },
    },
  };
}

function renderCard(claims: ConversationClaim[], tasks: string[] = []) {
  render(
    <StoryProviders>
      <ContactCommitmentsCard
        view={view(claims, tasks)}
        firstName="Dana"
        onAllTasks={() => {}}
      />
    </StoryProviders>,
  );
}

afterEach(cleanup);

describe("a promise nobody was asked to keep", () => {
  it("is taken over with one press", async () => {
    const pressed: string[] = [];
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"], contact: ["read"] }),
      "POST /claims/c-1/take-over": () => {
        pressed.push("c-1");
        return jsonResponse({
          claim_id: "c-1",
          task_activity_id: "t-1",
          taken_by_user_id: "u-2",
          taken_by_name: "Priya Raman",
          taken_at: "2026-08-25T12:00:00Z",
        });
      },
    });
    renderCard([OWNERLESS]);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["commitment.takeOver"],
      }),
    );
    await waitFor(() => expect(pressed).toEqual(["c-1"]));
  });

  it("names the colleague who pressed first when the press is refused", async () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"], contact: ["read"] }),
      "POST /claims/c-1/take-over": () =>
        jsonResponse(
          {
            status: 409,
            code: "conflict",
            detail: "Priya Raman took this promise over on 2026-08-25",
          },
          409,
        ),
    });
    renderCard([OWNERLESS]);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["commitment.takeOver"],
      }),
    );
    expect(await screen.findByText(/Priya Raman/)).toBeTruthy();
  });

  it("is not offered to a reader who may not hold tasks", async () => {
    let meServed = false;
    installFetchStub({
      "GET /me": () => {
        meServed = true;
        return meRoute({ activity: ["read"], contact: ["read"] })();
      },
    });
    renderCard([OWNERLESS]);
    await waitFor(() => expect(meServed).toBe(true));
    await act(async () => {});
    expect(
      screen.queryByRole("button", {
        name: englishCopy["commitment.takeOver"],
      }),
    ).toBeNull();
  });

  it("is not offered once it is somebody's task", async () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"], contact: ["read"] }),
    });
    renderCard([{ ...OWNERLESS, task_activity_id: "t-1" }], ["t-1"]);
    // The open task is the promise now, and the Tasks tab lists it.
    await screen.findByRole("heading", { name: "Commitments" });
    await act(async () => {});
    expect(
      screen.queryByRole("button", {
        name: englishCopy["commitment.takeOver"],
      }),
    ).toBeNull();
  });
});

describe("a promise a colleague took over", () => {
  it("says who took it and when, once, on its task's row", async () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"], contact: ["read"] }),
    });
    renderCard(
      [
        {
          ...OWNERLESS,
          task_activity_id: "t-1",
          taken_by_user_id: "u-2",
          taken_by_name: "Priya Raman",
          taken_at: "2026-08-25T12:00:00Z",
        },
      ],
      ["t-1"],
    );
    expect(
      await screen.findAllByText("Priya Raman took this on 25 Aug"),
    ).toHaveLength(1);
    expect(
      screen.getAllByRole("button", { name: "Send the signed contract" }),
    ).toHaveLength(1);
    expect(screen.queryByText(/^Team:/)).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: englishCopy["commitment.takeOver"],
      }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Dismiss" })).toBeNull();
  });
});
