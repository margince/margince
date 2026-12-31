// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { isTechnicalFact, TechnicalProfilePanel } from "./companytechnical";

const COMPANY = "019ff000-0000-7000-8000-0000000000a1";

function fact(field: string, valueKey: string, value: string) {
  return {
    id: `fact-${field}-${valueKey}`,
    category: "signal",
    field,
    value,
    value_key: valueKey,
    source: "technical_lookup",
    captured_by: "agent:technical-lookup",
    evidence_snippet: "beispiel-de.mail.protection.outlook.com",
    source_url: "dns:beispiel.de",
    confidence: 0.9,
    retrieved_at: "2026-08-27T07:12:00Z",
    updated_at: "2026-08-27T07:12:00Z",
  };
}

const A_READER = meRoute({ company: ["read", "update"] });

function laneState(outcome = "applied") {
  return {
    company_id: COMPANY,
    lanes: [
      {
        lane: "certlog",
        outcome,
        attempts: outcome === "failed" ? 3 : 0,
        last_success_at: "2026-08-20T07:00:00Z",
        next_attempt_at: "2026-09-03T07:12:00Z",
      },
    ],
  };
}

function renderCard() {
  return render(
    <StoryProviders locale="de">
      <TechnicalProfilePanel companyId={COMPANY} />
    </StoryProviders>,
  );
}

describe("the technical profile card", () => {
  // Rendered per test rather than per file, so a card left mounted by the
  // previous case cannot answer this one's queries.
  afterEach(cleanup);

  beforeEach(() => {
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: [
            fact("mail_provider", "microsoft365", "Microsoft 365"),
            fact("operated_service", "webshop", "Webshop"),
          ],
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse(laneState()),
    });
  });

  it("shows what the company runs, one kind to a line", async () => {
    renderCard();
    expect(
      await screen.findByText(englishCopy["connectors.vendorMicrosoft"]),
    ).toBeTruthy();
    expect(screen.getByText("Webshop")).toBeTruthy();
    expect(screen.getAllByRole("term").map((term) => term.textContent)).toEqual(
      [
        translate("de", "co.factField.mail_provider"),
        translate("de", "co.tech.services"),
      ],
    );
  });

  it("says nothing was found yet when no source has answered", async () => {
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () => jsonResponse({ data: [] }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        new Response(null, { status: 204 }),
    });
    renderCard();
    expect(
      await screen.findByText(translate("de", "co.record.noTechnology")),
    ).toBeTruthy();
  });

  it("holds a long kind to its first values until the reader asks", async () => {
    const values = ["Ada", "Bora", "Caro", "Dino", "Enzo", "Fila", "Gero"];
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: values.map((value) => fact("technology", value, value)),
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse(laneState()),
    });
    renderCard();
    const user = userEvent.setup();
    const kind = translate("de", "co.tech.web");
    await screen.findByText("Ada");
    expect(screen.queryByText("Gero")).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: translate("de", "co.facts.moreOf_one", { count: "1", kind }),
      }),
    );
    expect(screen.getByText("Gero")).toBeTruthy();
    await user.click(
      screen.getByRole("button", {
        name: translate("de", "co.facts.fewerOf", { kind }),
      }),
    );
    expect(screen.queryByText("Gero")).toBeNull();
  });

  it.each([
    ["failed", "co.tech.laneFailed"],
    ["refused", "co.tech.laneRefused"],
  ] as const)(
    "keeps the card for a %s source when no fact was read",
    async (outcome, key) => {
      installFetchStub({
        "GET /me": A_READER,
        [`GET /companies/${COMPANY}/facts`]: () => jsonResponse({ data: [] }),
        [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
          jsonResponse(laneState(outcome)),
      });
      renderCard();
      const note = translate("de", key, { lane: "Zertifikate" });
      expect(await screen.findByText(note, { exact: false })).toBeTruthy();
    },
  );

  it("does not say the lookup is not set up while the lanes are still being read", async () => {
    let factsServed = false;
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () => {
        factsServed = true;
        return jsonResponse({ data: [] });
      },
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        new Promise<Response>(() => {}),
    });
    renderCard();
    await waitFor(() => expect(factsServed).toBe(true));
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(screen.getByRole("status")).toBeTruthy();
    expect(screen.queryByText(translate("de", "co.tech.notSetUp"))).toBeNull();
  });

  it("keeps the card when the lanes could not be read", async () => {
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () => jsonResponse({ data: [] }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse({ title: "Internal", status: 500 }, 500),
    });
    renderCard();
    expect(
      await screen.findByText(translate("de", "state.unavailable")),
    ).toBeTruthy();
  });

  // The notice is what tells a reader that an absent service means "not checked
  // today" rather than "they have none".
  it("names a source that did not answer", async () => {
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: [fact("mail_provider", "microsoft365", "Microsoft 365")],
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse(laneState("failed")),
    });
    renderCard();
    expect(await screen.findByText(/hat nicht geantwortet/)).toBeTruthy();
  });

  // A lane that never answered has no previous result to keep, so the notice
  // does not promise one.
  it("promises an unchanged previous result only where one was read", async () => {
    const never = laneState("failed");
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: [fact("mail_provider", "microsoft365", "Microsoft 365")],
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse({
          ...never,
          lanes: never.lanes.map((lane) => ({
            ...lane,
            last_success_at: null,
          })),
        }),
    });
    renderCard();
    expect(
      await screen.findByText(/daher liegt noch kein Ergebnis vor/),
    ).toBeTruthy();
    expect(screen.queryByText(/unverändert/)).toBeNull();
  });

  // An installation with no technical lookup never asked, so neither "filled
  // in automatically" nor "did not answer" is true of it. The homepage lane is
  // the site read's own, so it can still hold an answer there.
  it("says the lookup is not set up where no source was asked", async () => {
    const notAsked = (lane: string) => ({
      lane,
      outcome: "not_configured",
      attempts: 1,
      last_success_at: null,
      next_attempt_at: "2026-09-03T07:12:00Z",
    });
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () => jsonResponse({ data: [] }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse({
          company_id: COMPANY,
          lanes: [
            notAsked("dns"),
            notAsked("certlog"),
            { ...laneState("empty").lanes[0], lane: "homepage" },
          ],
        }),
    });
    renderCard();
    expect(
      await screen.findByText(/Technische Abfrage nicht eingerichtet/),
    ).toBeTruthy();
  });

  it("names a source that is not set up beside what it read before", async () => {
    installFetchStub({
      "GET /me": A_READER,
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: [fact("mail_provider", "microsoft365", "Microsoft 365")],
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse(laneState("not_configured")),
    });
    renderCard();
    expect(await screen.findByText(/ist nicht eingerichtet/)).toBeTruthy();
    expect(
      screen.getByText(englishCopy["connectors.vendorMicrosoft"]),
    ).toBeTruthy();
    expect(screen.queryByText(/hat nicht geantwortet/)).toBeNull();
  });

  // The card is a read. It has no button for anyone, so a reader who may not
  // write the record sees exactly what a rep sees — and the absence of a
  // control is not a permission decision the card has to make.
  it("shows the same profile to a reader who may not write the record", async () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"] }, { seat: "read" }),
      [`GET /companies/${COMPANY}/facts`]: () =>
        jsonResponse({
          data: [fact("mail_provider", "microsoft365", "Microsoft 365")],
        }),
      [`GET /companies/${COMPANY}/technical-enrich/latest`]: () =>
        jsonResponse(laneState()),
    });
    renderCard();
    expect(
      await screen.findByText(englishCopy["connectors.vendorMicrosoft"]),
    ).toBeTruthy();
    // Every button on this card is an evidence mark opening a row's provenance.
    // A control that ASKS for anything would not be one.
    for (const button of screen.queryAllByRole("button")) {
      expect(button.className).toContain("evmark-trigger");
    }
  });
});

// The partition decides which card owns a row. Getting it wrong renders every
// technical fact twice on one tab, or drops a corrected one from both.
describe("which facts belong to the technical profile", () => {
  it("claims every technical field", () => {
    for (const field of [
      "mail_provider",
      "email_security",
      "hosting_provider",
      "operated_service",
      "technology",
    ]) {
      expect(
        isTechnicalFact({ category: "signal", field } as never),
        `${field} belongs on the technical card`,
      ).toBe(true);
    }
  });

  it("leaves the company's own claims to the evidence card", () => {
    expect(
      isTechnicalFact({ category: "signal", field: "certification" } as never),
    ).toBe(false);
    expect(
      isTechnicalFact({ category: "company", field: "phone" } as never),
    ).toBe(false);
  });

  // A contact correcting a machine-read value rewrites the row's source to
  // `human`. Partitioning by source would drop exactly the rows somebody cared
  // enough to fix.
  it("keeps a corrected row on the technical card", () => {
    expect(
      isTechnicalFact({
        category: "signal",
        field: "mail_provider",
        source: "human",
      } as never),
    ).toBe(true);
  });
});
