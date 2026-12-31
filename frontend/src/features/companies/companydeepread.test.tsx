// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  company,
  jsonResponse,
  readFact,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { siteRead } from "./companyfacts.fixtures";
import { factsKey } from "./companyfacts.query";
import { FactsChapter } from "./companyfactspanel";

type SiteReadReport = components["schemas"]["SiteReadReport"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const neverRead = () => new Response(null, { status: 204 });

function mount({
  latest,
  post = () => jsonResponse({ read_id: "rd-2", status: "queued" }, 202),
  website = "https://brandt.example",
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
}: {
  latest: () => Response;
  post?: () => Response;
  website?: string | null;
  client?: QueryClient;
}) {
  const calls: string[] = [];
  stubFetch(async (url, method) => {
    const { pathname } = new URL(url);
    calls.push(`${method} ${pathname}`);
    if (method === "POST" && pathname.endsWith("/deep-read")) {
      return post();
    }
    if (pathname.endsWith("/site-reads/latest")) {
      return latest();
    }
    return jsonResponse({
      data: pathname.endsWith("/facts")
        ? [readFact({ field: "product", value: "Clamping systems" })]
        : [],
    });
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <FactsChapter company={{ ...company, website_url: website }} canEdit />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return {
    count: (suffix: string) =>
      calls.filter((call) => call.endsWith(suffix)).length,
  };
}

const reading = (over: Partial<SiteReadReport>) =>
  mount({ latest: () => jsonResponse(siteRead(over)) });

// The sentence runs through a link, so it is read off the chapter as a whole.
const answer = (key: keyof typeof en & `co.facts.${string}`) =>
  en[key]
    .replace("{domain}", "brandt.example")
    .replace("{date}", "17 Jul 2026");

const chapterSays = (words: string) =>
  waitFor(() =>
    expect(
      screen.getByRole("region", { name: en["co.chapter.facts"] }),
    ).toHaveTextContent(words),
  );

describe("how the last website read ended, in one sentence", () => {
  it.each<{
    name: string;
    over: Partial<SiteReadReport>;
    key: keyof typeof en & `co.facts.${string}`;
  }>([
    { name: "finished", over: {}, key: "co.facts.readFrom" },
    {
      name: "spent the pages it was given",
      over: { status: "partial", stopped_reason: "page_cap" },
      key: "co.facts.readFrom",
    },
    {
      name: "lost its AI budget",
      over: { status: "partial", stopped_reason: "budget" },
      key: "co.facts.readStopped",
    },
    { name: "failed", over: { status: "failed" }, key: "co.facts.readFailed" },
    { name: "waits", over: { status: "queued" }, key: "co.facts.readQueued" },
    { name: "runs", over: { status: "running" }, key: "co.facts.reading" },
  ])("a read that $name", async ({ over, key }) => {
    reading(over);
    await chapterSays(answer(key));
    expect(
      screen.getByRole("link", { name: /^brandt\.example/ }),
    ).toBeVisible();
  });

  it("says the site was never read, and offers the first read", async () => {
    mount({ latest: neverRead });
    await chapterSays(answer("co.facts.neverRead"));
    expect(
      screen.getByRole("button", { name: en["ob.gate.submit"] }),
    ).toBeInTheDocument();
  });

  it("says there is no website, and offers no read of one", async () => {
    mount({ latest: neverRead, website: null });
    await chapterSays(en["co.facts.noWebsite"]);
    expect(
      screen.queryByRole("button", { name: en["ob.gate.submit"] }),
    ).toBeNull();
  });

  it("takes an answer without a report's fields as no read known", async () => {
    mount({
      latest: () =>
        jsonResponse({
          data: [],
          page: { has_more: false, next_cursor: null },
        }),
    });
    await chapterSays(answer("co.facts.neverRead"));
    expect(screen.getByText("Clamping systems")).toBeInTheDocument();
  });

  it("says a failed lookup and asks again on request", async () => {
    const user = userEvent.setup();
    let broken = true;
    mount({
      latest: () =>
        broken
          ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
          : jsonResponse(siteRead()),
    });
    const retry = await screen.findByRole("button", {
      name: en["common.retry"],
    });
    broken = false;
    await user.click(retry);
    await chapterSays(answer("co.facts.readFrom"));
  });
});

describe("what that sentence leaves unsaid", () => {
  it("adds nothing under a clean finished read", async () => {
    reading({ pages: [], fact_count: 0 });
    await chapterSays(answer("co.facts.readFrom"));
    expect(
      screen.queryByText(
        en["deepread.pagesSoFar_other"].replace("{count}", "0"),
      ),
    ).toBeNull();
    expect(screen.queryByText(en["deepread.statusDone"])).toBeNull();
  });

  it.each([
    { stopped_reason: "page_cap", key: "deepread.statusPageCapped" },
    { stopped_reason: "byte_cap", key: "deepread.statusByteCapped" },
  ] as const)(
    "names the ceiling a read spent ($stopped_reason), not as a fault",
    async ({ stopped_reason, key }) => {
      reading({ status: "partial", stopped_reason });
      expect(await screen.findByText(en[key])).toBeInTheDocument();
      expect(
        screen.queryByText(new RegExp(en["deepread.statusPartial"])),
      ).toBeNull();
    },
  );

  it("warns when the AI budget stopped the read, as a later one may get further", async () => {
    reading({ status: "partial", stopped_reason: "budget" });
    expect(
      await screen.findByText(
        en["deepread.stoppedEarly"].replace(
          "{reason}",
          en["deepread.stopBudget"],
        ),
      ),
    ).toBeInTheDocument();
  });

  it.each([
    { reason: "budget", label: "deepread.statusBudgetWait" },
    { reason: "provider", label: "deepread.statusProviderWait" },
  ] as const)(
    "explains a $reason wait and when it resumes",
    async ({ reason, label }) => {
      reading({
        status: "deferred",
        deferral_reason: reason,
        next_attempt_at: "2026-08-01T00:00:00Z",
      });
      expect(await screen.findByText(en[label])).toBeInTheDocument();
      expect(
        screen.getByText(
          new RegExp(en["deepread.resumesAt"].replace("{when}.", "1 Aug 2026")),
        ),
      ).toBeInTheDocument();
    },
  );

  it("gives a failure its recorded cause in the reader's words", async () => {
    reading({ status: "failed", status_code: "internal" });
    expect(
      await screen.findByText(en["deepread.failure.internal"]),
    ).toBeInTheDocument();
  });

  it("links to where an AI is connected when none could read the pages", async () => {
    reading({ status: "failed", status_code: "ai_not_configured" });
    expect(
      await screen.findByRole("link", { name: en["connectAi.link"] }),
    ).toBeInTheDocument();
  });

  it("hands staged proposals over to the worklist", async () => {
    const user = userEvent.setup();
    reading({ proposal_ids: ["ap-1", "ap-2"] });
    expect(
      await screen.findByText(
        en["deepread.proposals_other"].replace("{count}", "2"),
      ),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: en["enrich.toInbox"] }),
    );
    expect(window.location.hash).toBe("#/worklist");
  });
});

describe("starting a read", () => {
  const start = async (post: () => Response) => {
    const user = userEvent.setup();
    const view = mount({ latest: neverRead, post });
    await user.click(
      await screen.findByRole("button", { name: en["ob.gate.submit"] }),
    );
    return view;
  };

  it("says the server's reason when it refuses", async () => {
    await start(() =>
      jsonResponse(
        { title: "Unprocessable", detail: "no website on file" },
        422,
      ),
    );
    expect(await screen.findByText("no website on file")).toBeInTheDocument();
  });

  it("says a server without a website reader has none", async () => {
    await start(() => jsonResponse({ title: "Not Implemented" }, 501));
    expect(
      await screen.findByText(en["deepread.unavailable"]),
    ).toBeInTheDocument();
  });

  it("sends a press on a queued read, which moves it up the queue", async () => {
    const user = userEvent.setup();
    const { count } = mount({
      latest: () =>
        jsonResponse(siteRead({ status: "queued", finished_at: null })),
    });
    await chapterSays(answer("co.facts.readQueued"));
    await user.click(
      screen.getByRole("button", { name: en["deepread.ctaAgain"] }),
    );
    await waitFor(() => expect(count("/companies/o-1/deep-read")).toBe(1));
  });

  it("follows the started read every 3 seconds and reads the facts again at its end", async () => {
    // Fake from the start: a poll armed on the real clock could not be advanced.
    vi.useFakeTimers();
    try {
      let report = siteRead();
      const { count } = mount({
        latest: () => jsonResponse(report),
        post: () => {
          report = siteRead({
            read_id: "rd-2",
            status: "running",
            pages: [
              { url: "https://brandt.example/", kind: "home" },
              { url: "https://brandt.example/team", kind: "team" },
            ],
            finished_at: null,
          });
          return jsonResponse({ read_id: "rd-2", status: "queued" }, 202);
        },
      });
      const settle = async (probe: () => unknown) => {
        for (let turn = 0; turn < 40 && !probe(); turn += 1) {
          await act(async () => {
            await vi.advanceTimersByTimeAsync(1);
          });
        }
        expect(probe()).toBeTruthy();
      };
      const again = () =>
        screen.queryByRole("button", { name: en["deepread.ctaAgain"] });
      await settle(again);
      fireEvent.click(again() as HTMLElement);
      await settle(() =>
        screen.queryByText(
          en["deepread.pagesSoFar_other"].replace("{count}", "2"),
        ),
      );
      // The verb waits while a read runs: a second press would start a rival.
      expect(again()).toHaveAttribute("aria-disabled", "true");
      const factReads = count("/companies/o-1/facts");

      report = siteRead({ read_id: "rd-2" });
      const polls = count("/site-reads/latest");
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3000);
      });
      expect(count("/site-reads/latest")).toBe(polls + 1);
      await settle(() => count("/companies/o-1/facts") > factReads);
      expect(again()).not.toHaveAttribute("aria-disabled", "true");
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("which reads an ended website read refreshes", () => {
  const FACTS = "/companies/o-1/facts";
  const LATEST = "/site-reads/latest";
  const reader = () =>
    new QueryClient({
      defaultOptions: { queries: { retry: false, staleTime: 30_000 } },
    });
  const quiet = (client: QueryClient) =>
    waitFor(() => expect(client.isFetching()).toBe(0));

  it("asks once when the read had ended before the page opened", async () => {
    const client = reader();
    const { count } = mount({ latest: () => jsonResponse(siteRead()), client });
    await chapterSays(answer("co.facts.readFrom"));
    await quiet(client);
    expect(count(LATEST)).toBe(1);
    expect(count(FACTS)).toBe(1);
  });

  it("asks again when a read ends while the page is open", async () => {
    const client = reader();
    let report = siteRead({ status: "running", finished_at: null });
    const { count } = mount({ latest: () => jsonResponse(report), client });
    await waitFor(() => expect(count(LATEST)).toBe(1));
    await quiet(client);
    expect(count(FACTS)).toBe(1);

    report = siteRead();
    await act(() =>
      client.refetchQueries({ queryKey: ["site-read-latest", "o-1"] }),
    );
    await chapterSays(answer("co.facts.readFrom"));
    await quiet(client);
    expect(count(FACTS)).toBe(2);
  });

  it("asks again when a read that failed is tried again and ends well", async () => {
    const client = reader();
    let report = siteRead({ status: "failed" });
    const { count } = mount({ latest: () => jsonResponse(report), client });
    await waitFor(() => expect(count(LATEST)).toBe(1));
    await quiet(client);
    const before = count(FACTS);

    report = siteRead({ finished_at: "2026-07-17T08:09:00Z" });
    await act(() =>
      client.refetchQueries({ queryKey: ["site-read-latest", "o-1"] }),
    );
    await chapterSays(answer("co.facts.readFrom"));
    await quiet(client);
    expect(count(FACTS)).toBe(before + 1);
  });

  const RECORD_READS = [
    ["company-profile-fields", "o-1"],
    ["company", "o-1"],
    ["company360", "o-1"],
    ["company-growth-fit", "o-1"],
    ["company-dossier", "o-1"],
  ];
  const holdRecordReads = (client: QueryClient, updatedAt?: number) => {
    for (const key of RECORD_READS) {
      client.setQueryData(key, { held: true }, { updatedAt });
    }
  };
  const staleReads = (client: QueryClient) =>
    RECORD_READS.filter((key) => client.getQueryState(key)?.isInvalidated);
  const BEFORE_THE_READ_ENDED = Date.parse("2026-07-17T08:01:00Z");
  const AFTER_THE_READ_ENDED = Date.parse("2026-07-17T09:00:00Z");

  it("refreshes the record's other reads when a read ends while the page is open", async () => {
    const client = reader();
    let report = siteRead({ status: "running", finished_at: null });
    mount({ latest: () => jsonResponse(report), client });
    holdRecordReads(client, AFTER_THE_READ_ENDED);
    await chapterSays(answer("co.facts.reading"));
    await quiet(client);
    expect(staleReads(client)).toEqual([]);

    report = siteRead();
    await act(() =>
      client.refetchQueries({ queryKey: ["site-read-latest", "o-1"] }),
    );
    await chapterSays(answer("co.facts.readFrom"));
    await waitFor(() => expect(staleReads(client)).toEqual(RECORD_READS));
  });

  it("leaves reads that are newer than the ended read alone", async () => {
    const client = reader();
    holdRecordReads(client, AFTER_THE_READ_ENDED);
    mount({ latest: () => jsonResponse(siteRead()), client });
    await chapterSays(answer("co.facts.readFrom"));
    await quiet(client);
    expect(staleReads(client)).toEqual([]);
  });

  it("refreshes reads that are older than a read that ended elsewhere", async () => {
    const client = reader();
    holdRecordReads(client, BEFORE_THE_READ_ENDED);
    mount({ latest: () => jsonResponse(siteRead()), client });
    await chapterSays(answer("co.facts.readFrom"));
    await waitFor(() => expect(staleReads(client)).toEqual(RECORD_READS));
  });

  it("asks again when a read ended elsewhere and older facts were on hand", async () => {
    const client = reader();
    client.setQueryData(
      factsKey("o-1"),
      [readFact({ field: "product", value: "Older clamps" })],
      { updatedAt: BEFORE_THE_READ_ENDED },
    );
    const { count } = mount({ latest: () => jsonResponse(siteRead()), client });
    expect(screen.getByText("Older clamps")).toBeInTheDocument();
    expect(await screen.findByText("Clamping systems")).toBeInTheDocument();
    await quiet(client);
    expect(count(FACTS)).toBe(1);
  });

  it("asks again when older facts were already being refreshed as the page opened", async () => {
    const client = reader();
    client.setQueryData(
      factsKey("o-1"),
      [readFact({ field: "product", value: "Older clamps" })],
      { updatedAt: BEFORE_THE_READ_ENDED },
    );
    void client.prefetchQuery({
      queryKey: factsKey("o-1"),
      staleTime: 0,
      queryFn: () => new Promise(() => {}),
    });
    const { count } = mount({ latest: () => jsonResponse(siteRead()), client });
    expect(await screen.findByText("Clamping systems")).toBeInTheDocument();
    await quiet(client);
    expect(count(FACTS)).toBe(1);
  });

  const MINUTE = 60_000;

  it("tells an older answer from a newer one when this browser's clock is an hour ahead", async () => {
    const client = reader();
    const serverNow = Date.now() - 60 * MINUTE;
    holdRecordReads(client, Date.now() - 15 * MINUTE);
    mount({
      latest: () => {
        const answered = jsonResponse(
          siteRead({
            finished_at: new Date(serverNow - 10 * MINUTE).toISOString(),
          }),
        );
        answered.headers.set("Date", new Date(serverNow).toUTCString());
        return answered;
      },
      client,
    });
    await waitFor(() => expect(staleReads(client)).toEqual(RECORD_READS));
  });

  const neverAnswered = (client: QueryClient) =>
    void client.prefetchQuery({
      queryKey: factsKey("o-1"),
      queryFn: () => new Promise(() => {}),
    });

  it("asks again when the first request left as the read was ending", async () => {
    const client = reader();
    neverAnswered(client);
    const { count } = mount({
      latest: () =>
        jsonResponse(
          siteRead({
            finished_at: new Date(Date.now() - 1000).toISOString(),
          }),
        ),
      client,
    });
    expect(await screen.findByText("Clamping systems")).toBeInTheDocument();
    await quiet(client);
    expect(count(FACTS)).toBe(1);
  });

  it("asks again when a read ends while the first request is still out", async () => {
    const client = reader();
    let report = siteRead({ status: "running", finished_at: null });
    neverAnswered(client);
    const { count } = mount({ latest: () => jsonResponse(report), client });
    await waitFor(() =>
      expect(client.getQueryData(["site-read-latest", "o-1"])).toBeDefined(),
    );
    expect(count(FACTS)).toBe(0);

    report = siteRead();
    await act(() =>
      client.refetchQueries({ queryKey: ["site-read-latest", "o-1"] }),
    );
    expect(await screen.findByText("Clamping systems")).toBeInTheDocument();
  });
});
