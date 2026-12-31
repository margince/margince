/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
} from "../../testing/story-utils";
import { render } from "./companies.testkit";
import { DossierSummary, DossierVerb, useDossier } from "./companydossier";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Dossier = components["schemas"]["CompanyDossier"];

const WRITTEN: Dossier = {
  company_id: "o-1",
  generated_at: "2026-08-08T09:00:00Z",
  generated_by: "model",
  sections: [
    {
      kind: "summary",
      sentences: [
        {
          text: "Sells load-shifting software.",
          nature: "fact",
          evidence: [
            { entity_type: "profile_field", entity_id: "p-1" },
            { entity_type: "deal", entity_id: "d-1" },
          ],
        },
      ],
    },
    {
      kind: "markets",
      sentences: [
        {
          text: "Serves energy-intensive manufacturers.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "p-1" }],
        },
      ],
    },
  ],
};
const BY_RULE: Dossier = { ...WRITTEN, generated_by: "deterministic" };

const setup = (configured: boolean) => () =>
  jsonResponse({
    complete: configured,
    steps: [{ step: "ai_models", configured }],
  });

function show(stored: unknown, routes: RouteMap = {}) {
  installFetchStub({
    "GET /installation/setup": setup(true),
    "GET /companies/o-1/dossier": () => jsonResponse(stored),
    ...routes,
  });
  const opens = { onOpenReceipt: vi.fn(), onOpenRecord: vi.fn() };
  function Chapter() {
    const dossier = useDossier("o-1");
    return (
      <>
        <DossierVerb dossier={dossier} />
        <DossierSummary
          dossier={dossier}
          nameOf={(_, id) => (id === "d-1" ? "Fleet renewal 2027" : undefined)}
          {...opens}
        />
      </>
    );
  }
  return { ...render(<Chapter />), ...opens };
}

const verb = (key: "co.profile.writeSummary" | "co.profile.rewriteSummary") =>
  screen.findByRole("button", { name: en[key] });

describe("the summary", () => {
  it("reads as one passage in the voice, with each source once under it", async () => {
    const { container, onOpenReceipt, onOpenRecord } = show(WRITTEN);
    expect(
      await screen.findByText(
        /Sells load-shifting software\. Serves energy-intensive\smanufacturers\./,
      ),
    ).toBeTruthy();
    expect(container.querySelectorAll(".voice")).toHaveLength(1);
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", { name: en["co.brief.cite.profile_field"] }),
    );
    expect(onOpenReceipt).toHaveBeenCalledOnce();
    await user.click(
      screen.getByRole("button", { name: "Fleet renewal 2027" }),
    );
    expect(onOpenRecord).toHaveBeenCalledWith("deal", "d-1");
  });

  it("draws nothing of a text put together by a rule, and offers to write one", async () => {
    show(BY_RULE);
    await verb("co.profile.writeSummary");
    expect(screen.queryByText(/load-shifting/)).toBeNull();
    expect(screen.queryByText(en["co.dossier.unavailable"])).toBeNull();
  });

  it("says a summary is stale beside the text, never instead of it", async () => {
    show({ ...WRITTEN, needs_refresh: true });
    expect(await screen.findByText(en["co.dossier.stale"])).toBeTruthy();
    expect(screen.getByText(/load-shifting/)).toBeTruthy();
  });

  it("reports a payload it cannot read as one that did not load", async () => {
    show({ company_id: "o-1" });
    expect(await screen.findByText(en["co.dossier.unavailable"])).toBeTruthy();
  });
});

describe("the verb that writes it", () => {
  it("is absent while no AI is connected", async () => {
    show(WRITTEN, { "GET /installation/setup": setup(false) });
    await screen.findByText(/load-shifting/);
    for (const key of [
      "co.profile.writeSummary",
      "co.profile.rewriteSummary",
    ] as const) {
      expect(screen.queryByRole("button", { name: en[key] })).toBeNull();
    }
  });

  it("puts the new text in place and stamps it as just written", async () => {
    show(BY_RULE, {
      "POST /companies/o-1/dossier": () =>
        jsonResponse({ ...WRITTEN, served_from: "generated" }),
    });
    await userEvent.click(await verb("co.profile.writeSummary"));
    expect(await screen.findByText(en["co.assembly.writtenNow"])).toBeTruthy();
    await verb("co.profile.rewriteSummary");
  });

  it("says so when the press leaves no summary", async () => {
    show(BY_RULE, {
      "POST /companies/o-1/dossier": () => jsonResponse(BY_RULE),
    });
    await userEvent.click(await verb("co.profile.writeSummary"));
    expect(
      await screen.findByText(en["co.profile.noSummaryWritten"]),
    ).toBeTruthy();
    expect(screen.queryByText(en["co.dossier.unavailable"])).toBeNull();
  });

  it("keeps the text on screen when writing it again fails", async () => {
    show(WRITTEN, {
      "POST /companies/o-1/dossier": () =>
        jsonResponse({ title: "Over budget", status: 429 }, 429),
    });
    await userEvent.click(await verb("co.profile.rewriteSummary"));
    await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy());
    expect(screen.getByText(/load-shifting/)).toBeTruthy();
  });
});
