/** @vitest-environment happy-dom */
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
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import type { BulkAction, BulkOutcome } from "./leadbulk";
import { LeadBulkBar } from "./leadbulk";

// The bulk bar's disqualify verb. A lead is closed WITH a reason — the
// single-lead dialog requires one, so the fan-out over a selection requires
// the same one, and it rides on every row's own DELETE. A bulk path that
// skipped it would leave `disqualify_reason_id` null on whole batches, which
// is the reporting hole this suite exists to keep shut.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Typed against the generated schema rather than asserted into it: the enum
// members and the required fields are then checked here, so a fixture that has
// drifted from the contract fails at compile time instead of being coerced
// past it.
const leads: components["schemas"]["Lead"][] = [
  {
    id: "l-1",
    full_name: "Jonas Petersen",
    email: "jonas@nordwind.example",
    status: "contacted",
    score: 72,
    source: "manual",
    captured_by: "human:u1",
    version: 3,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  },
  {
    id: "l-2",
    full_name: "Otto Fischer",
    email: "otto@fischer.example",
    status: "new",
    score: 40,
    source: "webform",
    captured_by: "human:u1",
    version: 7,
    created_at: "2026-01-02T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
  },
];

// Three administered reasons, one of them retired: an inactive reason may not
// be applied to a new close, so the picker must not offer it.
const REASONS = {
  data: [
    { id: "r-1", label: "Not a fit", active: true },
    { id: "r-2", label: "No budget", active: true },
    { id: "r-3", label: "Wrong region", active: false },
  ].map((reason, i) => ({
    ...reason,
    sort_order: (i + 1) * 10,
    system: true,
    lead_count: 0,
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  })),
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function problemResponse(status: number, code: string, detail: string) {
  return new Response(JSON.stringify({ title: code, status, code, detail }), {
    status,
    headers: { "content-type": "application/problem+json" },
  });
}

type Deletion = { id: string; body: unknown };

/**
 * The routes the bar reads (the user roster, the reason list) plus a DELETE
 * recorder. `refuse` names the rows the server turns down, so a test can put a
 * partial failure in front of the reader without hand-writing an outcome the
 * component never produced.
 */
function stubFetch(refuse: Readonly<Record<string, () => Response>> = {}): {
  deletions: Deletion[];
} {
  const deletions: Deletion[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      if (request.method === "DELETE") {
        const id = url.pathname.split("/leads/")[1] ?? "";
        deletions.push({ id, body: JSON.parse(await request.text()) });
        const denial = refuse[id];
        return denial
          ? denial()
          : jsonResponse({
              ...leads[0],
              id,
              status: "disqualified",
              archived_at: "2026-02-01T00:00:00Z",
            });
      }
      if (url.pathname.endsWith("/lead-disqualify-reasons")) {
        return jsonResponse(REASONS);
      }
      if (url.pathname.endsWith("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", email: "lena@x.test", display_name: "Lena F." }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({
        data: [],
        page: { next_cursor: null, has_more: false },
      });
    }),
  );
  return { deletions };
}

function render(ui: ReactNode) {
  return renderWithClient(ui).rendered;
}

// The same render, handing back the client so a case can read what the run
// invalidated. Separate rather than folded in, so the existing cases keep
// reading as a reader's story rather than a cache one.
function renderWithClient(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const invalidated: unknown[] = [];
  // The spy is SLOW on purpose. Recording the key synchronously and returning
  // the real promise would let this suite pass with the production `await`
  // deleted — the assertions would read a list the spy had already filled
  // before `onDone` ever ran. Deferring the resolution makes the ordering
  // observable: `settled` only becomes true a tick after the last
  // invalidation, so a caller that did not await sees it false.
  let outstanding = 0;
  const real = client.invalidateQueries.bind(client);
  client.invalidateQueries = ((filters?: { queryKey?: unknown }) => {
    invalidated.push(filters?.queryKey);
    outstanding += 1;
    return real(filters as Parameters<typeof real>[0]).then(
      () =>
        new Promise<void>((resolve) => {
          setTimeout(() => {
            outstanding -= 1;
            resolve();
          }, 0);
        }),
    );
  }) as typeof client.invalidateQueries;
  const rendered = rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
  return { rendered, invalidated, pending: () => outstanding };
}

// The bar's own verb. Once the confirm is open there are two buttons reading
// "Disqualify" — the one that ASKS and the one that DOES — so the bar's is the
// one outside the dialog, exactly as a reader sees it.
const disqualifyButton = () => {
  const dialog = screen.queryByRole("dialog");
  const verb = screen
    .getAllByRole("button", { name: "Disqualify" })
    .find((button) => !dialog?.contains(button));
  if (!verb) {
    throw new Error("the bulk bar has no disqualify verb");
  }
  return verb;
};

/** Press the bar's verb, then answer the confirm it opens. */
async function runDisqualify(user: ReturnType<typeof userEvent.setup>) {
  await user.click(disqualifyButton());
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: "Disqualify",
    }),
  );
}

describe("LeadBulkBar — disqualify", () => {
  it("asks for a reason when pressed without one, and closes nothing", async () => {
    const { deletions } = stubFetch();
    const user = userEvent.setup();
    render(
      <LeadBulkBar canDisqualify leads={leads} onDone={() => undefined} />,
    );

    // Nothing is refused before the reader has tried: the bar stays one row.
    const verb = disqualifyButton();
    expect(
      screen.queryByText(englishCopy["lead.disqualify.reasonRequired"]),
    ).toBeNull();

    await user.click(verb);
    // The sentence is attached to the control, not merely near it, so a
    // screen reader on the button hears what to answer.
    const sentence = await screen.findByText(
      englishCopy["lead.disqualify.reasonRequired"],
    );
    expect(verb.getAttribute("aria-describedby")).toContain(sentence.id);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(deletions).toEqual([]);
  });

  it("offers only the ACTIVE reasons, and sends the chosen one on every row's own DELETE", async () => {
    const { deletions } = stubFetch();
    const done: Array<{
      outcomes: readonly BulkOutcome[];
      action: BulkAction;
    }> = [];
    const user = userEvent.setup();
    render(
      <LeadBulkBar
        canDisqualify
        leads={leads}
        onDone={(outcomes, action) => done.push({ outcomes, action })}
      />,
    );

    // Opened by hand rather than through pickOption: the offered set is what
    // this case is about, and pickOption's first act is the trigger click that
    // would close the popup the assertion needs open.
    const picker = await screen.findByRole("combobox", { name: "Reason" });
    await user.click(picker);
    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual(["Not a fit", "No budget"]);
    await user.click(screen.getByRole("option", { name: "No budget" }));

    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await runDisqualify(user);

    await waitFor(() => expect(deletions).toHaveLength(2));
    expect(deletions).toEqual([
      { id: "l-1", body: { reason_id: "r-2" } },
      { id: "l-2", body: { reason_id: "r-2" } },
    ]);
    await waitFor(() => expect(done).toHaveLength(1));
    // The verb reports the reason it applied, because that reason is the
    // mutation's own variable rather than a value read back out of the render
    // the reader has since left.
    expect(done[0].action).toEqual({ kind: "disqualify", reasonId: "r-2" });
    expect(done[0].outcomes.every((outcome) => !outcome.error)).toBe(true);
  });

  it("names the rows that refused instead of claiming the batch closed", async () => {
    const { deletions } = stubFetch({
      "l-2": () => problemResponse(404, "not_found", "not found"),
    });
    const done: Array<readonly BulkOutcome[]> = [];
    const user = userEvent.setup();
    render(
      <LeadBulkBar
        canDisqualify
        leads={leads}
        onDone={(outcomes) => done.push(outcomes)}
      />,
    );

    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "Not a fit",
    );
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await runDisqualify(user);

    await waitFor(() => expect(deletions).toHaveLength(2));
    // Both rows were attempted, one refused, and the bar says so by name with
    // the server's own reason — the caller then keeps that row selected.
    expect(await screen.findByText(/1 not applied/)).toBeTruthy();
    expect(screen.getByText(/Otto Fischer: /)).toBeTruthy();
    await waitFor(() => expect(done).toHaveLength(1));
    expect(
      done[0].map((outcome) => [outcome.id, Boolean(outcome.error)]),
    ).toEqual([
      ["l-1", false],
      ["l-2", true],
    ]);
  });

  // A bulk run writes MANY leads, and each of them has an open detail page
  // somewhere. The list is `["leads", query]`; the detail page is the sibling
  // `["lead", id]`, which prefix invalidation does not walk to — so naming
  // only the list left forty pages showing the owner the run had just changed.
  it("invalidates every lead the run touched, refused ones included", async () => {
    const { deletions } = stubFetch({
      "l-2": () =>
        new Response(
          JSON.stringify({
            code: "version_skew",
            detail: "Somebody else changed this lead.",
          }),
          { status: 409, headers: { "content-type": "application/json" } },
        ),
    });
    const user = userEvent.setup();
    const { invalidated } = renderWithClient(
      <LeadBulkBar canDisqualify leads={leads} onDone={() => undefined} />,
    );

    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "No budget",
    );
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await runDisqualify(user);
    await waitFor(() => expect(deletions).toHaveLength(2));

    await waitFor(() => expect(invalidated).toContainEqual(["lead", "l-1"]));
    expect(
      invalidated.filter((key) => Array.isArray(key) && key[0] === "leads"),
    ).toHaveLength(1);
    expect(invalidated).toContainEqual(["record-history", "lead", "l-1"]);
    // The REFUSED row too. Its refusal was a version conflict, which is the
    // server saying its row moved — so it is the row whose cached version is
    // least trustworthy, not the one to skip.
    expect(invalidated).toContainEqual(["lead", "l-2"]);
  });

  // The case the partial-failure test above cannot see, because a successful
  // sibling's `["leads"]` invalidation masks it: a run in which EVERY row
  // refuses. Filtering to the successes emptied the set, `Promise.all([])`
  // resolved instantly, and nothing was invalidated — so the reader keeps the
  // selection to retry, retries against the very version that just conflicted,
  // and conflicts forever until they reload the page by hand.
  it("refetches after a run in which every row refused", async () => {
    const conflict = () =>
      new Response(
        JSON.stringify({
          code: "version_skew",
          detail: "Somebody else changed this lead.",
        }),
        { status: 409, headers: { "content-type": "application/json" } },
      );
    const { deletions } = stubFetch({ "l-1": conflict, "l-2": conflict });
    const user = userEvent.setup();
    const { invalidated } = renderWithClient(
      <LeadBulkBar canDisqualify leads={leads} onDone={() => undefined} />,
    );

    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "No budget",
    );
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await runDisqualify(user);
    await waitFor(() => expect(deletions).toHaveLength(2));

    await waitFor(() => expect(invalidated).toContainEqual(["leads"]));
    expect(invalidated).toContainEqual(["lead", "l-1"]);
    expect(invalidated).toContainEqual(["lead", "l-2"]);
  });

  // The ordering the production `await` exists for, asserted rather than
  // assumed. The reader keeps their selection after a refused run, so the
  // moment the verbs come back is the moment a retry can fire — and a retry
  // that fires while the refetch is still in flight resends the very version
  // that just conflicted.
  //
  // What this pins is that `onDone` runs after the invalidations SETTLE, which
  // is what the code can honestly promise: `invalidateQueries` resolves whether
  // its refetch succeeded or failed, so awaiting it closes the race and does
  // not guarantee fresh rows after a refetch the server refused.
  it("hands the verbs back only after the refetch has settled", async () => {
    const { deletions } = stubFetch();
    const user = userEvent.setup();
    const outstandingWhenDone: number[] = [];
    const { pending } = renderWithClient(
      <LeadBulkBar
        canDisqualify
        leads={leads}
        onDone={() => outstandingWhenDone.push(pending())}
      />,
    );

    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "No budget",
    );
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await runDisqualify(user);
    await waitFor(() => expect(deletions).toHaveLength(2));

    await waitFor(() => expect(outstandingWhenDone).toHaveLength(1));
    // Zero in flight at the moment the caller was told the run was done.
    expect(outstandingWhenDone[0]).toBe(0);
  });
});

describe("LeadBulkBar — confirm and busy state", () => {
  const many = (n: number): components["schemas"]["Lead"][] =>
    Array.from({ length: n }, (_, i) => ({
      ...leads[0],
      id: `l-${i + 1}`,
      full_name: `Lead ${i + 1}`,
    }));

  async function chooseReasonAndOwner(
    user: ReturnType<typeof userEvent.setup>,
  ) {
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "No budget",
    );
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "New owner" }),
      "Lena F.",
    );
  }

  async function openDisqualifyConfirm(leadCount: number) {
    stubFetch();
    const user = userEvent.setup();
    render(
      <LeadBulkBar
        canDisqualify
        leads={many(leadCount)}
        onDone={() => undefined}
      />,
    );
    await chooseReasonAndOwner(user);
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await user.click(disqualifyButton());
    return screen.findByRole("dialog");
  }

  it("warns Large change on Disqualify above ten leads", async () => {
    const dialog = await openDisqualifyConfirm(11);
    expect(
      within(dialog).getByText(englishCopy["bulk.largeTitle"]),
    ).toBeTruthy();
  });

  it("shows no Large change warning on Disqualify at ten leads", async () => {
    const dialog = await openDisqualifyConfirm(10);
    expect(
      within(dialog).queryByText(englishCopy["bulk.largeTitle"]),
    ).toBeNull();
  });

  it("asks before assigning, warns above ten and sends nothing on Cancel", async () => {
    const sent: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        if (request.method === "POST") {
          sent.push(url.pathname);
          return jsonResponse({ results: [] });
        }
        if (url.pathname.endsWith("/users")) {
          return jsonResponse({
            data: [{ id: "u-9", email: "l@x.test", display_name: "Lena F." }],
            page: { next_cursor: null, has_more: false },
          });
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    const user = userEvent.setup();
    render(
      <LeadBulkBar canDisqualify leads={many(11)} onDone={() => undefined} />,
    );
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "New owner" }),
      "Lena F.",
    );
    await user.click(screen.getByRole("button", { name: "Assign" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText("Assign 11 leads to Lena F.?"),
    ).toBeTruthy();
    expect(
      within(dialog).getByText(englishCopy["bulk.largeTitle"]),
    ).toBeTruthy();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(sent).toEqual([]);
  });

  it("hands the selection back to the unassigned queue with a null owner", async () => {
    const bodies: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        if (request.method === "POST") {
          const body = JSON.parse(await request.text());
          bodies.push(body);
          return jsonResponse({
            results: body.leads.map((lead: { id: string }) => ({
              lead_id: lead.id,
              outcome: "assigned",
              version: 2,
            })),
          });
        }
        if (url.pathname.endsWith("/users")) {
          return jsonResponse({
            data: [{ id: "u-9", email: "l@x.test", display_name: "Lena F." }],
            page: { next_cursor: null, has_more: false },
          });
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    const onDone = vi.fn();
    const user = userEvent.setup();
    render(<LeadBulkBar canDisqualify leads={many(2)} onDone={onDone} />);
    const owner = await screen.findByRole("combobox", { name: "New owner" });
    await pickOption(user, owner, "Unassigned");
    await user.click(screen.getByRole("button", { name: "Assign" }));
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText("Return 2 leads to the unassigned queue?"),
    ).toBeTruthy();
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["lead.bulkReturn"],
      }),
    );

    await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
    expect(bodies).toEqual([
      {
        owner_id: null,
        leads: [
          { id: "l-1", version: leads[0]?.version },
          { id: "l-2", version: leads[0]?.version },
        ],
      },
    ]);
  });

  it("keeps Disqualify disabled while an Assign runs", async () => {
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        if (request.method === "POST") {
          await gate;
          return jsonResponse({ results: [] });
        }
        if (url.pathname.endsWith("/lead-disqualify-reasons")) {
          return jsonResponse(REASONS);
        }
        if (url.pathname.endsWith("/users")) {
          return jsonResponse({
            data: [{ id: "u-9", email: "l@x.test", display_name: "Lena F." }],
            page: { next_cursor: null, has_more: false },
          });
        }
        return jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        });
      }),
    );
    const user = userEvent.setup();
    render(
      <LeadBulkBar canDisqualify leads={leads} onDone={() => undefined} />,
    );
    await chooseReasonAndOwner(user);
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
    await user.click(screen.getByRole("button", { name: "Assign" }));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Assign",
      }),
    );

    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(true),
    );
    release();
    await waitFor(() =>
      expect(disqualifyButton().hasAttribute("disabled")).toBe(false),
    );
  });
});

describe("reviewing dormant imports", () => {
  const dormant = leads.map((lead) => ({
    ...lead,
    status: "new" as const,
    source: "import",
    assessment_status: "dormant" as const,
    writable: true,
  }));
  async function review(user: ReturnType<typeof userEvent.setup>) {
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Reason" }),
      "Not a fit",
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["lead.reviewArchive"] }),
    );
    return within(await screen.findByRole("dialog"));
  }
  it("shows each reviewed lead, allows cancellation and sends each dormant version only on confirmation", async () => {
    const { deletions } = stubFetch();
    const user = userEvent.setup();
    render(
      <LeadBulkBar canDisqualify leads={dormant} onDone={() => undefined} />,
    );
    const dialog = await review(user);
    expect(dialog.getByText("Jonas Petersen")).toBeTruthy();
    expect(dialog.getByText("Otto Fischer")).toBeTruthy();
    expect(dialog.getByText(/Closed with the reason/)).toBeTruthy();
    await user.keyboard("{Escape}");
    expect(deletions).toEqual([]);
    await user.click(
      screen.getByRole("button", { name: englishCopy["lead.reviewArchive"] }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: englishCopy["lead.confirmArchive"],
      }),
    );
    await waitFor(() =>
      expect(deletions).toEqual([
        { id: "l-1", body: { reason_id: "r-1", dormant_version: 3 } },
        { id: "l-2", body: { reason_id: "r-1", dormant_version: 7 } },
      ]),
    );
  });
  it("does not substitute a refreshed version once the decision is open", async () => {
    const { deletions } = stubFetch();
    const user = userEvent.setup();
    const client = new QueryClient();
    const bar = (version: number) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <LeadBulkBar
            canDisqualify
            leads={[{ ...dormant[0], version }]}
            onDone={() => undefined}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const view = rtlRender(bar(3));
    const dialog = await review(user);
    view.rerender(bar(4));
    const confirm = dialog.getByRole("button", {
      name: englishCopy["lead.confirmArchive"],
    });
    await user.click(confirm);
    expect(deletions).toEqual([]);
    expect(confirm.hasAttribute("disabled")).toBe(true);
  });
  it("keeps the cleanup controls out of a read-only selection", async () => {
    stubFetch();
    render(
      <LeadBulkBar
        canDisqualify={false}
        leads={dormant}
        onDone={() => undefined}
      />,
    );
    expect(
      screen.queryByRole("button", { name: englishCopy["lead.reviewArchive"] }),
    ).toBeNull();
    expect(screen.queryByRole("combobox", { name: "Reason" })).toBeNull();
  });
});
