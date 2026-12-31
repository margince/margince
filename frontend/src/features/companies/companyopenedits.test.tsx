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
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { UnsavedGuard } from "../../components/unsaved";
import { LocaleProvider, translate } from "../../i18n";
import { en } from "../../i18n/en";
import {
  company,
  company360,
  jsonResponse,
  readFact,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { CompanyProfileTab } from "./companies.profile";
import { states } from "./companygrowthfit.fixtures";
import { useSettledWrite } from "./companyopenedits";

type ProfileField = components["schemas"]["CompanyProfileField"];
type Fact = components["schemas"]["CompanyFact"];
type GrowthFit = components["schemas"]["CompanyGrowthFit"];
type GrowthFitInput = components["schemas"]["GrowthFitInput"];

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
const SIZE: Fact = readFact({
  category: "company",
  field: "employee_range",
  value: "51-200",
  value_key: "",
  source: "human",
});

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

const READ = {
  read_id: "rd-1",
  seed_url: "https://brandt.example",
  pages: [],
  facts: [],
  proposal_ids: [],
  created_at: "2026-08-08T09:00:00Z",
};

const refusal = () =>
  jsonResponse({ code: "version_skew", title: "Conflict", status: 409 }, 409);
const unavailable = () =>
  jsonResponse({ title: "Unavailable", status: 503 }, 503);

// The tab on a server that holds rows of its own, which a colleague may change
// first. A write that names another version than the stored one is refused.
function mount({
  fields = [],
  asks = ["icp"],
  failing = false,
}: {
  fields?: readonly ProfileField[];
  // The inputs that count only once a human stands behind them.
  asks?: readonly GrowthFitInput[];
  failing?: boolean;
} = {}) {
  const server = {
    fields: [...fields],
    facts: [] as Fact[],
    failing,
    reading: true,
    slowFit: false,
  };
  const sent: string[] = [];
  const missing = () =>
    asks.filter(
      (input) =>
        ![...server.fields, ...server.facts].some(
          (row) => row.field === input && row.source === "human",
        ),
    );
  const reading = (): GrowthFit => ({
    company_id: "o-1",
    band: missing().includes("icp") ? "unknown" : "strong",
    data_completeness: {
      present: 7 - missing().length,
      expected: 7,
      needed: 4,
      inputs: states(missing()),
      missing: missing(),
    },
    generated_at: "2026-08-08T09:00:00Z",
    generated_by: "model",
  });
  const store = async (path: string, request: Request) => {
    const pinned = request.headers.get("If-Match");
    sent.push(`${request.method} ${path.split("/o-1/")[1]} ${pinned}`);
    if (path.endsWith("/facts")) {
      server.facts = [{ ...SIZE, ...(await request.json()) }];
      return jsonResponse(server.facts[0]);
    }
    const [, name] = /profile-fields\/(\w+)/.exec(path) ?? [];
    const held = server.fields.find((row) => row.field === name);
    if ((held ? String(held.version) : null) !== pinned) return refusal();
    const change = path.endsWith("/confirm") ? {} : await request.json();
    server.fields = [
      ...server.fields.filter((row) => row !== held),
      {
        ...COLLEAGUES,
        id: `p-${name}`,
        field: name ?? "",
        value: held?.value ?? "",
        version: (held?.version ?? 0) + 1,
        ...change,
      },
    ];
    return jsonResponse({});
  };
  stubFetch(async (url, method, request) => {
    const { pathname } = new URL(url, "https://test.local");
    if (pathname.endsWith("/me")) {
      return jsonResponse(
        meFixture({ allow: { company: ["read", "update"] } }),
      );
    }
    if (method !== "GET") return store(pathname, request);
    if (pathname.endsWith("/growth-fit")) {
      return server.slowFit ? new Promise(() => {}) : jsonResponse(reading());
    }
    if (pathname.endsWith("/profile-fields")) {
      return server.failing
        ? unavailable()
        : jsonResponse({ data: server.fields });
    }
    if (pathname.endsWith("/facts"))
      return jsonResponse({ data: server.facts });
    if (pathname.endsWith("/site-reads/latest")) {
      return jsonResponse(
        server.reading
          ? { ...READ, status: "running", finished_at: null }
          : { ...READ, status: "done", finished_at: "2026-08-08T09:05:00Z" },
      );
    }
    return jsonResponse({ data: [], page: { has_more: false } });
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const tree = (view: typeof company360, address: string) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <UnsavedGuard address={address} onKeep={() => {}}>
          {(at) =>
            at === "company" && (
              <CompanyProfileTab
                active
                company={{ ...company, industry: null }}
                view={view}
                onOpenReceipt={() => {}}
              />
            )
          }
        </UnsavedGuard>
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(tree(IDLE, "company"));
  return {
    client,
    server,
    sent,
    workBegins: () =>
      rerender(tree({ ...IDLE, projects: [PROJECT] }, "company")),
    leave: () => rerender(tree(IDLE, "elsewhere")),
    websiteReadEnds: async () => {
      server.reading = false;
      await act(() =>
        client.refetchQueries({ queryKey: ["site-read-latest", "o-1"] }),
      );
      await waitFor(() => expect(client.isFetching()).toBe(0));
    },
  };
}

const icp = en["co.profileField.icp"];
const committee = en["co.profileField.buying_center"];
const add = (field: string) => `Add ${field}`;
const change = translate("en", "inlineChoice.change", { field: icp });
const colleagueSaves = (server: ReturnType<typeof mount>["server"]) => {
  server.fields = [COLLEAGUES];
};

const EDITORS = [
  {
    name: "an out-of-date input",
    fields: [AGED],
    verb: en["evidence.correct"],
    pinned: "1",
  },
  { name: "a missing input", fields: [], verb: add(icp), pinned: "null" },
];

const chapterNamed = (title: keyof typeof en) =>
  screen.findByRole("region", { name: en[title] });
const fitChapter = () => chapterNamed("co.growthFit.title");
const pressIn = async (
  user: ReturnType<typeof userEvent.setup>,
  chapter: HTMLElement,
  name: string | RegExp,
) => user.click(await within(chapter).findByRole("button", { name }));

async function typeInto(
  verb: string,
  title: keyof typeof en = "co.growthFit.title",
) {
  const user = userEvent.setup();
  await pressIn(user, await chapterNamed(title), new RegExp(`^${verb}`));
  const dialog = within(await screen.findByRole("dialog"));
  const box = dialog.getByRole("textbox");
  await user.clear(box);
  await user.type(box, "Port operators");
  const press = (key: "record.save" | "create.cancel") =>
    user.click(dialog.getByRole("button", { name: en[key] }));
  return { user, dialog, box, press };
}

describe("an editor whose row moves on behind it", () => {
  it.each(EDITORS)(
    "keeps a refused save of $name open, with its text and the reason",
    async ({ fields, verb }) => {
      const { client, server } = mount({ fields });
      const { dialog, box, press } = await typeInto(verb);
      colleagueSaves(server);
      await press("record.save");

      expect(await dialog.findByRole("alert")).toHaveTextContent(
        en["common.versionSkew"],
      );
      await waitFor(() => expect(client.isFetching()).toBe(0));
      expect(box).toBeInTheDocument();
      expect(box).toHaveValue("Port operators");
      expect(dialog.getByRole("alert")).toBeInTheDocument();
    },
  );

  it.each(EDITORS)(
    "opens on the current version after a refused save of $name",
    async ({ fields, verb, pinned }) => {
      const { server, sent } = mount({ fields });
      const { user, dialog, press } = await typeInto(verb);
      const profile = screen.getByRole("region", {
        name: en["co.chapter.profile"],
      });
      colleagueSaves(server);
      await press("record.save");
      await dialog.findByRole("alert");

      await press("create.cancel");
      await within(profile).findByText("Haulage companies");
      await user.click(
        within(profile).getByRole("button", { name: new RegExp(`^${change}`) }),
      );
      const next = within(screen.getByRole("dialog"));
      await user.type(next.getByRole("textbox"), " and ports");
      await user.click(next.getByRole("button", { name: en["record.save"] }));
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      expect(sent).toEqual([
        `PATCH profile-fields/icp ${pinned}`,
        "PATCH profile-fields/icp 2",
      ]);
    },
  );

  it.each(EDITORS)(
    "keeps the editor of $name open while a website read ends",
    async ({ fields, verb }) => {
      const { server, websiteReadEnds } = mount({ fields });
      const { box, press } = await typeInto(verb);
      colleagueSaves(server);
      await websiteReadEnds();
      const fit = await fitChapter();
      expect(within(fit).queryByRole("button", { name: verb })).toBeNull();
      expect(box).toBeInTheDocument();
      expect(box).toHaveValue("Port operators");

      await press("create.cancel");
      await waitFor(() => expect(fit).toHaveFocus());
    },
  );

  it("keeps the growth fit while an input is edited, though work begins", async () => {
    const { workBegins } = mount({ fields: [AGED] });
    const { box, press } = await typeInto(en["evidence.correct"]);
    const fit = await fitChapter();
    workBegins();
    expect(box).toBeInTheDocument();
    expect(box).toHaveValue("Port operators");
    await press("create.cancel");
    await waitFor(() => expect(fit).not.toBeInTheDocument());
    expect(await chapterNamed("co.chapter.facts")).toHaveFocus();
  });

  it("keeps a profile field's editor open when its next read fails", async () => {
    const { client, server } = mount({ fields: [AGED] });
    const { box } = await typeInto(change, "co.chapter.profile");
    server.failing = true;
    await act(() => client.invalidateQueries());
    await waitFor(() => expect(client.isFetching()).toBe(0));
    expect(box).toBeInTheDocument();
    expect(box).toHaveValue("Port operators");
  });

  it("moves focus to the chapter when the save takes the input away", async () => {
    mount();
    const { press } = await typeInto(add(icp));
    await press("record.save");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(async () => expect(await fitChapter()).toHaveFocus());
  });

  it("gives focus back to the verb that opened a cancelled editor", async () => {
    mount();
    const { press } = await typeInto(add(icp));
    await press("create.cancel");
    await waitFor(() =>
      expect(
        screen.getAllByRole("button", { name: add(icp) }).at(-1),
      ).toHaveFocus(),
    );
  });
});

describe("the growth fit while a size is being typed", () => {
  async function typeSize() {
    const user = userEvent.setup();
    const fit = await fitChapter();
    await pressIn(user, fit, add("Employees"));
    const box = within(fit).getByRole("textbox");
    await user.type(box, "51-200");
    const formHolds = () => {
      expect(box).toBeInTheDocument();
      expect(box).toHaveValue("51-200");
    };
    return { user, fit, box, formHolds };
  }

  it("shows another input's save at once", async () => {
    mount({ asks: ["icp", "buying_center", "employee_range"] });
    const { user, fit, formHolds } = await typeSize();
    for (const field of [committee, icp]) {
      await pressIn(user, fit, add(field));
      const dialog = within(await screen.findByRole("dialog"));
      await user.type(dialog.getByRole("textbox"), "Fleet lead");
      await user.click(dialog.getByRole("button", { name: en["record.save"] }));
      await waitFor(() =>
        expect(
          within(fit).queryByRole("button", { name: add(field) }),
        ).toBeNull(),
      );
      formHolds();
      await waitFor(() => expect(fit).toHaveFocus());
    }
    // The last save completed the assessment, so the whole reading changed.
    expect(within(fit).getByText(en["co.growthFit.band.strong"])).toBeVisible();
  });

  it("shows a confirmed input at once", async () => {
    mount({ fields: [AGED], asks: ["icp", "employee_range"] });
    const { user, fit, formHolds } = await typeSize();
    await pressIn(user, fit, en["evidence.confirm"]);
    await waitFor(() => expect(within(fit).queryByText(AGED.value)).toBeNull());
    formHolds();
  });

  it("shows a retried read at once", async () => {
    const { server } = mount({
      fields: [AGED],
      asks: ["icp", "employee_range"],
      failing: true,
    });
    const { user, fit, formHolds } = await typeSize();
    server.failing = false;
    await pressIn(user, fit, en["common.retry"]);
    expect(await within(fit).findByText(AGED.value)).toBeVisible();
    formHolds();
  });

  it("keeps the form after a colleague filled the input, until it is cancelled", async () => {
    const { server, websiteReadEnds } = mount({ asks: ["employee_range"] });
    const { user, fit, box, formHolds } = await typeSize();
    server.facts = [SIZE];
    await websiteReadEnds();
    formHolds();
    expect(box).toHaveFocus();
    await pressIn(user, fit, en["co.facts.addCancel"]);
    await waitFor(() =>
      expect(within(fit).queryByText("Employees")).toBeNull(),
    );
    expect(box).not.toBeInTheDocument();
    expect(fit).toHaveFocus();
  });

  it("closes once the size is stored", async () => {
    const { sent } = mount({ asks: ["employee_range"] });
    const { user, fit, box } = await typeSize();
    await pressIn(user, fit, en["co.facts.addSave"]);
    await waitFor(() => expect(box).not.toBeInTheDocument());
    await waitFor(() => expect(fit).toHaveFocus());
    expect(within(fit).queryByText("Employees")).toBeNull();
    expect(sent).toEqual(["POST facts null"]);
  });
});

describe("a confirm the server refuses", () => {
  async function refusedConfirm(now: ProfileField) {
    const user = userEvent.setup();
    const mounted = mount({ fields: [AGED] });
    const fit = await fitChapter();
    const confirm = () => pressIn(user, fit, en["evidence.confirm"]);
    await within(fit).findByText(AGED.value);
    mounted.server.fields = [now];
    mounted.server.slowFit = true;
    await confirm();
    expect(await within(fit).findByRole("alert")).toHaveTextContent(
      en["common.versionSkew"],
    );
    return { ...mounted, user, fit, confirm };
  }

  it("says why though the growth fit is slow, and pins the current version next", async () => {
    const { fit, sent, confirm } = await refusedConfirm({
      ...AGED,
      version: 2,
    });
    await confirm();
    await waitFor(() =>
      expect(
        within(fit).queryByRole("button", { name: en["evidence.confirm"] }),
      ).toBeNull(),
    );
    expect(within(fit).queryByRole("alert")).toBeNull();
    expect(sent).toEqual([
      "POST profile-fields/icp/confirm 1",
      "POST profile-fields/icp/confirm 2",
    ]);
  });

  it("shows a value that changed before it can be confirmed", async () => {
    const { fit, sent, confirm } = await refusedConfirm({
      ...AGED,
      value: "Haulage companies",
      version: 2,
    });
    await confirm();
    expect(await within(fit).findByText("Haulage companies")).toBeVisible();
    expect(sent).toHaveLength(1);
  });

  it("opens a correction on the current value and version", async () => {
    const { user, fit, sent } = await refusedConfirm({
      ...AGED,
      value: "Haulage companies",
      version: 2,
    });
    await pressIn(user, fit, en["evidence.correct"]);
    const dialog = within(await screen.findByRole("dialog"));
    const box = dialog.getByRole("textbox");
    expect(box).toHaveValue("Haulage companies");
    await user.type(box, " and ports");
    await user.click(dialog.getByRole("button", { name: en["record.save"] }));
    await waitFor(() => expect(sent.at(-1)).toBe("PATCH profile-fields/icp 2"));
  });

  it("no longer calls a colleague's word out of date once a correction is cancelled", async () => {
    const { client, server, user, fit, sent } = await refusedConfirm({
      ...COLLEAGUES,
      value: AGED.value,
    });
    server.slowFit = false;
    await user.click(
      within(fit).getByRole("button", { name: en["evidence.correct"] }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    const box = dialog.getByRole("textbox");
    await user.type(box, " and ports");
    await waitFor(() => {
      expect(within(fit).queryByText(en["co.growthFit.staleList"])).toBeNull();
      expect(client.isFetching()).toBe(0);
    });
    expect(box).toBeInTheDocument();
    expect(box).toHaveValue(`${AGED.value} and ports`);

    await user.click(dialog.getByRole("button", { name: en["create.cancel"] }));
    await waitFor(() => expect(fit).toHaveFocus());
    expect(within(fit).queryByText(/^Confirmed by a person/)).toBeNull();
    expect(sent).toHaveLength(1);
  });

  it("shows a colleague's own word instead of sending another", async () => {
    const { fit, sent, confirm } = await refusedConfirm({
      ...COLLEAGUES,
      value: AGED.value,
    });
    await confirm();
    await waitFor(() =>
      expect(
        within(fit).queryByRole("button", { name: en["evidence.confirm"] }),
      ).toBeNull(),
    );
    expect(sent).toHaveLength(1);
  });
});

describe("leaving the page with an editor open", () => {
  const OPENERS = [
    ...EDITORS.map(({ fields, verb }) => ({ fields, verb })),
    { fields: [], verb: add("Employees") },
  ];
  const question = () =>
    screen.queryByRole("dialog", { name: en["unsaved.title"] });

  it.each(OPENERS)("asks about a draft typed after $verb", async (opened) => {
    const user = userEvent.setup();
    const { leave } = mount({
      ...opened,
      asks: ["icp", "employee_range"],
    });
    const fit = await fitChapter();
    await pressIn(user, fit, opened.verb);
    await user.type(await screen.findByRole("textbox"), "Ports");
    leave();
    await waitFor(() => expect(question()).toBeInTheDocument());
    expect(fit).toBeInTheDocument();
  });

  it.each(OPENERS)("asks nothing after $verb alone", async (opened) => {
    const user = userEvent.setup();
    const { leave } = mount({
      ...opened,
      asks: ["icp", "employee_range"],
    });
    const fit = await fitChapter();
    await pressIn(user, fit, opened.verb);
    await screen.findByRole("textbox");
    leave();
    await waitFor(() => expect(fit).not.toBeInTheDocument());
    expect(question()).toBeNull();
  });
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
