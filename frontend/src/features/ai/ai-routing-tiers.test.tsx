// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { feature } from "../../testing/ai-admin.testkit";
import { AiRoutingCard } from "./ai-routing";
import {
  BOUND,
  backendFor,
  ROUTING_EDITOR,
  ROUTING_READER,
  render,
  saveEditor,
} from "./ai-routing.testkit";
import { TiersTable } from "./ai-routing-lane";

// The two decision tiers are optional lanes. The card offers to add each, saves
// it under its own field, and counts it by the tier a task asks.

type Feature = components["schemas"]["AiFeatureRoute"];

const DECIDING = {
  ...BOUND,
  decisions: { provider: "jev_compatible", model: "jev-classify" },
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function addLane(
  user: ReturnType<typeof userEvent.setup>,
  testId: string,
  verb: string,
) {
  const row = await screen.findByTestId(testId);
  await user.click(within(row).getByRole("button", { name: verb }));
  return screen.findByRole("dialog", { name: verb });
}

async function pick(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  provider: string,
  model: string,
) {
  await user.click(within(dialog).getByRole("combobox", { name: "Provider" }));
  await user.click(
    within(screen.getByRole("listbox")).getByRole("option", { name: provider }),
  );
  await user.type(
    within(dialog).getByRole("combobox", { name: "Model" }),
    model,
  );
}

describe("the Premium decision model", () => {
  it("is added under its own field and leaves the Default one as it was", async () => {
    const user = userEvent.setup();
    const backend = backendFor(ROUTING_EDITOR, DECIDING);
    vi.stubGlobal("fetch", backend.fetchMock);
    render(<AiRoutingCard />);

    const dialog = await addLane(
      user,
      "ai-routing-premium-decisions",
      englishCopy["aiRouting.decisions.addPremium"],
    );
    await pick(
      user,
      dialog,
      englishCopy["aiProviders.name.jevCompatible"],
      "jev-classify-large",
    );
    const sent = await saveEditor(user, backend);
    expect(sent?.premium_decisions).toMatchObject({
      provider: "jev_compatible",
      model: "jev-classify-large",
    });
    expect(sent?.decisions).toEqual(DECIDING.decisions);
  });

  it("says that tasks set to Premium fall back to the tiers while it is absent", async () => {
    vi.stubGlobal("fetch", backendFor(ROUTING_READER, DECIDING).fetchMock);
    render(<AiRoutingCard />);
    const row = await screen.findByTestId("ai-routing-premium-decisions");
    expect(row).toHaveTextContent(
      englishCopy["aiRouting.decisions.absentPremium"],
    );
  });
});

describe("the task count on a decision lane", () => {
  const asking = (task: string, tier?: "default" | "premium"): Feature => ({
    ...feature,
    task,
    decides: true,
    decision_first: true,
    decision_tier: tier,
  });

  it("counts each task on the decision tier it asks first", async () => {
    vi.stubGlobal("fetch", backendFor(ROUTING_READER).fetchMock);
    render(
      <TiersTable
        lanes={[
          {
            name: "decisions",
            lane: "decisions",
            binding: { provider: "jev", model: "jev-1" },
            testId: "default-lane",
          },
          {
            name: "premium_decisions",
            lane: "decisions",
            binding: { provider: "jev", model: "jev-1-large" },
            testId: "premium-lane",
          },
        ]}
        health={undefined}
        features={[
          asking("site_triage"),
          asking("lead_scoring", "default"),
          asking("mail_assessment", "premium"),
          { ...feature, task: "summarize", leading_tier: "premium" },
        ]}
        catalogue={undefined}
        canManage={false}
      />,
    );
    expect(await screen.findByTestId("default-lane")).toHaveTextContent(
      "2 tasks",
    );
    expect(screen.getByTestId("premium-lane")).toHaveTextContent("1 task");
  });
});
