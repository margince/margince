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
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { todayIn } from "../../format/calendarday";
import { formatDate } from "../../format/format";
import { AI_RATE_DAY_ZONE, browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { ModelPricesCard } from "../ai/ai-price-sync";

// The reader's zone, real unless a test puts the reader somewhere else.
const viewer = vi.hoisted(() => ({ zone: undefined as string | undefined }));
vi.mock("../../format/timezone", async (importOriginal) => {
  const actual = await importOriginal<typeof import("../../format/timezone")>();
  return { ...actual, browserZone: () => viewer.zone ?? actual.browserZone() };
});

// Each price sheet has three honest states, and a grant picks which one:
// WITHHELD without the object's read grant (fx_rate and ai_model_rate are
// admin/ops-only, so most roles land here), READ-ONLY with the read but no
// upsert — the table plus one caption, write affordances simply absent — and
// EDITABLE with a write verb on a full seat. The server stays the authority
// regardless; these cases pin what the card SAYS.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  viewer.zone = undefined;
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// Setting a rate is an UPSERT: it inserts on a (pair, day) the sheet has never
// carried and replaces the row when it has. The server admits the call on
// either write grant and then demands the specific one inside the transaction,
// so each card asks the same union — hence a `create`-only fixture and an
// `update`-only one both have to open the card they name.
//
// The read rides along in every write fixture because the two are separate
// grants and the card asks for each: a rate-setter who could not read the sheet
// would get the withheld card, and there would be no table to assert against.
const RATE_SETTER: GrantSpec = {
  fx_rate: ["read", "create"],
  ai_model_rate: ["read", "create"],
};

// A run of the price refresh both adds rows and updates them, so it takes both.
const PRICE_ADMIN: GrantSpec = {
  fx_rate: ["read", "create"],
  ai_model_rate: ["read", "create", "update"],
};

// Read on both objects, no write verb anywhere: the read-only state.
const RATE_READER: GrantSpec = {
  fx_rate: ["read"],
  ai_model_rate: ["read"],
};

// The card a heading names, so an affordance can be attributed to ONE sheet.
// Both cards spell "Refresh from sources" identically, and a screen-wide query
// for it cannot tell which card offered it — which is precisely the confusion
// a transposed `useCanUpsert` object would hide in.
function rateCard(title: string): HTMLElement {
  const card = screen.getByRole("heading", { name: title }).closest("section");
  if (!(card instanceof HTMLElement)) {
    throw new Error(`no rate card is headed "${title}"`);
  }
  return card;
}

// Every URL the cards asked for. A withheld card's defining property is that it
// requests NOTHING — a settled denial needs no round trip to be rendered — and
// no assertion about the DOM can show that; only the call log can.
function ratesBackend(allow: GrantSpec, seat: "full" | "read", urls: string[]) {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input instanceof Request ? input.url : input);
    urls.push(url);
    if (url.endsWith("/v1/me")) {
      return jsonResponse(meFixture({ allow, seat }));
    }
    if (url.endsWith("/v1/ai/price-sync")) {
      return jsonResponse({ auto_sync: true });
    }
    if (url.endsWith("/v1/ai-model-rates/refresh")) {
      return jsonResponse({
        providers: [
          {
            provider: "anthropic",
            outcome: "updated",
            updated: 2,
            unchanged: 1,
            models: [],
            unlisted: [],
          },
          {
            provider: "openai",
            outcome: "unreachable",
            updated: 0,
            unchanged: 0,
            models: [],
            unlisted: [],
          },
        ],
      });
    }
    if (url.includes("/v1/ai-model-rates")) {
      return jsonResponse({
        data: [
          {
            provider: "anthropic",
            model_id: "claude-opus-4-8",
            input_per_mtok: "5",
            output_per_mtok: "25",
            cache_read_per_mtok: "0.5",
            cache_write_per_mtok: "6.25",
            effective_date: "2026-07-23",
          },
          {
            provider: "openai",
            model_id: "gpt-5.2-mini",
            input_per_mtok: "0.25",
            output_per_mtok: "2",
            cache_read_per_mtok: "0.025",
            cache_write_per_mtok: "0",
            effective_date: "2026-07-01",
          },
          {
            provider: "anthropic",
            model_id: "claude-haiku-4-5",
            input_per_mtok: "1",
            output_per_mtok: "5",
            cache_read_per_mtok: "0.1",
            cache_write_per_mtok: "1.25",
            effective_date: "2026-07-23",
          },
          {
            provider: "fake",
            model_id: "",
            input_per_mtok: "0",
            output_per_mtok: "0",
            cache_read_per_mtok: "0",
            cache_write_per_mtok: "0",
            effective_date: "2026-07-01",
          },
        ],
      });
    }
    return jsonResponse({}, 404);
  });
}

function render(ui: ReactNode) {
  const qc = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={qc}>
      <LocaleProvider>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

/** Shows once /me is in, for the case where the card itself requests nothing. */
function GrantsRead() {
  return useMe().data === undefined ? null : <p>grants read</p>;
}

// One mount, and the request log it produced.
function mount(
  allow: GrantSpec,
  seat: "full" | "read" = "full",
): { urls: string[] } {
  const urls: string[] = [];
  vi.stubGlobal("fetch", ratesBackend(allow, seat, urls));
  render(
    <>
      <ModelPricesCard />
      <GrantsRead />
    </>,
  );
  return { urls };
}

describe("the model price sheet", () => {
  beforeEach(() => {
    globalThis.localStorage?.setItem("margince.workspaceSlug", "acme");
  });

  it("renders the price sheet with its current rows", async () => {
    mount(RATE_SETTER);
    expect(await screen.findByText("claude-opus-4-8")).toBeTruthy();
    expect(screen.getByText(/\$6\.25$/)).toBeTruthy();
  });

  it("groups the model prices under each vendor's name, leaving the test adapter out", async () => {
    mount(RATE_READER);
    await screen.findByText("claude-opus-4-8");
    const card = rateCard("Model prices");
    // One fold per vendor, its name in the summary.
    const anthropic = within(card).getByText("Anthropic").closest("summary");
    const openai = within(card).getByText("OpenAI").closest("summary");
    if (!anthropic || !openai) throw new Error("a vendor has no fold");
    expect(anthropic.compareDocumentPosition(openai)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    const anthropicTable = within(card)
      .getByTestId("price-anthropic-claude-opus-4-8-2026-07-23")
      .closest("table");
    expect(
      anthropicTable?.contains(
        within(card).getByTestId("price-anthropic-claude-haiku-4-5-2026-07-23"),
      ),
    ).toBe(true);
    expect(
      anthropicTable?.contains(
        within(card).getByTestId("price-openai-gpt-5.2-mini-2026-07-01"),
      ),
    ).toBe(false);
    expect(within(card).queryByText(/Built-in test provider/)).toBeNull();
    expect(within(card).queryByTestId(/^price-fake/)).toBeNull();
  });

  it("sets the four prices against the end and dates each row in words", async () => {
    mount(RATE_READER);
    const row = await screen.findByTestId(
      "price-anthropic-claude-opus-4-8-2026-07-23",
    );
    for (const price of [/\$5\.00$/, /\$25\.00$/, /\$0\.50$/, /\$6\.25$/]) {
      expect(within(row).getByText(price).className).toContain("datatable-end");
    }
    expect(within(row).getByText("claude-opus-4-8").tagName).toBe("CODE");
    expect(row.textContent).not.toContain("2026-07-23");
  });

  it("names every box in the model-price dialog", async () => {
    const user = userEvent.setup();
    mount(RATE_SETTER);
    await waitFor(() =>
      expect(screen.getByText("claude-opus-4-8")).toBeTruthy(),
    );

    await user.click(
      within(rateCard(en["aiPriceSync.title"])).getByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    // The provider is a choice from the vendors the product knows, and only
    // once one is chosen is there a model box to offer its models.
    await user.click(
      within(dialog).getByRole("combobox", { name: "Provider" }),
    );
    await user.click(screen.getByRole("option", { name: "gemini" }));
    for (const label of [
      "Provider *",
      "Model *",
      "Input $/M *",
      "Output $/M *",
      "Cache read $/M",
      "Cache write $/M",
      "Effective *",
    ]) {
      expect(within(dialog).getByLabelText(label)).toBeTruthy();
    }
    // Model and the two prices are required; the cache columns default to 0
    // and are left alone by Save.
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(within(dialog).getByText("Model is required.")).toBeTruthy();
    expect(within(dialog).getByText("Input $/M is required.")).toBeTruthy();
    expect(within(dialog).getByText("Output $/M is required.")).toBeTruthy();
    expect(within(dialog).queryByText(/^Cache .* is required\.$/)).toBeNull();
    expect(document.activeElement).toBe(
      within(dialog).getByRole("combobox", { name: "Model" }),
    );
  });

  it("refuses a model price effective before the reader's today", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-20T12:00:00Z"));
    const user = userEvent.setup();
    mount(RATE_SETTER);
    await screen.findByText("claude-opus-4-8");

    await user.click(
      within(rateCard(en["aiPriceSync.title"])).getByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await user.click(dialog.getByRole("button", { name: /^Choose date/ }));
    const lastWeek = await screen.findByRole("button", {
      name: /^Wednesday, 15 July 2026, Earliest date: /,
    });
    expect(lastWeek.getAttribute("aria-disabled")).toBe("true");
  });

  it("offers the floor as Today, so the marked day is one the price may take", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-20T12:00:00Z"));
    const user = userEvent.setup();
    mount(RATE_SETTER);
    await screen.findByText("claude-opus-4-8");
    await user.click(
      within(rateCard(en["aiPriceSync.title"])).getByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    const effective = dialog.getByRole<HTMLInputElement>("textbox", {
      name: "Effective",
    });
    await user.tripleClick(effective);
    await user.keyboard("{Backspace}");
    await user.click(dialog.getByRole("button", { name: /^Choose date/ }));
    const pickToday = await screen.findByRole("button", { name: "Today" });
    expect(pickToday).toHaveProperty("disabled", false);
    await user.click(pickToday);

    expect(effective.value).toBe(
      formatDate(todayIn(AI_RATE_DAY_ZONE), "en", browserZone()),
    );
  });

  // West of UTC in the evening the server's UTC day is already tomorrow, and it
  // refuses an earlier day as rate_past. The form opens on the server's day.
  it("opens a model price on the day the server counts as today", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-07-21T02:00:00Z"));
    viewer.zone = "America/New_York";
    const user = userEvent.setup();
    mount(RATE_SETTER);
    await screen.findByText("claude-opus-4-8");
    await user.click(
      within(rateCard(en["aiPriceSync.title"])).getByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    const effective = dialog.getByRole<HTMLInputElement>("textbox", {
      name: "Effective",
    });

    expect(effective.value).toBe(formatDate("2026-07-21", "en", browserZone()));
  });

  it("shows write affordances for an admin", async () => {
    mount(PRICE_ADMIN);
    expect(
      await screen.findByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    ).toBeTruthy();
    // The model sheet's refresh re-prices from the catalogue.
    expect(
      screen.getAllByRole("button", { name: en["aiRates.refresh.button"] }),
    ).toHaveLength(1);
    // And nothing about reading is withheld or read-only for them.
    expect(screen.queryByText(en["aiPriceSync.adminOnly"])).toBeNull();
  });

  it("reports what a refresh wrote and which vendors it could not reach", async () => {
    const user = userEvent.setup();
    mount(PRICE_ADMIN);
    await user.click(
      await screen.findByRole("button", { name: en["aiRates.refresh.button"] }),
    );
    const report = await screen.findByRole("status");
    expect(report.textContent).toContain("2 prices written");
    expect(report.textContent).toContain("Unreachable: openai");
  });

  it("hides write affordances for a role granted the read alone", async () => {
    mount(RATE_READER);
    await screen.findByText("claude-opus-4-8");
    expect(
      screen.queryByRole("button", { name: en["settings.rates.modelAdd"] }),
    ).toBeNull();
  });

  // One object at a time. A fixture that grants both sheets at once cannot tell
  // a correct binding from a transposed one, so each case below grants the write
  // on exactly one. `rates.test.tsx` in the settings holds the currency sheet to
  // the same grants.
  it("stays read-only on an fx_rate create grant", async () => {
    mount({ fx_rate: ["read", "create"], ai_model_rate: ["read"] });
    await screen.findByText("claude-opus-4-8");

    // The sheet still renders its rows: it is the WRITING that is withheld, not
    // the reading.
    const model = rateCard("Model prices");
    expect(within(model).getByText("claude-opus-4-8")).toBeTruthy();
    expect(
      within(model).queryByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    ).toBeNull();
    expect(
      within(model).queryByRole("button", {
        name: en["aiRates.refresh.button"],
      }),
    ).toBeNull();
  });

  it("opens on an ai_model_rate update grant", async () => {
    // `update` and not `create`: the upsert admits either, so this case also
    // proves the card asks the union rather than one hard-coded verb.
    mount({ fx_rate: ["read"], ai_model_rate: ["read", "update"] });
    await screen.findByText("claude-opus-4-8");

    const model = rateCard("Model prices");
    expect(
      within(model).getByRole("button", {
        name: en["settings.rates.modelAdd"],
      }),
    ).toBeTruthy();
    // A refresh also adds rows, which an update grant alone would be refused.
    expect(
      within(model).queryByRole("button", {
        name: en["aiRates.refresh.button"],
      }),
    ).toBeNull();
  });

  it("offers no write affordance for a read-only grant, and says so on the switch", async () => {
    // A read grant is not an absent one: the object IS in the snapshot, with
    // every write verb false. A card that checked only for the object's
    // presence would open here.
    mount(RATE_READER);
    await screen.findByText("claude-opus-4-8");

    expect(
      screen.queryByRole("button", { name: en["settings.rates.modelAdd"] }),
    ).toBeNull();
    expect(
      screen.queryAllByRole("button", { name: en["aiRates.refresh.button"] }),
    ).toEqual([]);

    expect(
      within(rateCard(en["aiPriceSync.title"])).getByText(
        en["aiPriceSync.adminOnly"],
      ),
    ).toBeTruthy();
    expect(screen.queryByText(en["aiPriceSync.withheld"])).toBeNull();
  });

  it("withholds the sheet without ai_model_rate:read and requests no prices", async () => {
    const { urls } = mount({ fx_rate: ["read"] });

    // Awaited on the grants themselves: the card also shows the notice while
    // /me is in flight, and the request log says nothing until then.
    expect(await screen.findByText("grants read")).toBeTruthy();
    expect(screen.getByText(en["aiPriceSync.withheld"])).toBeTruthy();
    const model = rateCard("Model prices");
    expect(within(model).queryByText("claude-opus-4-8")).toBeNull();
    expect(within(model).queryByText(en["aiPriceSync.adminOnly"])).toBeNull();
    expect(urls.some((url) => url.includes("/v1/ai-model-rates"))).toBe(false);
  });

  it("reads its prices without fx_rate:read", async () => {
    const { urls } = mount({ ai_model_rate: ["read"] });

    const model = rateCard("Model prices");
    expect(await within(model).findByText("claude-opus-4-8")).toBeTruthy();
    expect(urls.some((url) => url.includes("/v1/ai-model-rates"))).toBe(true);
  });

  // The read SEAT is a write ceiling, not a read one, so this grant still reads
  // the sheet, and the card withholds on the read grant alone.
  it("keeps the sheet readable for a rate-setter on a read seat", async () => {
    mount(RATE_SETTER, "read");
    await screen.findByText("claude-opus-4-8");

    expect(screen.queryByText(en["aiPriceSync.withheld"])).toBeNull();
    const model = rateCard("Model prices");
    expect(within(model).getByText(en["aiPriceSync.adminOnly"])).toBeTruthy();
    expect(
      within(model).getByRole("switch", {
        name: en["aiPriceSync.autoSync.label"],
      }),
    ).toHaveProperty("disabled", true);
    expect(
      screen.queryByRole("button", { name: en["settings.rates.modelAdd"] }),
    ).toBeNull();
  });
});
