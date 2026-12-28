/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CACHE_ANSWER_GRACE_MS } from "../../api/client";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { DossierPanel } from "./companydossier";

// The dossier's whole claim is that every sentence can be checked. So the tests
// are about what it refuses to render: a section it cannot name, a payload it
// cannot parse, and staleness it would rather hide.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Dossier = components["schemas"]["CompanyDossier"];

// A COMPLETE CompanyDossier, not a cast one — a fixture asserted into the
// contract type can drop a required field and still compile.
const DESCRIBED: Dossier = {
  company_id: "o-1",
  generated_at: "2026-08-08T09:00:00Z",
  generated_by: "deterministic",
  sections: [
    {
      kind: "summary",
      sentences: [
        {
          text: "What they offer: load-shifting software.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "p-1" }],
        },
      ],
    },
    {
      kind: "markets",
      sentences: [
        {
          text: "Ideal customer: energy-intensive manufacturers.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "p-2" }],
        },
      ],
    },
  ],
};

const CITED: Dossier = {
  ...DESCRIBED,
  sections: [
    {
      kind: "summary",
      sentences: [
        {
          text: "Open deals: 1.",
          nature: "fact",
          evidence: [
            { entity_type: "profile_field", entity_id: "p-1" },
            { entity_type: "deal", entity_id: "d-1" },
            {
              entity_type: "activity",
              entity_id: "a-1",
              email_summary: {
                activity_id: "a-1",
                subject: "Depot plan",
                preview: "Could you send the plan?",
                occurred_at: "2026-08-04T09:05:00Z",
                occurred_precision: "instant",
                direction: "inbound",
                counterparty: "Anna Example",
                attachment_count: 0,
                move: "needs_reply",
                display_status: "team",
                version: 1,
              },
            },
          ],
        },
      ],
    },
  ],
};

function serving(body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
    ),
  );
}

it("claims no model in its head before the writer is known", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise<Response>(() => undefined)),
  );
  show();
  expect(
    (await screen.findByText(en["co.dossier.title"])).closest(".panel-ai"),
  ).toBeNull();
  cleanup();
  serving({ ...DESCRIBED, generated_by: "model" });
  show();
  await screen.findByText("What they offer: load-shifting software.");
  expect(
    screen.getByText(en["co.dossier.title"]).closest(".panel-ai"),
  ).not.toBeNull();
});

function show() {
  const opens = {
    onOpenReceipt: vi.fn(),
    onOpenRecord: vi.fn(),
    onOpenEmail: vi.fn(),
  };
  const shown = render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <DossierPanel
          companyId="o-1"
          nameOf={(_, id) => (id === "d-1" ? "Fleet renewal 2027" : undefined)}
          {...opens}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...shown, ...opens };
}

describe("what this company is", () => {
  it("reads as prose, without a heading over every few sentences", async () => {
    serving(DESCRIBED);
    show();

    expect(
      await screen.findByText(/What they offer: load-shifting software/),
    ).toBeTruthy();
    // The card has ONE heading — its own. The sections still order the prose;
    // they no longer announce themselves, because a label over three sentences
    // about one company turned a reading into a form.
    expect(screen.queryByRole("heading", { level: 3 })).toBeNull();
    expect(screen.queryByText("In short")).toBeNull();
  });

  it("renders every sentence it was given, and invents none", async () => {
    // The server omits a section whose sentences all fell out of the grounding
    // filter, so the panel is handed only populated ones. This pins that the
    // panel renders exactly those — prose it composed for a kind with nothing
    // under it would read as a finding of nothing.
    serving(DESCRIBED);
    show();

    await screen.findByText(/What they offer: load-shifting software/);
    // The last row is a receipt for the lines over it rather than a claim.
    expect(
      screen.getAllByRole("listitem").map((item) => item.textContent?.trim()),
    ).toEqual([
      "What they offer: load-shifting software.",
      "Ideal customer: energy-intensive manufacturers.",
      "2 profile fields",
    ]);
  });

  it("sets facts put together from the records as plain text, with no speaker", async () => {
    serving(DESCRIBED);
    const { container } = show();

    await screen.findByText(/What they offer: load-shifting software/);
    expect(screen.getByText(en["co.brief.by.deterministic"])).toBeTruthy();
    expect(container.querySelector(".voice")).toBeNull();
    expect(screen.queryByRole("note")).toBeNull();
  });

  it("opens every source under those facts, a record by the page's own name for it", async () => {
    serving(CITED);
    const { onOpenReceipt, onOpenRecord, onOpenEmail } = show();

    fireEvent.click(
      await screen.findByRole("button", {
        name: en["co.brief.cite.profile_field"],
      }),
    );
    expect(onOpenReceipt).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole("button", { name: "Fleet renewal 2027" }));
    expect(onOpenRecord).toHaveBeenCalledWith("deal", "d-1");
    fireEvent.click(screen.getByRole("button", { name: /Depot plan/ }));
    expect(onOpenEmail).toHaveBeenCalledWith("a-1");
  });

  it("sets a model's own words in the voice, its first claim leading", async () => {
    serving({ ...DESCRIBED, generated_by: "model" });
    const { container } = show();

    const lead = await screen.findByText(
      /What they offer: load-shifting software/,
    );
    expect(lead.closest(".co-brief-lead .voice")).not.toBeNull();
    expect(container.querySelectorAll(".voice")).toHaveLength(2);
    expect(screen.getByRole("note").textContent).toContain(
      en["voiceKind.summary"],
    );
  });

  it("says a dossier is stale beside the content, never instead of it", async () => {
    serving({ ...DESCRIBED, needs_refresh: true });
    show();

    expect(await screen.findByText(en["co.dossier.stale"])).toBeTruthy();
    // A stale dossier is more useful than none, so the content stays.
    expect(
      screen.getByText(/What they offer: load-shifting software/),
    ).toBeTruthy();
  });

  it("says nothing under the head for a company nobody has described, and is not the unreadable case", async () => {
    serving({ ...DESCRIBED, sections: [] });
    const { container } = show();

    expect(await screen.findByText(en["co.dossier.title"])).toBeTruthy();
    await waitFor(() =>
      expect(container.querySelector(".co-brief-body")).toBeNull(),
    );
    expect(screen.queryByText(en["co.dossier.unavailable"])).toBeNull();
  });

  it("reports a payload it cannot parse as exactly that", async () => {
    // A schema skew. Rendering it as "nothing recorded" would send the reader
    // off to gather facts that are already there.
    serving({ company_id: "o-1" });
    show();

    expect(
      await screen.findByText(/Overview could not be loaded/),
    ).toBeTruthy();
    expect(screen.queryByText(/Nothing recorded/)).toBeNull();
  });
});

// A stored dossier answers in well under a second. A missing one is written on
// the request, and the panel tells the reader which wait this is.
describe("the wait for the dossier", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("loads, and says it is writing only once the wait outlasts a stored answer", () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      "fetch",
      vi.fn(() => new Promise<Response>(() => {})),
    );
    show();
    expect(screen.getByText(en["state.loading"])).toBeTruthy();
    expect(screen.queryByText(en["co.dossier.writing"])).toBeNull();
    act(() => {
      vi.advanceTimersByTime(CACHE_ANSWER_GRACE_MS);
    });
    expect(screen.getByText(en["co.dossier.writing"])).toBeTruthy();
  });

  it("stamps a stored dossier with its age and a new one as just written", async () => {
    serving({ ...DESCRIBED, served_from: "cache" });
    show();
    expect(await screen.findByText(/as of /)).toBeTruthy();
    expect(screen.queryByText(en["co.assembly.writtenNow"])).toBeNull();
    cleanup();
    serving({ ...DESCRIBED, served_from: "generated" });
    show();
    expect(await screen.findByText(en["co.assembly.writtenNow"])).toBeTruthy();
    expect(screen.queryByText(/as of /)).toBeNull();
  });
});
