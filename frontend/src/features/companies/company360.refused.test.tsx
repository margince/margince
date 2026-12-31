// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// An advice action the server refused this reader is left out. The advice stays,
// and the reason is said once unless the page's View only chip says it.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ViewOnly } from "../../components/viewonly";
import { en } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";
import {
  company360,
  companyBackstop,
  neverScannedEchoing,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../../testing/story-utils";
import { renderSuggestions } from "./company360.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const REFUSED =
  "Your role can only read. Ask an administrator for another role.";

function refusedSteps(writable: boolean): Company360 {
  return {
    ...company360,
    company: { ...company360.company, writable },
    suggestions: ["Agree the rollout date", "Name the sponsor"].map(
      (title) => ({
        kind: "no_next_step",
        fingerprint: `fp-${title}`,
        title,
        reason: '"PIM rollout" is open and no task says what happens next.',
        evidence: [{ entity_type: "deal", entity_id: "d-1" }],
        action: {
          kind: "add_task",
          deal_id: "d-1",
          task: {
            subject: title,
            source: "manual",
            links: [{ entity_type: "deal", entity_id: "d-1" }],
          },
          blocked_reason: REFUSED,
        },
      }),
    ),
  };
}

const steps = () =>
  screen.queryAllByRole("button", { name: en["co.suggest.act.addTask"] });

it("keeps each step's advice, leaves its verb out and says the reason once", async () => {
  const three60 = refusedSteps(true);
  stubFetch(companyBackstop, { company360: three60 });
  renderSuggestions(three60);

  expect(await screen.findAllByText(en["co.suggest.refused"])).toHaveLength(1);
  expect(screen.getByText("Agree the rollout date")).toBeInTheDocument();
  expect(screen.getByText("Name the sponsor")).toBeInTheDocument();
  expect(steps()).toHaveLength(0);
});

it.each([
  ["a company not theirs to change", false, "full", "record.notYoursToChange"],
  ["a read seat", true, "read", "settings.seatRefused"],
] as const)(
  "leaves the reason to the View only chip for %s",
  async (_why, writable, seat, chip) => {
    const three60 = refusedSteps(writable);
    installFetchStub({
      "GET /me": meRoute({ company: ["read", "update"] }, { seat }),
      "GET /companies/o-1/scan": () =>
        jsonResponse(neverScannedEchoing(three60)),
    });
    renderSuggestions(
      three60,
      undefined,
      <ViewOnly
        kind="company"
        record={three60.company}
        name={three60.company.display_name}
        reasonId="view-only"
      />,
    );

    expect(await screen.findByText(en[chip])).toBeInTheDocument();
    expect(screen.getByText("Name the sponsor")).toBeInTheDocument();
    expect(screen.queryByText(en["co.suggest.refused"])).toBeNull();
    expect(steps()).toHaveLength(0);
  },
);
