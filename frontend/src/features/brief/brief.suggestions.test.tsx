/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { stable } from "../../format/collate";
import { en } from "../../i18n/en";
import { briefKey } from "../../lib/workkeys";
import { ranked } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefSuggestions } from "./brief.suggestions";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const findOpener = () =>
  screen.findByRole("button", { name: en["brief.suggestions.show"] });

function referenceAnswer(
  query: URLSearchParams,
  references: readonly components["schemas"]["RecordReference"][],
) {
  expect(query.get("kind")).toBe("deal");
  const ids = query.getAll("id");
  expect(ids.length).toBeGreaterThan(0);
  return jsonResponse({
    data: references.filter((reference) => ids.includes(reference.id)),
  });
}

it("counts the suggestions in the title and opens the stored run without turning them into work or loading names while closed", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /brief": () =>
      jsonResponse({
        ...ranked,
        items: [
          {
            ...ranked.items[0],
            finding: "Buyer asked to revisit rollout in November.",
          },
        ],
      }),
    "GET /records/references": (_body, query) => {
      expect(query.getAll("id")).toEqual(["d-1"]);
      return referenceAnswer(query, [
        { id: "d-1", name: "Acme rollout", archived: false },
      ]);
    },
    "GET /deals/d-1": () => jsonResponse({ id: "d-1", name: "Acme rollout" }),
  });
  const { container } = render(<BriefSuggestions />);
  const opener = await findOpener();
  expect(
    screen.getByRole("heading", { level: 2, name: "1 deal suggestion" }),
  ).toBeTruthy();
  expect(opener.getAttribute("aria-expanded")).toBe("false");
  expect(calls.some((call) => call.path.startsWith("/deals"))).toBe(false);
  expect(calls.some((call) => call.path === "/records/references")).toBe(false);
  await user.click(opener);
  expect(
    (await screen.findByRole("link", { name: "Acme rollout" })).getAttribute(
      "href",
    ),
  ).toBe("/#/deals/d-1");
  expect(
    screen
      .getByRole("button", { name: en["brief.suggestions.hide"] })
      .getAttribute("aria-expanded"),
  ).toBe("true");
  expect(screen.getByText(/Buyer asked to revisit rollout/)).toBeTruthy();
  expect(container.textContent).not.toMatch(/0\.74|winnability|Ranked/);
  expect(container.textContent).not.toContain(en["brief.act"]);
  expect(container.textContent).not.toContain(
    en["worklist.disposition.verb.handled"],
  );
  expect(calls.filter((call) => call.method !== "GET")).toHaveLength(0);
});

it.each([
  null,
  { ...ranked, items: [] },
  {
    ...ranked,
    annotated_at: null,
    items: [{ ...ranked.items[0], finding: null }],
  },
  {
    ...ranked,
    annotated_at: "2026-10-26T01:10:00Z",
    items: [{ ...ranked.items[0], finding: "  \n\t " }],
  },
])(
  "draws nothing for an absent or empty run, or one with no finding to read",
  async (run) => {
    stubApi({
      "GET /brief": () =>
        run ? jsonResponse(run) : new Response(null, { status: 204 }),
    });
    const { container, client } = render(<BriefSuggestions />);
    // The read has settled as a success before the absence means anything.
    await waitFor(() =>
      expect(client.getQueryState(briefKey)?.status).toBe("success"),
    );
    expect(container.textContent).toBe("");
  },
);

it("keeps a failed read distinct from an empty run", async () => {
  stubApi({ "GET /brief": () => jsonResponse({ title: "Unavailable" }, 503) });
  render(<BriefSuggestions />);
  await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
  expect(
    screen.getByRole("heading", { name: en["brief.suggestions.title"] }),
  ).toBeTruthy();
});

it("never displays stored findings for a deal the current read refuses", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "GET /brief": () =>
      jsonResponse({
        ...ranked,
        items: [{ ...ranked.items[0], finding: "Hidden buyer context" }],
      }),
    "GET /records/references": (_body, query) => {
      expect(query.getAll("id")).toEqual(["d-1"]);
      return referenceAnswer(query, []);
    },
    "GET /deals/d-1": () => jsonResponse({}, 404),
  });
  const { container } = render(<BriefSuggestions />);
  await user.click(await findOpener());
  await waitFor(() =>
    expect(calls.some((call) => call.path === "/records/references")).toBe(
      true,
    ),
  );
  expect(container.textContent).not.toContain("Hidden buyer context");
  expect(container.textContent).not.toContain("d-1");
  expect(screen.queryByRole("link")).toBeNull();
});

it("offers retry for a failed name read and restores the deal only after success", async () => {
  const user = userEvent.setup();
  let fails = true;
  stubApi({
    "GET /brief": () =>
      jsonResponse({
        ...ranked,
        items: [
          { ...ranked.items[0], finding: "Buyer requested a rollout plan." },
        ],
      }),
    "GET /records/references": (_body, query) => {
      expect(query.get("kind")).toBe("deal");
      expect(query.getAll("id")).toEqual(["d-1"]);
      return fails
        ? jsonResponse({}, 503)
        : referenceAnswer(query, [
            { id: "d-1", name: "Acme rollout", archived: false },
          ]);
    },
    "GET /deals/d-1": () =>
      fails
        ? jsonResponse({}, 503)
        : jsonResponse({ id: "d-1", name: "Acme rollout" }),
  });
  render(<BriefSuggestions />);
  await user.click(await findOpener());
  expect(await screen.findByText(en["state.failed"])).toBeTruthy();
  expect(screen.queryByText(/Buyer requested/)).toBeNull();
  fails = false;
  await user.click(screen.getByRole("button", { name: en["state.retry"] }));
  expect(
    await screen.findByRole("link", { name: "Acme rollout" }),
  ).toBeTruthy();
  expect(screen.getByText(/Buyer requested/)).toBeTruthy();
  expect(screen.queryByText(en["state.failed"])).toBeNull();
});

// The overnight pass writes `annotated_at` on the run whether or not it found
// anything; `finding` is per deal. Those two facts are three different states,
// and only one of them is a suggestion with something to read.
const DEALS = {
  "GET /records/references": (_body: unknown, query: URLSearchParams) =>
    referenceAnswer(query, [
      { id: "d-0", name: "Initech pilot", archived: false },
      { id: "d-1", name: "Acme rollout", archived: false },
      { id: "d-2", name: "Globex renewal", archived: false },
    ]),
  "GET /deals/d-0": () => jsonResponse({ id: "d-0", name: "Initech pilot" }),
  "GET /deals/d-1": () => jsonResponse({ id: "d-1", name: "Acme rollout" }),
  "GET /deals/d-2": () => jsonResponse({ id: "d-2", name: "Globex renewal" }),
};
// The panel shows only beside a finding, so each run leads with one.
const LEAD = {
  ...ranked.items[0],
  id: "i-0",
  deal_id: "d-0",
  rank: 0,
  finding: "Buyer asked for a pilot plan.",
};
const twoDeals = (overrides: Readonly<Record<string, unknown>>) => ({
  ...ranked,
  narrative: null,
  items: [
    LEAD,
    { ...ranked.items[0], id: "i-1", deal_id: "d-1", rank: 1, finding: null },
    { ...ranked.items[0], id: "i-2", deal_id: "d-2", rank: 2, finding: null },
  ],
  ...overrides,
});

it("says no assessment was written yet for the other deals when no pass annotated the run, and draws them as no recommendation", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /brief": () => jsonResponse(twoDeals({ annotated_at: null })),
    ...DEALS,
  });
  render(<BriefSuggestions />);
  await user.click(await findOpener());
  expect(
    await screen.findByText(en["brief.suggestions.notAnnotated"]),
  ).toBeTruthy();
  expect(screen.queryByText(en["brief.suggestions.noAssessment"])).toBeNull();
  // Both ranked deals stay reachable while the annotation is pending.
  expect(
    await screen.findByRole("link", { name: "Acme rollout" }),
  ).toBeTruthy();
  expect(screen.getByRole("link", { name: "Globex renewal" })).toBeTruthy();
  // Only the deal with a finding is drawn as a recommendation.
  expect(screen.getAllByRole("heading", { level: 3 })).toHaveLength(1);
  expect(
    screen.getAllByText(new RegExp(`^${en["worklist.verdict.believes"]}`)),
  ).toHaveLength(1);
});

it("says the pass left no readable assessment when it ran and wrote no finding", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /brief": () =>
      jsonResponse(twoDeals({ annotated_at: "2026-10-26T01:10:00Z" })),
    ...DEALS,
  });
  render(<BriefSuggestions />);
  await user.click(await findOpener());
  expect(
    await screen.findByText(en["brief.suggestions.noAssessment"]),
  ).toBeTruthy();
  expect(screen.queryByText(en["brief.suggestions.notAnnotated"])).toBeNull();
  expect(
    await screen.findByRole("link", { name: "Globex renewal" }),
  ).toBeTruthy();
  expect(screen.getAllByRole("heading", { level: 3 })).toHaveLength(1);
});

it("shows a real finding as a suggestion and lists the deal the pass said nothing about under the quiet line", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /brief": () =>
      jsonResponse(
        twoDeals({
          annotated_at: "2026-10-26T01:10:00Z",
          items: [
            {
              ...ranked.items[0],
              id: "i-1",
              deal_id: "d-1",
              rank: 1,
              finding: "Buyer asked for the security review before signing.",
            },
            {
              ...ranked.items[0],
              id: "i-2",
              deal_id: "d-2",
              rank: 2,
              finding: null,
            },
          ],
        }),
      ),
    ...DEALS,
  });
  render(<BriefSuggestions />);
  await user.click(await findOpener());
  const heading = await screen.findByRole("heading", { level: 3 });
  expect(heading.textContent).toBe("Acme rollout");
  expect(screen.getByText(/security review before signing/)).toBeTruthy();
  expect(screen.getByText(en["brief.suggestions.noAssessment"])).toBeTruthy();
  expect(
    await screen.findByRole("link", { name: "Globex renewal" }),
  ).toBeTruthy();
  expect(screen.queryAllByRole("heading", { level: 3 })).toHaveLength(1);
});

it("drops a deal the reader may no longer open from the quiet list as well", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /brief": () => jsonResponse(twoDeals({ annotated_at: null })),
    "GET /records/references": (_body, query) =>
      referenceAnswer(query, [
        { id: "d-0", name: "Initech pilot", archived: false },
        { id: "d-2", name: "Globex renewal", archived: false },
      ]),
    "GET /deals/d-0": DEALS["GET /deals/d-0"],
    "GET /deals/d-1": () => jsonResponse({}, 404),
    "GET /deals/d-2": DEALS["GET /deals/d-2"],
  });
  const { container } = render(<BriefSuggestions />);
  await user.click(await findOpener());
  expect(
    await screen.findByRole("link", { name: "Globex renewal" }),
  ).toBeTruthy();
  await waitFor(() => expect(screen.getAllByRole("link")).toHaveLength(2));
  expect(container.textContent).not.toContain("d-1");
});

// A finding of only whitespace is no assessment. The annotation contract does
// not refuse one. It must not become a heading with an empty line under it.
it.each(["", "   \n\t "])(
  "treats a blank finding %j as no assessment",
  async (blank) => {
    const user = userEvent.setup();
    stubApi({
      "GET /brief": () =>
        jsonResponse(
          twoDeals({
            annotated_at: "2026-10-26T01:10:00Z",
            items: [
              LEAD,
              {
                ...ranked.items[0],
                id: "i-1",
                deal_id: "d-1",
                rank: 1,
                finding: blank,
              },
            ],
          }),
        ),
      ...DEALS,
    });
    render(<BriefSuggestions />);
    await user.click(await findOpener());
    expect(
      await screen.findByText(en["brief.suggestions.noAssessment"]),
    ).toBeTruthy();
    expect(
      await screen.findByRole("link", { name: "Acme rollout" }),
    ).toBeTruthy();
    expect(screen.getAllByRole("heading", { level: 3 })).toHaveLength(1);
  },
);

// The line names "these deals". When the reader may open none of them, there
// is no list for it to describe, and it must not stand over an empty one.
it("draws no quiet line when every deal under it is one the reader may no longer open", async () => {
  const user = userEvent.setup();
  const referencedIDs: string[] = [];
  const calls = stubApi({
    "GET /brief": () => jsonResponse(twoDeals({ annotated_at: null })),
    "GET /records/references": (_body, query) => {
      referencedIDs.push(...query.getAll("id"));
      return referenceAnswer(query, []);
    },
    "GET /deals/d-0": () => jsonResponse({}, 404),
    "GET /deals/d-1": () => jsonResponse({}, 404),
    "GET /deals/d-2": () => jsonResponse({}, 404),
  });
  const { container } = render(<BriefSuggestions />);
  await user.click(await findOpener());
  await waitFor(() =>
    expect([...referencedIDs].sort(stable)).toEqual(["d-0", "d-1", "d-2"]),
  );
  expect(calls.some((call) => call.path === "/records/references")).toBe(true);
  await waitFor(() =>
    expect(screen.queryByText(en["brief.suggestions.notAnnotated"])).toBeNull(),
  );
  expect(container.querySelector("li")).toBeNull();
  expect(screen.queryByRole("link")).toBeNull();
});

it("lists the findingless deals in rank order under their caption", async () => {
  const user = userEvent.setup();
  stubApi({
    "GET /brief": () => jsonResponse(twoDeals({ annotated_at: null })),
    ...DEALS,
  });
  render(<BriefSuggestions />);
  await user.click(await findOpener());
  const list = await screen.findByRole("list", {
    name: en["brief.suggestions.notAnnotated"],
  });
  await waitFor(() =>
    expect(
      Array.from(list.querySelectorAll("a")).map((a) => a.textContent),
    ).toEqual(["Acme rollout", "Globex renewal"]),
  );
});
