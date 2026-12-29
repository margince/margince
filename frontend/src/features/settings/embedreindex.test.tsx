/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { healthScope } from "../../lib/healthscope";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { EmbedReindexCard } from "./embedreindex";
import {
  embedReindexIdentitiesKey,
  embedReindexStatusKey,
} from "./embedreindex.queries";

type Handler = (body: unknown) => Response | Promise<Response>;

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const STATUS_NEEDED = {
  configured_identity: "anthropic/voyage-3@1024",
  populated_identity: "anthropic/voyage-2@1024",
  status: "idle",
  updated_at: "2026-07-21T12:00:00Z",
  reindex_needed: true,
  entities_pending: 42,
  per_workspace: [
    {
      entities_pending: 42,
    },
  ],
};

const STATUS_IDLE = {
  ...STATUS_NEEDED,
  populated_identity: "anthropic/voyage-3@1024",
  reindex_needed: false,
  entities_pending: 0,
  per_workspace: [
    {
      entities_pending: 0,
    },
  ],
};

// A marker stuck at reembedding for well over a day — the F2 stuck-job
// scenario: a drift-cancelled or retry-discarded job left no live worker
// behind it, and the SPA is the only way an operator can even notice.
const STATUS_STUCK_REEMBEDDING = {
  ...STATUS_NEEDED,
  status: "reembedding",
  updated_at: "2026-07-20T00:00:00Z",
};

const PREVIEW = {
  entities_pending: 42,
  estimated_ai_tokens: 12_000,
  estimated_cost_minor: 350,
  estimate_quality: "heuristic",
  currency: "USD",
  computed_at: "2026-07-22T00:00:00Z",
  utilization_impact: "degraded",
};

// The card gates its status QUERY on read and its rebuild actions on update —
// two grants, because a viewer may be entitled to see the state without being
// entitled to change it.
const REINDEX_OPERATOR: GrantSpec = { embedding_reindex: ["read", "update"] };

function mount(
  allow: GrantSpec,
  routes: Record<string, Handler>,
  requests: { method: string; url: string; body: unknown }[] = [],
  embedLaneBound = true,
) {
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test",
      );
      const method = request?.method ?? init?.method ?? "GET";
      let body: unknown = null;
      const rawBody = request
        ? await request.clone().text()
        : String(init?.body ?? "");
      if (rawBody) {
        try {
          body = JSON.parse(rawBody);
        } catch {
          body = null;
        }
      }
      const path = url.pathname.replace(/^\/v1/, "");
      requests.push({ method, url: path, body });
      if (path.endsWith("/me")) {
        return json(
          meFixture({
            allow,
            settingsAvailability: { embedding_reindex: embedLaneBound },
          }),
        );
      }
      const key = `${method} ${path}`;
      const handler = routes[key];
      return handler ? handler(body) : json({ detail: "unhandled" }, 404);
    },
  );
  vi.stubGlobal("fetch", fetchMock);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <EmbedReindexCard />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { fetchMock, requests, client };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("shows the estimate + utilization disclosure and disables confirm until the estimate loads", async () => {
  const user = userEvent.setup();
  let resolvePreview: (value: Response) => void = () => {};
  const previewPromise = new Promise<Response>((resolve) => {
    resolvePreview = resolve;
  });
  mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
    "GET /embeddings/reindex/preview": () => previewPromise,
  });

  await user.click(
    await screen.findByText(englishCopy["embedreindex.reviewCta"]),
  );

  const confirmButton = await screen.findByRole("button", {
    name: englishCopy["embedreindex.confirmCta"],
  });
  expect(confirmButton).toBeDisabled();

  resolvePreview(json(PREVIEW));

  await waitFor(() => expect(confirmButton).toBeEnabled());
  expect(screen.getByText(/12,000/)).toBeTruthy();
  expect(screen.getByText(/\$3\.50|US\$3\.50/)).toBeTruthy();
  expect(screen.getByText(/heuristic/i)).toBeTruthy();
  // The utilization disclosure (AIRT-PARAM-9..11 band).
  expect(screen.getByText(/would enter economy mode|degraded/i)).toBeTruthy();
});

it("states a failed estimate as the dialog's own refusal rather than as red text", async () => {
  const user = userEvent.setup();
  mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
    "GET /embeddings/reindex/preview": () =>
      json(
        {
          title: "Service Unavailable",
          detail:
            "this installation's schema changed while the connection serving this request was holding a plan made against the old one. Nothing in the request is wrong and nothing was written; send it again — the plan is rebuilt on the next attempt.",
          status: 503,
          code: "schema_changed",
        },
        503,
      ),
  });

  await user.click(
    await screen.findByText(englishCopy["embedreindex.reviewCta"]),
  );

  // The server's own sentence, and it is what the dialog says ABOUT ITSELF —
  // the reason Confirm is refused — so it is spoken as an alert rather than
  // carried in a colour a reader may not perceive.
  const refusal = await screen.findByText(
    /schema changed while the connection/,
  );
  expect(refusal.closest('[role="alert"]')).not.toBeNull();
  expect(
    await screen.findByRole("button", {
      name: englishCopy["embedreindex.confirmCta"],
    }),
  ).toBeDisabled();
});

it.each([
  ["normal", "embedreindex.impact.normal", "badge"],
  ["degraded", "embedreindex.impact.degraded", "badge badge-warning"],
  ["queued", "embedreindex.impact.queued", "badge badge-danger"],
] as const)(
  "colours the %s budget band the reindex would land in",
  async (impact, label, tone) => {
    const user = userEvent.setup();
    mount(REINDEX_OPERATOR, {
      "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
      "GET /embeddings/reindex/preview": () =>
        json({ ...PREVIEW, utilization_impact: impact }),
    });
    await user.click(
      await screen.findByText(englishCopy["embedreindex.reviewCta"]),
    );
    const badge = (await screen.findByText(englishCopy[label])).closest(
      ".badge",
    );
    expect(badge?.className).toBe(tone);
  },
);

it("posts previewed_identity from the status read and force:false on a plain confirm", async () => {
  const user = userEvent.setup();
  const { requests, client } = mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
    "GET /embeddings/reindex/preview": () => json(PREVIEW),
    "POST /embeddings/reindex": () =>
      json({ ...STATUS_NEEDED, status: "reembedding" }, 202),
  });

  await user.click(
    await screen.findByText(englishCopy["embedreindex.reviewCta"]),
  );
  const confirmButton = await screen.findByRole("button", {
    name: englishCopy["embedreindex.confirmCta"],
  });
  await waitFor(() => expect(confirmButton).toBeEnabled());
  await user.click(confirmButton);

  await waitFor(() =>
    expect(
      requests.some(
        (r) => r.method === "POST" && r.url === "/embeddings/reindex",
      ),
    ).toBe(true),
  );
  const post = requests.find((r) => r.url === "/embeddings/reindex");
  expect(post?.body).toEqual({
    previewed_identity: "anthropic/voyage-3@1024",
    force: false,
  });
  // The dialog closes and the card now reflects the reembedding status.
  expect(await screen.findByText("Reindexing…")).toBeTruthy();
  // The shell banner reads its own key, so the confirm seeds it too: an open
  // banner follows the confirm without a reload.
  expect(
    client.getQueryData(
      embedReindexIdentitiesKey(
        healthScope(meFixture({ allow: REINDEX_OPERATOR })),
      ),
    ),
  ).toEqual({
    configured_identity: STATUS_NEEDED.configured_identity,
    populated_identity: STATUS_NEEDED.populated_identity,
  });
});

it("Rebuild index stays available even when no reindex is needed, and posts force:true", async () => {
  const user = userEvent.setup();
  const { requests } = mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () => json(STATUS_IDLE),
    "GET /embeddings/reindex/preview": () => json(PREVIEW),
    "POST /embeddings/reindex": () => json({ ...STATUS_IDLE }, 202),
  });

  expect(
    await screen.findByText(englishCopy["embedreindex.rebuildCta"]),
  ).toBeTruthy();
  // The naming of the row the button answers, not only the button: an action
  // row is a label, a help line and a verb, and a verb standing in the list
  // without the two says nothing about what it will do.
  expect(
    screen.getByText(englishCopy["embedreindex.rebuildLabel"]),
  ).toBeTruthy();
  // The "Review and reindex" trigger only appears when a reindex is actually
  // needed — Rebuild is the always-available affordance instead. Its whole ROW
  // goes with it: a naming line left behind would offer an action nothing can
  // start.
  expect(screen.queryByText(englishCopy["embedreindex.reviewCta"])).toBeNull();
  expect(
    screen.queryByText(englishCopy["embedreindex.reindexLabel"]),
  ).toBeNull();

  await user.click(screen.getByText(englishCopy["embedreindex.rebuildCta"]));
  const confirmButton = await screen.findByRole("button", {
    name: "Rebuild now",
  });
  await waitFor(() => expect(confirmButton).toBeEnabled());
  expect(screen.getByText(/12,000/)).toBeTruthy();
  await user.click(confirmButton);

  await waitFor(() =>
    expect(
      requests.some(
        (r) => r.method === "POST" && r.url === "/embeddings/reindex",
      ),
    ).toBe(true),
  );
  const post = requests.find((r) => r.url === "/embeddings/reindex");
  expect(post?.body).toEqual({
    previewed_identity: "anthropic/voyage-3@1024",
    force: true,
  });
});

it("F2: a stuck reembedding marker shows the age of the last progress and keeps Rebuild enabled", () => {
  // A drift-cancelled/retry-discarded job can leave the marker stuck at
  // reembedding with no live worker behind it — the SPA must still let an
  // operator judge "stuck" and re-kick it, not just show a spinner forever.
  // Fake timers + a pre-seeded cache (inbox.test.tsx's own AC-7 idiom):
  // Date.now() must be pinned for a deterministic duration, and seeding the
  // cache directly means no async fetch race to unwind under fake timers.
  vi.useFakeTimers();
  vi.setSystemTime(new Date("2026-07-22T00:00:00Z"));
  try {
    const client = new QueryClient({
      defaultOptions: {
        queries: { retry: false, staleTime: Number.POSITIVE_INFINITY },
      },
    });
    client.setQueryData(["me"], meFixture({ allow: REINDEX_OPERATOR }));
    client.setQueryData(
      embedReindexStatusKey(
        healthScope(meFixture({ allow: REINDEX_OPERATOR })),
      ),
      STATUS_STUCK_REEMBEDDING,
    );
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => json({ detail: "unused in this test" }, 404)),
    );

    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <EmbedReindexCard />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByText("Reindexing…")).toBeTruthy();
    // updated_at is 2026-07-20T00:00:00Z, system time is 2026-07-22T00:00:00Z
    // — the run last reported progress 2 days ago, formatDuration's
    // absolute-day rendering. A running pass refreshes that stamp as it
    // embeds, so two days of it is a run nothing is working, which is exactly
    // the judgment the Rebuild action below is for.
    expect(screen.getByText("Last progress 2d ago")).toBeTruthy();

    // The Rebuild action stays enabled (not disabled) while reembedding —
    // that's the re-kick affordance (force:true), not blocked by isRunning.
    const rebuildButton = screen.getByRole("button", {
      name: englishCopy["embedreindex.rebuildCta"],
    });
    expect(rebuildButton).toBeEnabled();
  } finally {
    vi.useRealTimers();
  }
});

// read and update are separate grants: the card gates its status QUERY on the
// read and its rebuild actions on the update, so a read↔update swap must fail.
it("renders the status but no rebuild actions on the read grant alone", async () => {
  mount(
    { embedding_reindex: ["read"] },
    {
      "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
      "GET /embeddings/reindex/preview": () => json(PREVIEW),
    },
  );
  // Positively, and on the STATUS rather than on the card's own heading: the
  // heading and sub render for a withheld card too, so only a rendered status
  // proves the read grant admitted the query. Asserting the absence of the write
  // controls alone would pass just as well on the withheld card — which is what
  // a broken READ binding produces, and is exactly the case this test exists to
  // distinguish.
  expect(
    await screen.findByText(englishCopy["embedreindex.statusNeeded"]),
  ).toBeTruthy();
  // The status row keeps its own naming, so the reading is still labelled for a
  // seat that may only read it.
  expect(
    screen.getByText(englishCopy["embedreindex.statusLabel"]),
  ).toBeTruthy();
  expect(screen.queryByText(englishCopy["embedreindex.reviewCta"])).toBeNull();
  expect(screen.queryByRole("button", { name: /Rebuild/ })).toBeNull();
  // Both ACTION rows go whole. A naming line whose control the update grant
  // withheld would describe a rebuild this reader cannot start, which reads as a
  // broken card rather than as a boundary.
  expect(
    screen.queryByText(englishCopy["embedreindex.reindexLabel"]),
  ).toBeNull();
  expect(
    screen.queryByText(englishCopy["embedreindex.rebuildLabel"]),
  ).toBeNull();
});

// Withheld, not absent: the card shares the maintenance page with sections a
// non-ops seat does read, and beside a job-health card that explains its own
// emptiness. A card that vanished would read as "the index is fine".
it("says the search index is withheld, and asks the server for nothing", async () => {
  const { requests } = mount(
    {},
    {
      "GET /embeddings/reindex/status": () => json(STATUS_NEEDED),
    },
  );

  // A rep holds no grant on embedding_reindex at all (migration 0115).
  expect(
    await screen.findByText(
      /only an administrator or operations user can see the search index/i,
    ),
  ).toBeTruthy();
  expect(screen.getByText(englishCopy["embedreindex.title"])).toBeTruthy();
  // No status and no actions — and the half of the old behaviour worth keeping:
  // the denial is already known, so the status query never fires rather than
  // turning it into an "unavailable" the reader cannot act on.
  expect(
    screen.queryByText(englishCopy["embedreindex.statusNeeded"]),
  ).toBeNull();
  expect(
    screen.queryByText(englishCopy["embedreindex.statusLabel"]),
  ).toBeNull();
  expect(screen.queryByText(englishCopy["embedreindex.reviewCta"])).toBeNull();
  expect(screen.queryByText(englishCopy["embedreindex.rebuildCta"])).toBeNull();
  expect(
    screen.queryByText(englishCopy["embedreindex.rebuildLabel"]),
  ).toBeNull();
  expect(requests.some((r) => r.url === "/embeddings/reindex/status")).toBe(
    false,
  );
});

// Disabled, not absent: the grant is held and nothing refuses it, but no
// embeddings model is bound, so the card names what would make it live.
it("says no embeddings model is bound, links to AI settings, and asks for no status", async () => {
  const { requests } = mount(
    REINDEX_OPERATOR,
    { "GET /embeddings/reindex/status": () => json(STATUS_NEEDED) },
    [],
    false,
  );

  expect(
    await screen.findByText(/No embedding model is bound/),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("link", { name: englishCopy["embedreindex.unboundLink"] }),
  ).toHaveAttribute("href", "/#/settings/models/tiers");
  expect(
    screen.getByText(englishCopy["embedreindex.title"]),
  ).toBeInTheDocument();
  expect(
    screen.queryByText(englishCopy["embedreindex.statusLabel"]),
  ).toBeNull();
  expect(screen.queryByRole("button", { name: /Rebuild/ })).toBeNull();
  expect(requests.some((r) => r.url === "/embeddings/reindex/status")).toBe(
    false,
  );
});

// The permission is the first thing a reader is told: a seat that may not see
// the index learns nothing about how this installation is bound.
it("says the index is withheld rather than unbound when both hold", async () => {
  const { requests } = mount(
    {},
    { "GET /embeddings/reindex/status": () => json(STATUS_NEEDED) },
    [],
    false,
  );

  expect(
    await screen.findByText(
      /only an administrator or operations user can see the search index/i,
    ),
  ).toBeInTheDocument();
  expect(screen.queryByText(/No embedding model is bound/)).toBeNull();
  expect(requests.some((r) => r.url === "/embeddings/reindex/status")).toBe(
    false,
  );
});

// The last reindex can have run with one model while search uses another,
// with no record pending. The badge then needs its cause beside it, and the
// count says nothing worth reading.
it("names both models when the last reindex ran with another one, and drops a zero count", async () => {
  mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () =>
      json({ ...STATUS_NEEDED, entities_pending: 0 }),
  });
  expect(
    await screen.findByText(englishCopy["embedreindex.statusNeeded"]),
  ).toBeTruthy();
  expect(
    screen.getByText(
      "The last reindex ran with anthropic/voyage-2@1024. Search now uses anthropic/voyage-3@1024.",
    ),
  ).toBeTruthy();
  expect(screen.queryByText("0 records pending")).toBeNull();
});

it("names no model when the index matches the configured one", async () => {
  mount(REINDEX_OPERATOR, {
    "GET /embeddings/reindex/status": () => json(STATUS_IDLE),
  });
  expect(
    await screen.findByText(englishCopy["embedreindex.statusLabel"]),
  ).toBeTruthy();
  await waitFor(() =>
    expect(screen.queryByText(/The last reindex ran with/)).toBeNull(),
  );
});
