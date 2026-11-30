/** @vitest-environment happy-dom */
import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { formatDateTime } from "../../format/format";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import { type MagicReceipt, magicKey } from "../../lib/magic.queries";
import {
  line,
  receipt,
  renderMagic,
  stub,
  stubPending,
  stubRefusal,
} from "../../testing/magic.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { type MagicPanel, WAITING_LANES } from "./magic";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The lane a reader looks at, found by its own name rather than by position:
// an assertion keyed on order would pass while the rows sat under the wrong
// words.
// The done lane is folded and so hidden until opened; present is what a case
// asks of it, so a lane is found whether or not it is open.
function lane(name: string): Promise<HTMLElement> {
  return screen.findByRole("list", { name, hidden: true });
}

// A part that stays away draws nothing while its read runs too. A case that
// asserts an absence first waits for the read to answer.
async function renderSettled(
  visible: Parameters<typeof MagicPanel>[0] = {},
): Promise<HTMLElement> {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const { container } = renderMagic("en", client, visible);
  await waitFor(() =>
    expect(client.getQueryState(magicKey)?.status).not.toBe("pending"),
  );
  return container;
}

describe("the receipt draws every lane it promises", () => {
  it("puts each lane's rows under that lane's own heading", async () => {
    stub(
      receipt({
        done: [line({ summary: { key: "magic.action.advance_stage" } })],
        needs_you: [
          line({
            id: "00000000-0000-7000-8000-000000000002",
            lane: "needs_you",
            summary: { key: "magic.action.approval_send_email" },
          }),
        ],
        could_not_complete: [
          line({
            id: "00000000-0000-7000-8000-000000000003",
            lane: "could_not_complete",
            summary: {
              key: "magic.action.automation_troubled",
              values: {
                name: "Nightly follow-up",
                outcome: "failed",
                reason_code: "target_missing",
              },
            },
          }),
        ],
        watching: [
          line({
            id: "00000000-0000-7000-8000-000000000004",
            lane: "watching",
            summary: {
              key: "magic.action.capture_reauth_required",
              values: { provider: "Gmail" },
            },
          }),
        ],
        totals: {
          done: 1,
          needs_you: 1,
          could_not_complete: 1,
          watching: 1,
        },
      }),
    );
    renderMagic();
    expect(
      within(await lane(en["magic.lane.done"])).getByText(
        en["magic.action.advance_stage"],
      ),
    ).toBeTruthy();
    expect(
      within(await lane(en["magic.lane.needsYou"])).getByText(
        en["magic.action.approval_send_email"],
      ),
    ).toBeTruthy();
    expect(
      within(await lane(en["magic.lane.couldNotComplete"])).getByText(
        "Could not finish (Failed): the record it acts on no longer exists",
      ),
    ).toBeTruthy();
    expect(
      within(await lane(en["magic.lane.watching"])).getByText(
        "Gmail needs to be connected again",
      ),
    ).toBeTruthy();
    // What waits and what broke lead; what already happened comes last.
    expect(
      screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent),
    ).toEqual([
      en["magic.lane.needsYou"],
      en["magic.lane.couldNotComplete"],
      en["magic.lane.watching"],
      en["magic.lane.done"],
    ]);
  });

  it("draws a group only for a lane with lines in it", async () => {
    stub(
      receipt({
        done: [line(), line({ id: "00000000-0000-7000-8000-000000000009" })],
        totals: { done: 2, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(
      await screen.findByRole("heading", { name: en["magic.lane.done"] }),
    ).toBeTruthy();
    // A clear lane draws nothing, rather than a heading over nothing.
    expect(
      screen.queryByRole("heading", { name: en["magic.lane.needsYou"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("list", { name: en["magic.lane.needsYou"] }),
    ).toBeNull();
  });

  it("names the section and leaves its window to the server", async () => {
    stub(receipt({ done: [line()] }));
    renderMagic();
    expect(
      await screen.findByRole("region", { name: en["magic.heading.brief"] }),
    ).toBeTruthy();
    const reads = vi
      .mocked(fetch)
      .mock.calls.map(([input]) =>
        String(input instanceof Request ? input.url : input),
      )
      .filter((url) => url.split("?")[0].endsWith("/magic"));
    expect(reads).toHaveLength(1);
    expect(reads[0]).not.toContain("since=");
  });

  it("names a source that failed, and beside it one the reader may not see", async () => {
    stub(
      receipt({
        sources_unavailable: [
          { source: "approval", reason: "failed" },
          { source: "automation_health", reason: "withheld" },
        ],
      }),
    );
    renderMagic("en", undefined, { lanes: WAITING_LANES });
    expect(
      await screen.findByRole("region", { name: en["magic.heading.brief"] }),
    ).toBeTruthy();
    expect(screen.getByText("Source did not load: Proposals")).toBeTruthy();
    expect(screen.getByText(/^Source not available to you:/)).toBeTruthy();
  });

  // A quiet window draws nothing: four empty lanes would be a section saying
  // nothing beside the sections that have news.
  it("draws nothing over a quiet window", async () => {
    stub(receipt());
    const container = await renderSettled();
    expect(container.innerHTML).toBe("");
  });

  // What the reader cannot act on is no news: housekeeping, a record type this
  // build cannot place, and the edges of the reader's own access.
  const noNews: ReadonlyArray<[string, Partial<MagicReceipt>]> = [
    [
      "housekeeping",
      { not_shown: [{ reason: "unadmitted_action", count: 12 }] },
    ],
    [
      "unplaceable record types",
      { not_shown: [{ reason: "unknown_entity_type", count: 2 }] },
    ],
    ["a withheld count", { not_shown_count_withheld: true }],
    [
      "changes out of scope",
      { not_shown: [{ reason: "out_of_scope", count: 4 }] },
    ],
    [
      "a source the reader may not see",
      { sources_unavailable: [{ source: "approval", reason: "withheld" }] },
    ],
  ];
  it.each(noNews)("draws no Home part for %s alone", async (_, over) => {
    stub(receipt(over));
    expect((await renderSettled({ lanes: WAITING_LANES })).innerHTML).toBe("");
    cleanup();
    stub(receipt(over));
    const done = await renderSettled({ lanes: ["done"], embedded: true });
    expect(done.innerHTML).toBe("");
  });

  it("lets a waiting row shown elsewhere on Home take the section with it", async () => {
    const waiting = receipt({
      needs_you: [
        line({
          id: "00000000-0000-7000-8000-000000000002",
          lane: "needs_you",
          summary: { key: "magic.action.approval_send_email" },
        }),
      ],
    });
    stub(waiting);
    renderMagic("en", undefined, { lanes: WAITING_LANES });
    await lane("Waiting on you");
    cleanup();

    stub(waiting);
    const container = await renderSettled({
      lanes: WAITING_LANES,
      visibleApprovalIds: ["00000000-0000-7000-8000-000000000002"],
    });
    expect(container.innerHTML).toBe("");
  });

  // The count of changes this build cannot place is an installation's
  // diagnostic, so neither seat reads it on Home, and neither fold says "All".
  const seats: ReadonlyArray<[string, GrantSpec, Partial<MagicReceipt>]> = [
    [
      "an administrator",
      { ai_diagnostics: ["read"] },
      { not_shown: [{ reason: "unknown_entity_type", count: 7 }] },
    ],
    ["an ordinary seat", {}, { not_shown_count_withheld: true }],
  ];
  it.each(seats)(
    "shows %s the visible changes and no count",
    async (_, grant, over) => {
      stub(receipt({ done: [line()], ...over }));
      const client = new QueryClient({
        defaultOptions: { queries: { retry: false } },
      });
      client.setQueryData(
        ["me"],
        meFixture({ allow: { deal: ["read", "update"], ...grant } }),
      );
      renderMagic("en", client);
      expect(await screen.findByText("1 change, one by one")).toBeTruthy();
      expect(screen.queryByText(/\b7 changes?\b/)).toBeNull();
      expect(
        screen.queryByText(/not shown|could not be counted|visible to you/),
      ).toBeNull();
      expect(screen.queryByText(/^All /)).toBeNull();
    },
  );

  it("describes unsupported receipt sentences without printing the key", async () => {
    stub(
      receipt({
        done: [
          line({
            summary: { key: "magic.action.invented_by_a_newer_server" },
            entity: {
              type: "deal",
              id: "00000000-0000-7000-8000-0000000000aa",
              label: "Fleet retrofit",
            },
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(await screen.findByText(en["magic.undescribed"])).toBeTruthy();
    // The row still says what it was about, so the reader loses a sentence
    // rather than the line.
    expect(await screen.findByText("Fleet retrofit")).toBeTruthy();
    expect(screen.queryByText(/magic\.action\./)).toBeNull();
  });

  it("names a proposal's kind and subject in words, never its code", async () => {
    stub(
      receipt({
        needs_you: [
          line({
            id: "0198a0de-0000-7000-8000-00000000d0c2",
            lane: "needs_you",
            summary: {
              key: "magic.action.approval_pending",
              values: { kind: "capture_counterparty" },
            },
          }),
          line({
            id: "0198a0de-0000-7000-8000-00000000d0c3",
            lane: "needs_you",
            summary: {
              key: "magic.action.approval_capture_counterparty",
              values: {
                kind: "capture_counterparty",
                target: "Boris <boris@customer.example>",
              },
            },
          }),
        ],
        totals: { done: 0, needs_you: 2, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    const waiting = await lane("Waiting on you");
    expect(within(waiting).queryByText(/capture_counterparty/)).toBeNull();
    expect(within(waiting).getByText(/Someone new wrote to you/)).toBeTruthy();
    expect(
      within(waiting).getByText("Boris <boris@customer.example>"),
    ).toBeTruthy();
  });

  it("points a waiting decision at that decision, where it is decided", async () => {
    stub(
      receipt({
        needs_you: [
          line({
            id: "0198a0de-0000-7000-8000-00000000d0c1",
            lane: "needs_you",
            summary: {
              key: "magic.action.approval_advance_deal",
              values: { target: "Fleet retrofit" },
            },
            consequence: "magic.consequence.awaits_your_decision",
            // An older server still sends a refusal here; the line must not
            // repeat it as "cannot be undone" about a change nobody made.
            undo: { undoable: false, reason: "no_completed_change" },
          }),
        ],
        totals: { done: 0, needs_you: 1, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    const waiting = await lane("Waiting on you");
    expect(
      within(waiting).queryByText("Nothing happens until you decide."),
    ).toBeNull();
    const decide = within(waiting).getByRole("link", { name: "Decide" });
    expect(decide.getAttribute("href")).toBe(
      "/#/home?approval=0198a0de-0000-7000-8000-00000000d0c1",
    );
    expect(within(waiting).queryAllByRole("button")).toEqual([]);
    expect(within(waiting).queryByText("Undo")).toBeNull();
    expect(
      within(waiting).queryByText(en["magic.undoReason.noCompletedChange"]),
    ).toBeNull();
  });

  it("says why a change cannot be taken back instead of greying a control", async () => {
    stub(
      receipt({
        done: [line({ undo: { undoable: false, reason: "already_undone" } })],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(
      await screen.findByText(en["history.undo.alreadyUndone"]),
    ).toBeTruthy();
  });

  it("says what a job did, why, who it was, and how many records it touched", async () => {
    stub(
      receipt({
        done: [
          line({
            summary: { key: "magic.action.mail_filed" },
            reason: { key: "magic.why.mail_filed" },
            actor: {
              type: "system",
              id: "link-reconcile",
              label: { key: "magic.by.mail_filing" },
            },
            entity: {
              type: "contact",
              id: "00000000-0000-7000-8000-0000000000cc",
              label: "Anna Keller",
            },
            count: 1200,
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(await screen.findByText(en["magic.action.mail_filed"])).toBeTruthy();
    expect(screen.getByText(en["magic.why.mail_filed"])).toBeTruthy();
    const filed = await lane("Done for you");
    expect(within(filed).getByText("Mail filing")).toBeTruthy();
    expect(within(filed).getByText("Anna Keller and 1,199 more")).toBeTruthy();
  });

  it("says a count is a floor when the read behind it was cut short", async () => {
    stub(
      receipt({
        done: [
          line({
            summary: { key: "magic.action.mail_filed" },
            reason: { key: "magic.why.mail_filed" },
            entity: {
              type: "contact",
              id: "00000000-0000-7000-8000-0000000000cc",
              label: "Anna Keller",
            },
            count: 5000,
            count_is_floor: true,
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(
      await screen.findByText("Anna Keller and at least 4,999 more"),
    ).toBeTruthy();
  });

  it("names the one record a cut read saw without claiming it was the only one", async () => {
    stub(
      receipt({
        done: [
          line({
            summary: { key: "magic.action.mail_filed" },
            reason: { key: "magic.why.mail_filed" },
            entity: {
              type: "contact",
              id: "00000000-0000-7000-8000-0000000000cc",
              label: "Anna Keller",
            },
            count_is_floor: true,
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(
      await screen.findByText("Anna Keller, and possibly others"),
    ).toBeTruthy();
  });

  it("counts a retention action without naming any record it touched", async () => {
    stub(
      receipt({
        done: [
          line({
            summary: { key: "magic.action.retention_lead_anonymize" },
            reason: { key: "magic.why.retention", values: { days: "365" } },
            actor: {
              type: "system",
              id: "system",
              label: { key: "magic.by.retention" },
            },
            entity: undefined,
            count: 1200,
            undo: undefined,
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    expect(
      await screen.findByText(en["magic.action.retention_lead_anonymize"]),
    ).toBeTruthy();
    expect(screen.getByText("Retention rule: after 365 days.")).toBeTruthy();
    expect(screen.getByText("1,200 records")).toBeTruthy();
  });

  it("puts an undoable change back with one press, sending the record's version", async () => {
    stub(
      receipt({
        done: [
          line({
            entity: {
              type: "deal",
              id: "00000000-0000-7000-8000-0000000000aa",
              label: "Fleet retrofit",
            },
            undo: {
              undoable: true,
              audit_id: "00000000-0000-7000-8000-0000000000bb",
              version: 7,
            },
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    renderMagic();
    await userEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => {
      const restore = vi
        .mocked(fetch)
        .mock.calls.map(([input]) => input as Request)
        .find((request) =>
          request.url.endsWith(
            "/records/deal/00000000-0000-7000-8000-0000000000aa/history/00000000-0000-7000-8000-0000000000bb/restore",
          ),
        );
      expect(restore?.method).toBe("POST");
      expect(restore?.headers.get("If-Match")).toContain("7");
    });
  });

  // A section of its own takes no room until its read lands. A loader there
  // pulled Home's column up again when nothing turned out to be waiting.
  it("stays away while its own section's read is in flight", () => {
    stubPending();
    const { container } = renderMagic();
    expect(container.querySelector("section")).toBeNull();
    expect(screen.queryByText(en["magic.loading"])).toBeNull();
  });

  it("says it is reading inside a section that waits for it", () => {
    stubPending();
    renderMagic("en", undefined, { lanes: ["done"], embedded: true });
    expect(screen.getAllByText(en["magic.loading"]).length).toBeGreaterThan(0);
  });

  it("reports a refusal as a refusal, never as a quiet morning", async () => {
    stubRefusal();
    renderMagic();
    expect(await screen.findByText(en["magic.failed"])).toBeTruthy();
    expect(
      screen.getByRole("button", { name: en["state.retry"] }),
    ).toBeTruthy();
    expect(screen.queryByRole("list", { name: "Summary" })).toBeNull();
    expect(screen.queryByText("Nothing done for you")).toBeNull();
  });

  // The done part says it on Home, so the waiting part beside it does not.
  it("leaves a refusal to the done part, drawing no waiting section", async () => {
    stubRefusal();
    const container = await renderSettled({ lanes: WAITING_LANES });
    expect(container.innerHTML).toBe("");
  });

  it("offers no undo from a receipt whose refresh failed", async () => {
    stub(
      receipt({
        done: [
          line({
            entity: {
              type: "deal",
              id: "00000000-0000-7000-8000-0000000000aa",
              label: "Fleet retrofit",
            },
            undo: {
              undoable: true,
              audit_id: "00000000-0000-7000-8000-0000000000bb",
              version: 7,
            },
          }),
        ],
        totals: { done: 1, needs_you: 0, could_not_complete: 0, watching: 0 },
      }),
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    renderMagic("en", client);
    expect(await screen.findByRole("button", { name: "Undo" })).toBeTruthy();

    stubRefusal();
    await client.refetchQueries();
    // The cached answer is still in the query, and an undo drawn from it
    // would sit under a section that says it did not load.
    expect(await screen.findByText(en["magic.failed"])).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
    // Nor does it date a window it could not read.
    expect(screen.queryByText(/What Margince did since/)).toBeNull();
    expect(
      screen.queryByRole("list", { name: en["magic.lane.done"] }),
    ).toBeNull();
  });

  // A watching line's occurred_at is when the condition was seen, so a source
  // that broke weeks ago would otherwise read as having broken on page load.
  it("dates a failing source from when it started failing", async () => {
    stub(
      receipt({
        watching: [
          line({
            lane: "watching",
            occurred_at: "2026-09-13T07:30:00Z",
            summary: {
              key: "magic.action.capture_sync_failing",
              values: {
                provider: "google",
                failing_since: "2026-08-20T06:00:00Z",
              },
            },
          }),
        ],
      }),
    );
    renderMagic();
    const when = await screen.findByText(/Failing since/);
    // The outage's own date, not the read's: a client showing occurred_at here
    // would date every watched source to this page load.
    expect(when.textContent).toContain(
      formatDateTime("2026-08-20T06:00:00Z", "en", browserZone()),
    );
  });

  // A source that is off rather than failing has no beginning to report, and
  // inventing one from the read would be the same lie in the other direction.
  it("reports no beginning for a condition that never started failing", async () => {
    stub(
      receipt({
        watching: [
          line({
            lane: "watching",
            summary: {
              key: "magic.action.capture_reauth_required",
              values: { provider: "google" },
            },
          }),
        ],
      }),
    );
    renderMagic();
    within(await lane(en["magic.lane.watching"])).getByText(
      "google needs to be connected again",
    );
    expect(screen.queryByText(/Failing since/)).toBeNull();
  });

  // A RESPONSE THIS CLIENT DID NOT EXPECT MUST NOT TAKE THE PAGE DOWN.
  //
  // The section sits on Home beside every other section. A field read off a
  // shape the server did not send throws inside the shell's render, and costs
  // a reader the whole screen. Version skew is the ordinary way that happens.
  it("calls a lane whose decision source ran past its bound a floor", async () => {
    stub(receipt({ done: [line()], done_is_floor: true }));
    renderMagic();
    expect(await screen.findByText("1+ change, one by one")).toBeTruthy();
    expect(screen.queryByText("1 change, one by one")).toBeNull();
  });

  it("says a lane the server cut at its bound shows only its first lines", async () => {
    stub(
      receipt({
        done: [line()],
        needs_you: [
          line({
            id: "00000000-0000-7000-8000-000000000002",
            lane: "needs_you",
            summary: { key: "magic.action.approval_send_email" },
          }),
        ],
        cut_at_limit: ["done", "needs_you"],
      }),
    );
    renderMagic();
    await lane("Waiting on you");
    expect(screen.getByText(en["magic.laneCut"])).toBeTruthy();
    expect(await screen.findByText("1+ change, one by one")).toBeTruthy();
  });

  it("notes each waiting lane the server cut, and leaves the done lane to its fold", async () => {
    stub(
      receipt({
        done: [line()],
        needs_you: [
          line({
            id: "00000000-0000-7000-8000-000000000002",
            lane: "needs_you",
            summary: { key: "magic.action.approval_send_email" },
          }),
        ],
        could_not_complete: [
          line({
            id: "00000000-0000-7000-8000-000000000003",
            lane: "could_not_complete",
            summary: { key: "magic.action.automation_troubled" },
          }),
        ],
        cut_at_limit: ["done", "needs_you", "could_not_complete"],
      }),
    );
    renderMagic();
    await lane("Waiting on you");
    expect(screen.getAllByText(en["magic.laneCut"])).toHaveLength(2);
  });

  it("adds no note to a lane the server read whole", async () => {
    stub(
      receipt({
        needs_you: [
          line({
            id: "00000000-0000-7000-8000-000000000002",
            lane: "needs_you",
            summary: { key: "magic.action.approval_send_email" },
          }),
        ],
        cut_at_limit: [],
      }),
    );
    renderMagic();
    await lane("Waiting on you");
    expect(screen.queryByText(en["magic.laneCut"])).toBeNull();
  });

  it("says a receipt it cannot read did not load, rather than throwing", async () => {
    stub({ data: [] } as unknown as ReturnType<typeof receipt>);
    renderMagic();
    expect(await screen.findByText(en["state.unavailable"])).toBeTruthy();
  });

  // A lane a newer server renamed is unread, not quiet. Done for you says so
  // once, and the waiting part does not add a section saying only that.
  it("says once, in the done part, that a receipt came back without a lane", async () => {
    // Sent as JSON, an undefined lane is a lane the server never named.
    const skewed = receipt({ done: [line()], watching: undefined });
    stub(skewed);
    const waiting = await renderSettled({ lanes: WAITING_LANES });
    expect(waiting.innerHTML).toBe("");
    cleanup();
    stub(skewed);
    renderMagic("en", undefined, { lanes: ["done"], embedded: true });
    expect(await screen.findByText(en["state.unavailable"])).toBeTruthy();
    expect(screen.getByText("1 small change")).toBeTruthy();
  });
});

it("names the proposed change in the waiting row before opening a decision", async () => {
  stub(
    receipt({
      needs_you: [
        line({
          lane: "needs_you",
          consequence: "magic.consequence.awaits_your_decision",
          summary: {
            key: "magic.action.approval_summary",
            values: { summary: "Close deal Acme renewal as won" },
          },
        }),
      ],
    }),
  );
  renderMagic();
  expect(
    await screen.findByText("Close deal Acme renewal as won", { exact: false }),
  ).not.toBeNull();
  expect(
    screen.queryByText(
      /proposal is waiting for your word|Nothing happens until you decide/,
    ),
  ).toBeNull();
});

describe("a rule that could not finish says why in the reader's language", () => {
  it("translates the outcome and the reason, never the raw words", async () => {
    stub(
      receipt({
        could_not_complete: [
          line({
            lane: "could_not_complete",
            summary: {
              key: "magic.action.automation_troubled",
              values: {
                name: "Route new lead to a task",
                outcome: "failed",
                reason: "the target record could not be found",
                reason_code: "target_missing",
              },
            },
          }),
        ],
        totals: { done: 0, needs_you: 0, could_not_complete: 1, watching: 0 },
      }),
    );
    renderMagic("de");
    expect(
      within(await lane("Konnte nicht abgeschlossen werden")).getByText(
        "Konnte nicht abgeschlossen werden (Fehlgeschlagen): der Datensatz, auf den sie wirkt, existiert nicht mehr",
      ),
    ).toBeTruthy();
  });
});
