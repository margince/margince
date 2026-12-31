// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider, translate } from "../../i18n";
import { en } from "../../i18n/en";
import {
  company,
  company360,
  jsonResponse,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { CompanyProfileTab } from "./companies.profile";
import { states } from "./companygrowthfit.fixtures";
import { useSettledWrite } from "./companyopenedits";

type ProfileField = components["schemas"]["CompanyProfileField"];
type GrowthFit = components["schemas"]["CompanyGrowthFit"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const AGED: ProfileField = {
  id: "p-1",
  field: "icp",
  value: "City fleets",
  source: "site_read",
  captured_by: "agent:deepread",
  retrieved_at: "2025-01-01T09:00:00Z",
  updated_at: "2025-01-01T09:00:00Z",
  version: 1,
};
const COLLEAGUES: ProfileField = {
  ...AGED,
  value: "Haulage companies",
  source: "human",
  captured_by: "human:u-2",
  verified_at: "2026-08-02T09:00:00Z",
  version: 2,
};

const page = { has_more: false, next_cursor: null };
const IDLE: typeof company360 = {
  ...company360,
  sections_omitted: [],
  deals: {
    data: [],
    page,
    won_lifetime: { amount_minor: 0, currency: "EUR" },
    lost_count: 0,
  },
  projects: [],
  projects_page: page,
};
const PROJECT = {
  project_id: "pr-1",
  name: "Depot fit-out",
  key: "DEP-12",
  phase: "delivering",
  quiet: false,
} as const;

// The tab on a server where a colleague may change the field first. Every
// read answers from the same rows, and a write on an old version is refused.
function mount(
  before: readonly ProfileField[],
  {
    nextFit = () => undefined,
  }: { nextFit?: () => Promise<Response> | undefined } = {},
) {
  let rows = before;
  let fitReads = 0;
  let failing = false;
  const missing = () => (rows === before ? (["icp"] as const) : []);
  const answer = (): GrowthFit => ({
    company_id: "o-1",
    band: rows === before ? "unknown" : "strong",
    data_completeness: {
      present: 7 - missing().length,
      expected: 7,
      needed: 4,
      inputs: states(missing()),
      missing: [...missing()],
    },
    generated_at: "2026-08-08T09:00:00Z",
    generated_by: "model",
  });
  stubFetch(async (url, method) => {
    const { pathname } = new URL(url, "https://test.local");
    if (pathname.endsWith("/me")) {
      return jsonResponse(
        meFixture({ allow: { company: ["read", "update"] } }),
      );
    }
    if (method !== "GET") {
      rows = [COLLEAGUES];
      return jsonResponse({ code: "version_skew", status: 409 }, 409);
    }
    if (pathname.endsWith("/growth-fit")) {
      fitReads += 1;
      return (fitReads > 1 && (await nextFit())) || jsonResponse(answer());
    }
    if (pathname.endsWith("/profile-fields")) {
      return failing
        ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
        : jsonResponse({ data: rows });
    }
    return pathname.endsWith("/site-reads/latest")
      ? new Response(null, { status: 204 })
      : jsonResponse({ data: [], page: { has_more: false } });
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const tree = (view: typeof company360) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <CompanyProfileTab
          active
          company={{ ...company, industry: null }}
          view={view}
          onOpenReceipt={() => {}}
        />
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(tree(IDLE));
  return {
    client,
    fitChapter: () =>
      screen.queryByRole("region", { name: en["co.growthFit.title"] }),
    workBegins: () => rerender(tree({ ...IDLE, projects: [PROJECT] })),
    colleagueSaves: () => {
      rows = [COLLEAGUES];
    },
    fieldsFail: () => {
      failing = true;
    },
  };
}

const icp = en["co.profileField.icp"];
const settled = (client: QueryClient) =>
  waitFor(() => expect(client.isFetching()).toBe(0));

const EDITORS = [
  { name: "an out-of-date input", rows: [AGED], verb: en["evidence.correct"] },
  { name: "a missing input", rows: [], verb: `Add ${icp}` },
];

const chapter = async (title: keyof typeof en = "co.growthFit.title") =>
  within(await screen.findByRole("region", { name: en[title] }));

async function typeInto(verb: string, title?: "co.chapter.profile") {
  const user = userEvent.setup();
  await user.click(
    await (await chapter(title)).findByRole("button", {
      name: new RegExp(`^${verb}`),
    }),
  );
  const dialog = within(await screen.findByRole("dialog"));
  const box = dialog.getByRole("textbox");
  await user.clear(box);
  await user.type(box, "Port operators");
  return { user, dialog, box };
}

it.each(EDITORS)(
  "keeps a refused save of $name open, and reads again once it closes",
  async ({ rows, verb }) => {
    const { client } = mount(rows);
    const { user, dialog, box } = await typeInto(verb);
    await user.click(dialog.getByRole("button", { name: en["record.save"] }));

    expect(await dialog.findByRole("alert")).toHaveTextContent(
      en["common.versionSkew"],
    );
    await settled(client);
    expect(box).toBeInTheDocument();
    expect(box).toHaveValue("Port operators");
    expect(dialog.getByRole("alert")).toBeInTheDocument();

    await user.click(dialog.getByRole("button", { name: en["create.cancel"] }));
    const fit = await chapter();
    await waitFor(() =>
      expect(fit.queryByRole("button", { name: verb })).toBeNull(),
    );
  },
);

it.each(EDITORS)(
  "keeps the editor of $name open while the reads behind it move on",
  async ({ rows, verb }) => {
    const { client, colleagueSaves } = mount(rows);
    const { user, dialog, box } = await typeInto(verb);
    colleagueSaves();
    await act(() => client.invalidateQueries());
    await settled(client);
    expect(box).toBeInTheDocument();
    expect(box).toHaveValue("Port operators");

    await user.click(dialog.getByRole("button", { name: en["create.cancel"] }));
    const fit = await chapter();
    await waitFor(() =>
      expect(fit.queryByRole("button", { name: verb })).toBeNull(),
    );
  },
);

it("shows why a confirm was refused before a slow growth fit answers", async () => {
  const user = userEvent.setup();
  mount([AGED], { nextFit: () => new Promise(() => {}) });
  const fit = await chapter();
  await user.click(
    await fit.findByRole("button", { name: en["evidence.confirm"] }),
  );
  expect(await fit.findByRole("alert")).toHaveTextContent(
    en["common.versionSkew"],
  );
});

it("keeps the growth fit while an input is edited, though work begins", async () => {
  const { workBegins, fitChapter } = mount([AGED]);
  const { user, dialog, box } = await typeInto(en["evidence.correct"]);
  workBegins();
  expect(box).toBeInTheDocument();
  expect(box).toHaveValue("Port operators");
  await user.click(dialog.getByRole("button", { name: en["create.cancel"] }));
  await waitFor(() => expect(fitChapter()).toBeNull());
});

it("keeps a profile field's editor open when its next read fails", async () => {
  const { client, fieldsFail } = mount([AGED]);
  const { box } = await typeInto(
    translate("en", "inlineChoice.change", { field: icp }),
    "co.chapter.profile",
  );
  fieldsFail();
  await act(() => client.invalidateQueries());
  await settled(client);
  expect(box).toBeInTheDocument();
  expect(box).toHaveValue("Port operators");
});

it("settles at once when the page was left before a refusal came", async () => {
  const settle = vi.fn(async () => {});
  const { result, unmount } = renderHook(() => useSettledWrite(true));
  let refuse = (_: Error) => {};
  const written = result.current(
    () =>
      new Promise((_, reject) => {
        refuse = reject;
      }),
    settle,
  );
  unmount();
  refuse(new Error("refused"));
  await expect(written).rejects.toThrow("refused");
  expect(settle).toHaveBeenCalledOnce();
});
