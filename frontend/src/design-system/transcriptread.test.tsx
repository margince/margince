/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { activityTimeline } from "./activitytimeline";
import { TimelineRow } from "./timeline";
import { isTranscriptActivity, TranscriptReadCard } from "./transcriptread";
import { TranscriptSummary } from "./transcriptsummary";

// Reading a meeting transcript for the next steps it states (S-E04.3).
//
// The three outcomes are the whole point of the surface and are asserted apart
// on purpose: still reading, read it and it stated nothing, and could not read
// it are different answers about the transcript, and a rep who cannot tell the
// last two apart either distrusts a correct empty answer or trusts a broken
// one.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

type Report = {
  read_id: string;
  activity_id: string;
  status: "queued" | "running" | "done" | "failed";
  status_detail?: string | null;
  detail?: string | null;
  line_count: number;
  proposal_ids: string[];
  proposals: {
    id: string;
    asked_of: { seat_id: string; name?: string | null; is_you: boolean };
  }[];
  created_at: string;
  summary_refused: boolean;
  summary?: {
    read_id: string;
    generated_at: string;
    key_points: { text: string; source_lines: number[] }[];
    next_steps: { text: string; source_lines: number[] }[];
  };
};

function report(overrides: Partial<Report>): Report {
  return {
    read_id: "rd-1",
    activity_id: "a-1",
    status: "done",
    line_count: 48,
    proposal_ids: [],
    proposals: [],
    created_at: "2026-08-01T09:00:00Z",
    summary_refused: false,
    ...overrides,
  };
}

/**
 * Stubs the three transcript-reading endpoints.
 *
 * `stored` is the reading this activity already has. Both the latest read and
 * the read-by-id serve it, and the card joins the two. Absent, the latest read
 * answers 204 ("never read"), the state of a transcript nobody has looked at.
 */
function stubReads(options: {
  stored?: Report;
  latest?: () => Response;
  read?: () => Response;
  post?: () => Response;
  // What became of each staged approval, by id. The card asks the approval
  // itself what its status is, because the reading's own proposal_ids is a
  // frozen record of what it STAGED and never learns that one was decided.
  // Unnamed ids answer "pending", which is the state a freshly staged one is
  // in.
  approvals?: Record<string, { status: string; effect_failed_at?: string }>;
  approvalStatus?: number;
}) {
  const calls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test.local",
      );
      const method = request?.method ?? init?.method ?? "GET";
      calls.push(`${method} ${url.pathname}`);
      if (method === "POST") {
        return (
          options.post ??
          (() => jsonResponse({ read_id: "rd-1", status: "queued" }, 202))
        )();
      }
      const approval = /\/approvals\/([^/]+)$/.exec(url.pathname);
      if (approval) {
        if (options.approvalStatus) {
          return jsonResponse({}, options.approvalStatus);
        }
        const id = approval[1];
        return jsonResponse({
          id,
          status: options.approvals?.[id]?.status ?? "pending",
          ...(options.approvals?.[id]?.effect_failed_at
            ? { effect_failed_at: options.approvals[id].effect_failed_at }
            : {}),
        });
      }
      if (url.pathname.endsWith("/transcript-proposals/latest")) {
        if (options.latest) {
          return options.latest();
        }
        return options.stored
          ? jsonResponse(options.stored)
          : new Response(null, { status: 204 });
      }
      return (
        options.read ?? (() => jsonResponse(options.stored ?? report({})))
      )();
    }),
  );
  return { calls };
}

function renderWatched(initial: Report["status"]) {
  let status = initial;
  stubReads({
    stored: report({ status }),
    read: () => jsonResponse(report({ status })),
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidated = vi.spyOn(client, "invalidateQueries");
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <TranscriptReadCard activityId="a-1" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return {
    client,
    invalidated,
    setStatus: (next: Report["status"]) => {
      status = next;
    },
  };
}

describe("reading a transcript for its next steps", () => {
  it("retries the timed out transcript read without starting another reading", async () => {
    let busy = true;
    const { calls } = stubReads({
      stored: report({}),
      read: () =>
        busy
          ? jsonResponse({ status: 503, code: "request_timed_out" }, 503)
          : jsonResponse(report({ status: "failed" })),
    });
    render(<TranscriptReadCard activityId="a-1" />);
    const retry = await screen.findByRole("button", {
      name: englishCopy["common.retry"],
    });
    busy = false;
    await userEvent.click(retry);
    expect(
      await screen.findByText(englishCopy["transcriptread.failedTitle"]),
    ).toBeTruthy();
    expect(calls.every((call) => call.startsWith("GET "))).toBe(true);
  });

  it("starts a reading on click and shows what it staged, with a way into Today", async () => {
    const user = userEvent.setup();
    const { calls } = stubReads({
      read: () =>
        jsonResponse(report({ proposal_ids: ["ap-1", "ap-2", "ap-3"] })),
    });
    render(<TranscriptReadCard activityId="a-1" />);

    await user.click(
      screen.getByRole("button", { name: englishCopy["transcriptread.cta"] }),
    );
    await waitFor(() =>
      expect(
        calls.some(
          (call) =>
            call === "POST /v1/activities/a-1/transcript-proposals" ||
            call.endsWith("/activities/a-1/transcript-proposals"),
        ),
      ).toBe(true),
    );

    // How much was read, so a cited line reads against the size of the whole.
    expect(await screen.findByText("48 lines read")).toBeTruthy();
    expect(screen.getByText("3 next steps awaiting review")).toBeTruthy();
    // The 🟡 tier is drawn, never spelled as an emoji.
    expect(
      screen.getByRole("img", { name: englishCopy["autonomy.confirm"] }),
    ).toBeTruthy();

    await user.click(
      screen.getByRole("button", { name: englishCopy["enrich.toInbox"] }),
    );
    expect(window.location.hash).toContain("worklist");
  });

  it("says a transcript stated nothing, in the server's own words, and offers no trip to Today", async () => {
    stubReads({
      stored: report({
        status_detail: "Nobody committed to anything in this call.",
      }),
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText("Nobody committed to anything in this call."),
    ).toBeTruthy();
    expect(screen.getByText("48 lines read")).toBeTruthy();
    expect(screen.getByText("Done")).toBeTruthy();
    // A correct empty answer is not a queue of work: nothing to review, and
    // nowhere to go.
    expect(
      screen.queryByRole("button", { name: englishCopy["enrich.toInbox"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("img", { name: englishCopy["autonomy.confirm"] }),
    ).toBeNull();
  });

  it("explains a reading it could not finish, and never as an empty result", async () => {
    stubReads({
      stored: report({
        status: "failed",
        line_count: 0,
        status_detail: "The model refused: this transcript is too long.",
      }),
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText(
        "The model refused: this transcript is too long.",
      ),
    ).toBeTruthy();
    expect(screen.getByText("Failed")).toBeTruthy();
    expect(screen.queryByText("Done")).toBeNull();
    expect(
      screen.queryByText(englishCopy["transcriptread.nothingStated"]),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["enrich.toInbox"] }),
    ).toBeNull();
  });

  it("falls back to its own words when a terminal reading carries no detail", async () => {
    stubReads({ stored: report({ status: "failed" }) });
    render(<TranscriptReadCard activityId="a-1" />);

    // The claim is the heading and what it cost is the body, so both halves are
    // asserted: a heading alone would pass on a notice that never says nothing
    // was staged.
    expect(
      await screen.findByText(englishCopy["transcriptread.failedTitle"]),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["transcriptread.failedFallback"]),
    ).toBeTruthy();
  });

  it("says a reading is still going, and claims no outcome while it is", async () => {
    stubReads({ stored: report({ status: "running", line_count: 0 }) });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(await screen.findByText("Reading…")).toBeTruthy();
    // A reading in flight has read nothing yet as far as the reader is
    // concerned: no line count, no verdict, no empty-result notice.
    expect(screen.queryByText("0 lines read")).toBeNull();
    expect(
      screen.queryByText(englishCopy["transcriptread.nothingStated"]),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: englishCopy["enrich.toInbox"] }),
    ).toBeNull();
  });

  it("shows a reading that finished after the rep navigated away", async () => {
    stubReads({ stored: report({ proposal_ids: ["ap-1"] }) });
    render(<TranscriptReadCard activityId="a-1" />);

    // Nobody pressed anything in this tab; the latest read is what makes a
    // finished reading findable at all.
    expect(await screen.findByText("1 next step awaiting review")).toBeTruthy();
  });

  // The defect a rehearsal met: accept the only suggestion, watch the task
  // appear, come back and the card still says one is waiting. proposal_ids is
  // written once and never learns a decision was made, so the count was right
  // and the sentence was about a different fact.
  it("says a decided suggestion was reviewed, not that it is waiting", async () => {
    stubReads({
      stored: report({ proposal_ids: ["ap-1"] }),
      approvals: { "ap-1": { status: "approved" } },
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(await screen.findByText("1 suggestion reviewed")).toBeTruthy();
    expect(screen.getByText("1 accepted, 0 declined")).toBeTruthy();
    expect(screen.queryByText("1 next step awaiting review")).toBeNull();
  });

  it("counts only what is still waiting when some of a batch is decided", async () => {
    stubReads({
      stored: report({ proposal_ids: ["ap-1", "ap-2", "ap-3"] }),
      approvals: {
        "ap-1": { status: "approved" },
        "ap-2": { status: "rejected" },
      },
    });
    render(<TranscriptReadCard activityId="a-1" />);

    // One of the three is undecided, and that is the number a rep acts on.
    expect(await screen.findByText("1 next step awaiting review")).toBeTruthy();
  });

  it("names a rejected suggestion as declined rather than accepted", async () => {
    stubReads({
      stored: report({ proposal_ids: ["ap-1"] }),
      approvals: { "ap-1": { status: "rejected" } },
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(await screen.findByText("1 suggestion reviewed")).toBeTruthy();
    expect(screen.getByText("0 accepted, 1 declined")).toBeTruthy();
  });

  // Expiry is not a review. Counting it as one tells a rep somebody looked at
  // the suggestion when nobody did.
  it("keeps an expired suggestion out of the accepted and declined counts", async () => {
    stubReads({
      stored: report({ proposal_ids: ["ap-1"] }),
      approvals: { "ap-1": { status: "expired" } },
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(await screen.findByText("1 expired without review")).toBeTruthy();
    expect(screen.queryByText(/accepted/)).toBeNull();
    // And not "1 suggestion reviewed" beside it. Counting every staged id as
    // reviewed put the two claims on the card at once, each contradicting the
    // other.
    expect(screen.queryByText("1 suggestion reviewed")).toBeNull();
  });

  // An approved suggestion whose effect did not run produced NO task. Reading
  // the status alone would tell a rep the work exists when it does not, which
  // is the one wrong answer here that costs them a commitment.
  it("says an accepted suggestion did not produce its task", async () => {
    stubReads({
      stored: report({ proposal_ids: ["ap-1"] }),
      approvals: {
        "ap-1": {
          status: "approved",
          effect_failed_at: "2026-09-07T09:00:00Z",
        },
      },
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText(
        "1 accepted suggestion did not produce its task.",
      ),
    ).toBeTruthy();
  });

  // A status nobody could read is not a reviewed one. Claiming everything is
  // decided on the strength of a failed read is the same lie in the other
  // direction.
  it("says a status it could not read is unavailable", async () => {
    stubReads({
      stored: report({
        proposal_ids: ["ap-1"],
        proposals: [
          { id: "ap-1", asked_of: { seat_id: "u-me", is_you: true } },
        ],
      }),
      approvalStatus: 403,
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText("Status unavailable for 1 suggestion"),
    ).toBeTruthy();
    // A status nobody could read is not a decision somebody made.
    expect(screen.queryByText("1 suggestion reviewed")).toBeNull();
  });

  // A suggestion put to the colleague who made the promise is theirs to
  // decide. The card says who it was sent to and never asks for a status it
  // may not read, so nothing reads as a failure.
  it("says a colleague's suggestion was sent to them, and reads no status for it", async () => {
    const { calls } = stubReads({
      stored: report({
        detail:
          "added 1 task for you; sent 1 suggestion to Anna Example to confirm",
        proposal_ids: ["ap-1"],
        proposals: [
          {
            id: "ap-1",
            asked_of: {
              seat_id: "u-anna",
              name: "Anna Example",
              is_you: false,
            },
          },
        ],
      }),
      approvalStatus: 403,
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText(
        "added 1 task for you; sent 1 suggestion to Anna Example to confirm",
      ),
    ).toBeTruthy();
    expect(calls.some((call) => call.includes("/approvals/"))).toBe(false);
    expect(screen.queryByText(/Status unavailable/)).toBeNull();
  });

  it("shows what the reading did beside the suggestions waiting on the reader", async () => {
    stubReads({
      stored: report({
        detail:
          "added 1 task for Anna Example; you were asked to confirm 1 suggestion",
        proposal_ids: ["ap-1"],
        proposals: [
          { id: "ap-1", asked_of: { seat_id: "u-me", is_you: true } },
        ],
      }),
    });
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByText(
        "added 1 task for Anna Example; you were asked to confirm 1 suggestion",
      ),
    ).toBeTruthy();
    expect(await screen.findByText("1 next step awaiting review")).toBeTruthy();
  });

  it("refreshes timelines, tasks, worklist and the activity when a running reading turns done", async () => {
    const { client, invalidated, setStatus } = renderWatched("running");
    expect(await screen.findByText("Reading…")).toBeTruthy();
    expect(invalidated).not.toHaveBeenCalled();

    setStatus("done");
    await client.refetchQueries({ queryKey: ["transcript-read"] });

    await waitFor(() =>
      expect(invalidated).toHaveBeenCalledWith({ queryKey: ["tasks"] }),
    );
    expect(invalidated).toHaveBeenCalledWith({ queryKey: ["worklist"] });
    expect(invalidated).toHaveBeenCalledWith({ queryKey: ["activity", "a-1"] });
    const predicate = invalidated.mock.calls
      .map(([filters]) => filters?.predicate)
      .find((one) => one !== undefined);
    expect(predicate).toBeDefined();
    const matches = (queryKey: unknown[]) =>
      predicate?.({ queryKey } as never) ?? false;
    expect(matches(["activities", "contact", "c-1"])).toBe(true);
    expect(matches(["company360", "co-1"])).toBe(true);
    expect(matches(["contact360", "c-1"])).toBe(true);
    expect(matches(["project", "p-1", "360"])).toBe(true);
    expect(matches(["settings", "profile"])).toBe(false);
  });

  it("refreshes nothing when a running reading fails", async () => {
    const { client, invalidated, setStatus } = renderWatched("running");
    expect(await screen.findByText("Reading…")).toBeTruthy();

    setStatus("failed");
    await client.refetchQueries({ queryKey: ["transcript-read"] });

    expect(await screen.findByText("Failed")).toBeTruthy();
    expect(invalidated).not.toHaveBeenCalled();
  });

  it("offers a first reading, and no outcome, on a transcript nobody has read", async () => {
    stubReads({});
    render(<TranscriptReadCard activityId="a-1" />);

    expect(
      await screen.findByRole("button", {
        name: englishCopy["transcriptread.cta"],
      }),
    ).toBeTruthy();
    await waitFor(() => expect(screen.queryByText("Done")).toBeNull());
    expect(screen.queryByText("48 lines read")).toBeNull();
  });

  it("surfaces an unconfigured model as its own cause, not a generic failure", async () => {
    const user = userEvent.setup();
    stubReads({ post: () => jsonResponse({ title: "not implemented" }, 501) });
    render(<TranscriptReadCard activityId="a-1" />);

    await user.click(
      screen.getByRole("button", { name: englishCopy["transcriptread.cta"] }),
    );
    expect(
      await screen.findByText(englishCopy["transcriptread.unavailable"]),
    ).toBeTruthy();
  });
});

// Which rows carry the offer. `source_system` is an idempotency-key part on
// every activity kind, so the gate is the pair — a mail connector stamping
// some future value there must not put "read this transcript" on an email.
describe("which activity carries a transcript", () => {
  const base = {
    id: "a-1",
    occurred_at: "2026-08-01T09:00:00Z",
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-01T09:00:00Z",
    updated_at: "2026-08-01T09:00:00Z",
  };

  it("recognises a call or a meeting logged as a transcript", () => {
    expect(
      isTranscriptActivity({
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        kind: "call",
        source_system: "transcript",
      }),
    ).toBe(true);
    expect(
      isTranscriptActivity({
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        kind: "meeting",
        source_system: "transcript",
      }),
    ).toBe(true);
  });

  it("leaves an ordinary meeting and a mail-sourced row alone", () => {
    expect(
      isTranscriptActivity({
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        kind: "meeting",
      }),
    ).toBe(false);
    expect(
      isTranscriptActivity({
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        kind: "email",
        source_system: "transcript",
      }),
    ).toBe(false);
  });

  it("attaches the reading card to the transcript row of a timeline, and only it", () => {
    const [transcript, note] = activityTimeline([
      {
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        kind: "call",
        source_system: "transcript",
      },
      {
        occurred_precision: "instant",
        offers_email: false,
        ...base,
        id: "a-2",
        kind: "note",
      },
    ]);
    expect(transcript.detail).toBeTruthy();
    expect(note.detail).toBeUndefined();
    expect(transcript.lead).toBeTruthy();
    expect(note.lead).toBeUndefined();
  });
});

describe("the summary a reading wrote onto the meeting", () => {
  const summary = {
    read_id: "rd-1",
    generated_at: "2026-08-01T09:01:00Z",
    key_points: [
      { text: "Volumes rose fifteen percent.", source_lines: [3, 4] },
    ],
    next_steps: [
      { text: "Lars sends the revised pricing by Friday.", source_lines: [4] },
    ],
  };

  it("shows the key points and next steps with the AI mark and the lines each cites", async () => {
    stubReads({ stored: report({ summary }) });
    render(<TranscriptSummary activityId="a-1" />);

    const section = await screen.findByRole("region", {
      name: englishCopy["transcriptread.summaryTitle"],
    });
    expect(section.textContent).toContain("AI-assisted");
    expect(
      screen
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual(["Key points", "Next steps"]);
    expect(screen.getByText("Volumes rose fifteen percent.")).toBeTruthy();
    expect(screen.getByText("lines 3–4")).toBeTruthy();
    expect(
      screen.getByText("Lars sends the revised pricing by Friday."),
    ).toBeTruthy();
    expect(screen.getByText("line 4")).toBeTruthy();
  });

  it("sits above the transcript on the meeting's timeline row", async () => {
    stubReads({ stored: report({ summary }) });
    const [entry] = activityTimeline([
      {
        id: "a-1",
        kind: "meeting",
        subject: "Graz volumes",
        source_system: "transcript",
        body: "Ines: Thanks for making time.\nLars: I will send the pricing.",
        occurred_at: "2026-08-01T09:00:00Z",
        occurred_precision: "instant",
        offers_email: false,
        is_done: false,
        source: "manual",
        captured_by: "human:u-1",
        created_at: "2026-08-01T09:00:00Z",
        updated_at: "2026-08-01T09:00:00Z",
      },
    ]);
    if (!entry) throw new Error("the adapter dropped the row");
    render(
      <ul>
        <TimelineRow entry={entry} zone={browserZone()} />
      </ul>,
    );

    const point = await screen.findByText("Volumes rose fifteen percent.");
    const transcript = screen.getByText(/Thanks for making time/);
    expect(
      point.compareDocumentPosition(transcript) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("draws nothing for a meeting no reading has summarized", async () => {
    const { calls } = stubReads({});
    const { container } = render(<TranscriptSummary activityId="a-1" />);
    await waitFor(() =>
      expect(calls.some((call) => call.endsWith("/latest"))).toBe(true),
    );
    expect(container.textContent).toBe("");
  });

  it("shows the summary of a reading that finished between the latest read and the card's own", async () => {
    let latestReads = 0;
    stubReads({
      latest: () => {
        latestReads += 1;
        return jsonResponse(
          latestReads === 1
            ? report({ status: "running" })
            : report({ summary }),
        );
      },
      read: () => jsonResponse(report({ summary })),
    });
    render(
      <>
        <TranscriptSummary activityId="a-1" />
        <TranscriptReadCard activityId="a-1" />
      </>,
    );

    expect(
      await screen.findByText("Volumes rose fifteen percent."),
    ).toBeTruthy();
    expect(latestReads).toBe(2);
  });

  it("says in the reading box that this reading wrote no summary, and keeps the earlier one", async () => {
    stubReads({
      stored: report({
        summary_refused: true,
        summary,
        status_detail: "Nobody committed to anything in this call.",
      }),
    });
    render(
      <>
        <TranscriptSummary activityId="a-1" />
        <TranscriptReadCard activityId="a-1" />
      </>,
    );

    expect(
      await screen.findByText(englishCopy["transcriptread.summaryRefused"]),
    ).toBeTruthy();
    expect(screen.getByText("Volumes rose fifteen percent.")).toBeTruthy();
  });
});
