/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Heading } from "./design-system/heading";
import {
  memoryStorage,
  renderApp,
  sessionOnlyFetch,
  teardownApp,
} from "./testing/appharness";
import { type GrantSpec, meFixture } from "./testing/mefixture";
// Home, loaded while the file is collected: its first import costs seconds.
import "./features/brief/brief";

// One composed unit that replaces Home as a whole, gated on its own object.
vi.mock("@composition/extensions", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@composition/extensions")>()),
  extensions: [
    {
      name: "quotes",
      title: "",
      summary: "",
      verbs: [],
      entries: [],
      panels: [],
      secretScope: "",
      home: {
        replace: {
          export: "QuotesHome",
          object: "ext_quotes_quote",
          reason: "The team starts from its open quotes",
        },
      },
    },
  ],
}));

vi.mock("@composition/screens", () => ({
  extensionScreens: {},
  extensionPanels: {},
  extensionApps: {},
  extensionHomes: {
    quotes: {
      QuotesHome: () => <Heading size="xlarge">Quotes home</Heading>,
    },
  },
}));

vi.mock("./features/automations/approvaldrawer", () => ({
  LinkedApprovalDrawer: () => <p>Approval drawer</p>,
}));

let allow: GrantSpec = {};

beforeEach(() => {
  allow = { ext_quotes_quote: ["read"] };
  vi.stubGlobal("localStorage", memoryStorage());
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
  const session = sessionOnlyFetch();
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.endsWith("/v1/me")) {
        return new Response(JSON.stringify(meFixture({ allow })), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }
      return session(input);
    }),
  );
});

afterEach(async () => {
  cleanup();
  await teardownApp();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("a unit that replaces Home", () => {
  it("draws the unit's Home in place of the core's for a reader who may read its object", async () => {
    window.location.hash = "#/home";
    renderApp();
    expect(
      await screen.findByRole("heading", { name: "Quotes home" }),
    ).toBeTruthy();
    expect(document.querySelector('[data-surface="daily"]')).toBeNull();
  });

  it("still opens a linked approval beside the unit's Home", async () => {
    window.location.hash = "#/home?approval=abc";
    renderApp();
    expect(await screen.findByText("Approval drawer")).toBeTruthy();
    expect(screen.getByText("Quotes home")).toBeTruthy();
  });

  it("opens a linked approval over the core's Home", async () => {
    allow = {};
    window.location.hash = "#/home?approval=abc";
    renderApp();
    expect(await screen.findByText("Approval drawer")).toBeTruthy();
  });

  it("falls back to the core's Home for a reader without the object", async () => {
    allow = {};
    window.location.hash = "#/home";
    renderApp();
    const daily = () => document.querySelector('[data-surface="daily"]');
    await waitFor(() => expect(daily()).not.toBeNull(), { timeout: 10_000 });
    expect(screen.queryByText("Quotes home")).toBeNull();
  });
});
