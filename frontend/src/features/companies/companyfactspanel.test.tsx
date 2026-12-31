// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import {
  QueryClient,
  QueryClientProvider,
  QueryObserver,
} from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { UnsavedGuard, useHasUnsavedChanges } from "../../components/unsaved";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { factFieldLabelKey, factKindLabelKey } from "../../lib/factview";
import {
  company,
  jsonResponse,
  readFact,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import {
  type FactWriteCall,
  factServer,
  siteRead,
} from "./companyfacts.fixtures";
import { FactsChapter } from "./companyfactspanel";

type CompanyFact = components["schemas"]["CompanyFact"];

const MISFILED = readFact({
  category: "company",
  field: "location",
  value: "+49 40 5550 1288",
  suspect_reason: "phone_shaped_location",
  version: 4,
});
const UNSURE = readFact({
  field: "service",
  value: "Machine retrofit",
  confidence: 0.2,
  version: 5,
});
const VAGUE = readFact({
  field: "service",
  value: "Tool hire",
  confidence: 0.1,
  version: 6,
});
const SURE = readFact({ field: "product", value: "Clamping systems" });
const CONFIRMED = readFact({
  field: "product",
  value: "Rotary tables",
  verified_at: "2026-07-18T08:00:00Z",
});
const MIXED = [MISFILED, UNSURE, VAGUE, SURE, CONFIRMED];

function mount(
  facts: readonly CompanyFact[],
  {
    canEdit = true,
    anchor = false,
    refuse,
  }: {
    canEdit?: boolean;
    anchor?: boolean;
    refuse?: (call: FactWriteCall) => Response | undefined;
  } = {},
) {
  const server = factServer(facts, refuse);
  stubFetch(async (url, _method, request) => {
    if (url.endsWith("/site-reads/latest")) {
      return jsonResponse(siteRead());
    }
    return (await server.answer(request)) ?? jsonResponse({ data: [] });
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <UnsavedGuard address="company" onKeep={() => undefined}>
            {() => (
              <>
                <FactsChapter
                  company={{ ...company, is_anchor: anchor }}
                  canEdit={canEdit}
                />
                <UnsavedProbe />
              </>
            )}
          </UnsavedGuard>
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { client, writes: server.writes };
}

const named = (key: "confirm" | "correct" | "remove", fact: CompanyFact) =>
  en[
    key === "remove" ? "co.facts.remove" : (`co.facts.${key}Named` as const)
  ].replace("{value}", fact.value);

const quoteOf = (fact: CompanyFact) => fact.evidence_snippet ?? "";

const pill = (label: string) =>
  screen.findByRole("button", { name: new RegExp(`^${label}`) });

async function openChecks(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await pill(en["contact.chapter.toCheck"]));
  return screen.getByRole("list", { name: en["co.facts.checkList"] });
}

const rowOf = (fact: CompanyFact) => {
  const row = document.querySelector<HTMLElement>(`[data-fact="${fact.id}"]`);
  if (!row) throw new Error(`${fact.value} is not drawn`);
  return row;
};

const FOUR_MORE = en["co.facts.moreOf_other"]
  .replace("{count}", "4")
  .replace("{kind}", en[factKindLabelKey("service")]);

function UnsavedProbe() {
  return <output>{useHasUnsavedChanges() ? "unsaved" : "nothing held"}</output>;
}

const gone = () =>
  jsonResponse({ code: "not_found", title: "Not found", status: 404 }, 404);

const conflict = () =>
  jsonResponse({ code: "version_skew", title: "Conflict", status: 409 }, 409);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the facts as chips", () => {
  const services = Array.from({ length: 12 }, (_, at) =>
    readFact({ field: "service", value: `Service ${10 + at}` }),
  );

  it("shows the first eight of a kind and unfolds the rest in place", async () => {
    const user = userEvent.setup();
    mount(services);
    const row = await screen.findByRole("list", {
      name: (name) => name.startsWith(en[factKindLabelKey("service")]),
    });
    expect(within(row).getAllByText(/^Service \d+$/)).toHaveLength(8);

    await user.click(within(row).getByRole("button", { name: FOUR_MORE }));

    expect(within(row).getAllByText(/^Service \d+$/)).toHaveLength(12);
    expect(document.activeElement).toHaveTextContent("Service 18");
    await user.click(
      within(row).getByRole("button", {
        name: en["co.facts.fewerOf"].replace(
          "{kind}",
          en[factKindLabelKey("service")],
        ),
      }),
    );
    expect(within(row).getAllByText(/^Service \d+$/)).toHaveLength(8);
    expect(document.activeElement).toBe(
      within(row).getByRole("button", { name: FOUR_MORE }),
    );
  });

  it("says in the name which facts are confirmed and which need a check", async () => {
    mount(MIXED);
    expect(
      await screen.findByRole("button", {
        name: `${CONFIRMED.value} ${en["co.facts.stateConfirmed"]}`,
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: `${MISFILED.value} ${en["co.facts.stateToCheck"]}`,
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: SURE.value }),
    ).toBeInTheDocument();
  });

  it("leaves technical facts to the record-keeping chapter", async () => {
    mount([
      SURE,
      readFact({
        category: "signal",
        field: "mail_provider",
        value: "Mail Example",
      }),
    ]);
    expect(await screen.findByText(SURE.value)).toBeInTheDocument();
    expect(screen.queryByText("Mail Example")).toBeNull();
  });

  it("confirms from the opened fact and returns to its chip", async () => {
    const user = userEvent.setup();
    const { writes } = mount(MIXED);
    await user.click(await screen.findByRole("button", { name: SURE.value }));
    await user.click(
      screen.getByRole("button", { name: named("confirm", SURE) }),
    );

    const chip = await screen.findByRole("button", {
      name: `${SURE.value} ${en["co.facts.stateConfirmed"]}`,
    });
    await waitFor(() => expect(document.activeElement).toBe(chip));
    expect(writes).toEqual([
      expect.objectContaining({
        method: "POST",
        path: "/v1/companies/o-1/facts/product:clamping systems/confirm",
        ifMatch: "3",
      }),
    ]);
  });

  it("removes a fact once asked, and moves on to the next chip", async () => {
    const user = userEvent.setup();
    const { writes } = mount(MIXED);
    await user.click(await screen.findByRole("button", { name: SURE.value }));
    await user.click(
      screen.getByRole("button", { name: named("remove", SURE) }),
    );
    expect(writes).toHaveLength(0);
    const dialog = await screen.findByRole("dialog", {
      name: en["co.facts.removeTitle"],
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: en["co.facts.removeConfirm"],
      }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(writes).toEqual([
      expect.objectContaining({ method: "DELETE", ifMatch: "3" }),
    ]);
    expect(rowOf(CONFIRMED)).toContainElement(
      document.activeElement as HTMLElement,
    );
  });

  it("keeps a refused removal open, with its reason", async () => {
    const user = userEvent.setup();
    mount(MIXED, { refuse: conflict });
    await user.click(await screen.findByRole("button", { name: SURE.value }));
    await user.click(
      screen.getByRole("button", { name: named("remove", SURE) }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["co.facts.removeTitle"],
    });
    await user.click(
      within(dialog).getByRole("button", {
        name: en["co.facts.removeConfirm"],
      }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      en["common.versionSkew"],
    );
    expect(
      screen.getByText(SURE.value, { selector: ".chip-label" }),
    ).toBeInTheDocument();
  });

  it("opens the correction on the quote, under the kind's name", async () => {
    const user = userEvent.setup();
    const { writes } = mount(MIXED);
    await user.click(await screen.findByRole("button", { name: SURE.value }));
    await user.click(
      screen.getByRole("button", { name: named("correct", SURE) }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["co.facts.correctTitle"].replace(
        "{kind}",
        en[factFieldLabelKey("product")],
      ),
    });
    expect(within(dialog).getByText(quoteOf(SURE))).toBeInTheDocument();
    const input = within(dialog).getByRole("textbox", {
      name: en["evidence.correctedValue"],
    });
    await user.clear(input);
    await user.type(input, "Clamps{Enter}");

    await screen.findByText("Clamps");
    expect(writes).toEqual([
      expect.objectContaining({
        method: "PATCH",
        ifMatch: "3",
        body: { value: "Clamps" },
      }),
    ]);
  });
});

describe("the facts to check", () => {
  it("lists the contradictions first and offers no Confirm on them", async () => {
    const user = userEvent.setup();
    mount(MIXED);
    const list = await openChecks(user);
    expect(
      [...list.children].map((row) => row.getAttribute("data-fact")),
    ).toEqual([MISFILED.id, UNSURE.id, VAGUE.id]);
    const [misfiled, unsure] = [MISFILED, UNSURE].map((one) =>
      within(rowOf(one)),
    );
    expect(
      misfiled?.getByText(en["co.factSuspect.phoneShapedLocation"]),
    ).toBeInTheDocument();
    expect(
      misfiled?.queryByRole("button", { name: named("confirm", MISFILED) }),
    ).toBeNull();
    expect(
      unsure?.getByRole("button", { name: named("confirm", UNSURE) }),
    ).toBeInTheDocument();
  });

  it("moves focus to the next row after a confirm, and to the chapter after the last", async () => {
    const user = userEvent.setup();
    mount([UNSURE, VAGUE]);
    await openChecks(user);
    await user.click(
      screen.getByRole("button", { name: named("confirm", UNSURE) }),
    );
    await waitFor(() => expect(document.activeElement).toBe(rowOf(VAGUE)));
    expect(
      screen.getByText(
        en["co.facts.confirmedLeft_one"].replace("{count}", "1"),
      ),
    ).toHaveAttribute("role", "status");

    await user.click(
      screen.getByRole("button", { name: named("confirm", VAGUE) }),
    );
    expect(await screen.findByText(en["co.facts.checkEmpty"])).toBeVisible();
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("region", { name: en["co.chapter.facts"] }),
      ),
    );
  });

  it("says a refused confirm on the row, apart from its verbs, and keeps focus", async () => {
    const user = userEvent.setup();
    mount([UNSURE, VAGUE], { refuse: conflict });
    await openChecks(user);
    const confirm = screen.getByRole("button", {
      name: named("confirm", UNSURE),
    });
    await user.click(confirm);

    const alert = await within(rowOf(UNSURE)).findByRole("alert");
    expect(alert).toHaveTextContent(en["common.versionSkew"]);
    expect(confirm.parentElement).not.toContainElement(alert);
    expect(document.activeElement).toBe(confirm);
  });

  it("says a refused confirm before a slow growth fit answers", async () => {
    const user = userEvent.setup();
    const { client } = mount([UNSURE], { refuse: conflict });
    const slow = new QueryObserver(client, {
      queryKey: ["company-growth-fit", company.id],
      queryFn: () => new Promise<null>(() => {}),
      initialData: null,
      staleTime: Number.POSITIVE_INFINITY,
    }).subscribe(() => {});
    await openChecks(user);
    await user.click(
      screen.getByRole("button", { name: named("confirm", UNSURE) }),
    );
    expect(await within(rowOf(UNSURE)).findByRole("alert")).toHaveTextContent(
      en["common.versionSkew"],
    );
    slow();
  });

  it("confirms the ticked rows one by one and leaves a refused one ticked", async () => {
    const user = userEvent.setup();
    const { writes } = mount(MIXED, {
      refuse: (call) =>
        call.path.includes("tool hire") ? conflict() : undefined,
    });
    await openChecks(user);
    await user.click(
      screen.getByRole("checkbox", { name: en["bulk.selectAll"] }),
    );
    // The contradiction is ticked too, and is left out of the count.
    await user.click(
      screen.getByRole("button", {
        name: en["co.facts.confirmCount_other"].replace("{count}", "2"),
      }),
    );

    expect(
      await screen.findByText(
        en["co.facts.notConfirmed_one"].replace("{count}", "1"),
      ),
    ).toBeInTheDocument();
    expect(writes.map((call) => call.ifMatch)).toEqual(["5", "6"]);
    expect(document.querySelector(`[data-fact="${UNSURE.id}"]`)).toBeNull();
    const refused = within(rowOf(VAGUE));
    expect(refused.getByRole("checkbox")).toBeChecked();
    expect(refused.getByRole("alert")).toHaveTextContent(
      en["common.versionSkew"],
    );
  });

  async function confirmBoth(user: ReturnType<typeof userEvent.setup>) {
    await openChecks(user);
    await user.click(
      screen.getByRole("checkbox", { name: en["bulk.selectAll"] }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["co.facts.confirmCount_other"].replace("{count}", "2"),
      }),
    );
  }

  it("counts only the refused rows that are still listed", async () => {
    const user = userEvent.setup();
    mount([UNSURE, VAGUE], {
      refuse: (call) => (call.path.includes("tool hire") ? conflict() : gone()),
    });
    await confirmBoth(user);
    expect(
      await screen.findByText(
        en["co.facts.notConfirmed_one"].replace("{count}", "1"),
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(en["co.facts.alreadyGone_one"].replace("{count}", "1")),
    ).toBeInTheDocument();
  });

  it("says so when every ticked fact was already removed", async () => {
    const user = userEvent.setup();
    mount([UNSURE, VAGUE, SURE], { refuse: gone });
    await confirmBoth(user);
    expect(
      await screen.findByText(
        en["co.facts.alreadyGone_other"].replace("{count}", "2"),
      ),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(
        en["co.facts.notConfirmed_other"].replace("{count}", "2"),
      ),
    ).toBeNull();
  });

  it("asks once before it removes the ticked rows", async () => {
    const user = userEvent.setup();
    const { writes } = mount(MIXED);
    await openChecks(user);
    for (const one of [MISFILED, UNSURE]) {
      await user.click(within(rowOf(one)).getByRole("checkbox"));
    }
    await user.click(
      screen.getByRole("button", {
        name: en["co.facts.removeCount_other"].replace("{count}", "2"),
      }),
    );
    expect(writes).toHaveLength(0);
    await user.click(
      await screen.findByRole("button", {
        name: en["co.facts.removeManyConfirm_other"].replace("{count}", "2"),
      }),
    );

    await waitFor(() => expect(document.activeElement).toBe(rowOf(VAGUE)));
    expect(writes.map((call) => [call.method, call.ifMatch])).toEqual([
      ["DELETE", "4"],
      ["DELETE", "5"],
    ]);
  });
});

describe("the words a fact was read from", () => {
  const bare = readFact({
    field: "service",
    value: "Machine retrofit",
    evidence_snippet: "… Machine retrofit …",
    confidence: 0.2,
  });

  it.each([
    { name: "with context", fact: UNSURE, quotes: 1 },
    { name: "that only repeat the value", fact: bare, quotes: 0 },
  ])(
    "$name: $quotes in the receipt, the row and the correction",
    async ({ fact, quotes }) => {
      const user = userEvent.setup();
      mount([fact]);
      const drawn = () => screen.queryAllByText(quoteOf(fact));
      await user.click(
        await screen.findByRole("button", {
          name: `${fact.value} ${en["co.facts.stateToCheck"]}`,
        }),
      );
      expect(drawn()).toHaveLength(quotes);
      await user.keyboard("{Escape}");

      await openChecks(user);
      expect(drawn()).toHaveLength(quotes);

      await user.click(
        screen.getByRole("button", { name: named("correct", fact) }),
      );
      const dialog = await screen.findByRole("dialog");
      expect(within(dialog).queryAllByText(quoteOf(fact))).toHaveLength(quotes);
    },
  );
});

describe("finding a fact", () => {
  it("matches a kind's name as well as a value, past the cap", async () => {
    const user = userEvent.setup();
    mount([
      SURE,
      ...Array.from({ length: 10 }, (_, at) =>
        readFact({ field: "certification", value: `ISO ${9000 + at}` }),
      ),
    ]);
    await user.type(
      await screen.findByRole("searchbox", { name: en["co.facts.search"] }),
      "certif",
    );
    expect(screen.getAllByText(/^ISO \d+$/)).toHaveLength(10);
    expect(screen.queryByText(SURE.value)).toBeNull();
  });

  it("names the words that matched nothing and clears them on request", async () => {
    const user = userEvent.setup();
    mount([SURE]);
    const search = await screen.findByRole("searchbox", {
      name: en["co.facts.search"],
    });
    await user.type(search, "zzz");
    expect(
      screen.getByText(en["search.empty"].replace("{q}", "zzz")),
    ).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: en["table.clearSearch"] }),
    );
    expect(screen.getByText(SURE.value)).toBeInTheDocument();
    expect(document.activeElement).toBe(search);
  });
});

describe("a draft the reader has not saved", () => {
  const held = () => screen.findByText("unsaved");

  it("is held while a correction is typed, and dropped with the dialog", async () => {
    const user = userEvent.setup();
    mount([SURE]);
    await user.click(
      await screen.findByRole("button", { name: /^Clamping systems/ }),
    );
    await user.click(
      screen.getByRole("button", { name: named("correct", SURE) }),
    );
    expect(screen.getByText("nothing held")).toBeInTheDocument();
    await user.type(await screen.findByRole("textbox"), " and vices");
    expect(await held()).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: en["create.cancel"] }));
    expect(await screen.findByText("nothing held")).toBeInTheDocument();
    expect(screen.queryByRole("textbox")).toBeNull();
  });

  it("is held while a new fact is typed", async () => {
    const user = userEvent.setup();
    mount([SURE]);
    await user.click(
      await screen.findByRole("button", { name: en["co.facts.add"] }),
    );
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "Vices");
    expect(await held()).toBeInTheDocument();
  });
});

describe("a fact an agent set", () => {
  const set = readFact({
    field: "product",
    value: "Vices",
    source: "agent",
    captured_by: "agent:helper",
    confidence: null,
  });

  it("stands without a confirm, and can still be corrected", async () => {
    const user = userEvent.setup();
    mount([set]);
    await user.click(await screen.findByRole("button", { name: /^Vices/ }));
    expect(
      screen.getByRole("button", { name: named("correct", set) }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: named("confirm", set) }),
    ).toBeNull();
  });

  it("offers one while there is a reason to check it", async () => {
    const user = userEvent.setup();
    const doubted = { ...set, confidence: 0.1 };
    mount([doubted]);
    await openChecks(user);
    expect(
      screen.getByRole("button", { name: named("confirm", doubted) }),
    ).toBeInTheDocument();
  });
});

describe("the website read while the facts are not on screen", () => {
  function mountFacts(facts: () => Promise<Response>) {
    stubFetch(async (url) =>
      url.endsWith("/site-reads/latest")
        ? jsonResponse(siteRead({ status: "failed", status_code: "timeout" }))
        : url.endsWith("/facts")
          ? facts()
          : jsonResponse({ data: [] }),
    );
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <FactsChapter company={company} canEdit />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }
  const reason = () => screen.findByText(en["deepread.failure.timeout"]);

  it("says why the read failed while the facts load", async () => {
    mountFacts(() => new Promise(() => {}));
    expect(await reason()).toBeInTheDocument();
  });

  it("says why the read failed when the facts do not load", async () => {
    mountFacts(async () => jsonResponse({ title: "Down", status: 503 }, 503));
    expect(
      await screen.findByRole("button", { name: en["common.retry"] }),
    ).toBeInTheDocument();
    expect(await reason()).toBeInTheDocument();
  });
});

describe("stating a fact", () => {
  async function state(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", { name: en["co.facts.add"] }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["co.facts.add"],
    });
    await user.click(within(dialog).getByRole("combobox"));
    await user.click(
      await screen.findByRole("option", {
        name: en[factFieldLabelKey("named_customer")],
      }),
    );
    await user.type(within(dialog).getByRole("textbox"), "Kaufhaus Norde");
    await user.click(
      within(dialog).getByRole("button", { name: en["co.facts.addSave"] }),
    );
  }

  it("files it under the kind's own category and lands on its chip", async () => {
    const user = userEvent.setup();
    const { writes } = mount([SURE]);
    await state(user);
    const chip = await screen.findByRole("button", { name: /^Kaufhaus Norde/ });
    await waitFor(() => expect(document.activeElement).toBe(chip));
    expect(writes[0]?.body).toEqual({
      category: "signal",
      field: "named_customer",
      value: "Kaufhaus Norde",
    });
  });

  it("names both fields when neither is filled, and sends nothing", async () => {
    const user = userEvent.setup();
    const { writes } = mount([SURE]);
    await user.click(
      await screen.findByRole("button", { name: en["co.facts.add"] }),
    );
    await user.click(
      screen.getByRole("button", { name: en["co.facts.addSave"] }),
    );
    for (const field of ["co.facts.addField", "co.facts.addValue"] as const) {
      expect(
        screen.getByText(
          en["common.fieldRequiredNamed"].replace("{field}", en[field]),
        ),
      ).toBeInTheDocument();
    }
    expect(writes).toHaveLength(0);
  });

  it.each([{ anchor: true }, { anchor: false }])(
    "refreshes the settings company profile only for the workspace's own company ($anchor)",
    async ({ anchor }) => {
      const user = userEvent.setup();
      const { client } = mount([], { anchor });
      client.setQueryData(["company"], {});
      await state(user);
      await screen.findByRole("button", { name: /^Kaufhaus Norde/ });
      expect(client.getQueryState(["company"])?.isInvalidated).toBe(anchor);
    },
  );
});

describe("who sees what", () => {
  it("lets a reader without the edit right read everything and change nothing", async () => {
    const user = userEvent.setup();
    mount(MIXED, { canEdit: false });
    await user.click(await screen.findByRole("button", { name: SURE.value }));
    expect(screen.getByText(quoteOf(SURE))).toBeInTheDocument();
    const verbs = new RegExp(
      [
        en["co.facts.confirmNamed"],
        en["co.facts.correctNamed"],
        en["co.facts.remove"],
        en["co.facts.add"],
        en["ob.gate.submit"],
      ]
        .map((words) => `^${words.replace("{value}", "")}`)
        .join("|"),
    );
    expect(screen.queryByRole("button", { name: verbs })).toBeNull();
    await user.keyboard("{Escape}");
    await openChecks(user);
    expect(screen.queryByRole("button", { name: verbs })).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
  });

  it("says there are none yet", async () => {
    mount([]);
    expect(await screen.findByText(en["co.facts.empty"])).toBeInTheDocument();
    expect(screen.queryByRole("searchbox")).toBeNull();
  });
});
