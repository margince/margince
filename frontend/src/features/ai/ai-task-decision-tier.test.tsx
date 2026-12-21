// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import { feature } from "../../testing/ai-admin.testkit";
import { meFixture } from "../../testing/mefixture";
import { BOUND, jsonResponse, render } from "./ai-routing.testkit";
import { TaskSheet } from "./ai-task-sheet";

// Which decision model a task asks first: a routing setting, saved through
// the routing document under its ETag and never through the task overrides.

type Feature = components["schemas"]["AiFeatureRoute"];

const TRIAGE: Feature = {
  ...feature,
  task: "site_triage",
  display_name: "Site triage",
  decides: true,
  decision_first: true,
  decision_tier: "default",
};

function server(
  routing: Record<string, unknown> = BOUND,
  failedOverridePuts = 0,
) {
  let stored = routing;
  let revision = 1;
  const routingPuts: Record<string, unknown>[] = [];
  let overridePuts = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(
          meFixture({ allow: { ai_routing: ["read", "update"] } }),
        );
      }
      if (req.url.includes("/ai/task-overrides")) {
        if (req.method === "PUT" && ++overridePuts <= failedOverridePuts) {
          return jsonResponse({ title: "Unavailable", status: 503 }, 503);
        }
        const response = jsonResponse({});
        response.headers.set("ETag", '"overrides-v1"');
        return response;
      }
      if (req.url.endsWith("/ai/routing")) {
        if (req.method === "PUT") {
          if (req.headers.get("If-Match") !== `"routing-v${revision}"`) {
            return jsonResponse(
              { title: "Conflict", status: 409, code: "version_skew" },
              409,
            );
          }
          stored = (await req.json()) as Record<string, unknown>;
          routingPuts.push(stored);
          revision++;
        }
        const response = jsonResponse(stored);
        response.headers.set("ETag", `"routing-v${revision}"`);
        return response;
      }
      throw new Error(`unexpected request: ${req.method} ${req.url}`);
    }),
  );
  return {
    routingPuts,
    overridePuts: () => overridePuts,
    /** A colleague saves another tier for `task`, moving the document on. */
    moveTier: (task: string, tier: "default" | "premium") => {
      stored = { ...stored, task_decisions: { [task]: tier } };
      revision++;
    },
  };
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the decision tier picker", () => {
  it("moves a task to the Premium decision model through the routing document", async () => {
    const backend = server();
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <TaskSheet
        route={TRIAGE}
        canManage
        canSeeCalls={false}
        onClose={onClose}
      />,
    );
    const sheet = await screen.findByRole("dialog");
    const picker = within(sheet).getByRole("combobox", {
      name: englishCopy["aiTaskSheet.decisionTier"],
    });
    expect(picker).toHaveTextContent(
      englishCopy["aiTaskSheet.decisionTier.default"],
    );
    await waitFor(() => expect(picker).toBeEnabled());
    await user.click(picker);
    await user.click(
      screen.getByRole("option", {
        name: englishCopy["aiTaskSheet.decisionTier.premium"],
      }),
    );
    await user.click(
      within(sheet).getByRole("button", {
        name: englishCopy["aiTaskSheet.save"],
      }),
    );
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(backend.routingPuts).toHaveLength(1);
    expect(backend.routingPuts[0]?.task_decisions).toEqual({
      site_triage: "premium",
    });
    // The lanes beside it go back as they were read.
    expect(backend.routingPuts[0]?.tiers).toEqual(BOUND.tiers);
    expect(backend.overridePuts()).toBe(0);
  });

  it("offers no tier to a task that asks no decision model", async () => {
    server();
    render(
      <TaskSheet
        route={feature}
        canManage
        canSeeCalls={false}
        onClose={() => {}}
      />,
    );
    const sheet = await screen.findByRole("dialog");
    expect(
      within(sheet).queryByRole("combobox", {
        name: englishCopy["aiTaskSheet.decisionTier"],
      }),
    ).toBeNull();
  });

  it("refuses the tier while the configuration file sets the routing", async () => {
    server({
      ...BOUND,
      locks: [
        {
          key: "ai.routing",
          origin: {
            source: "config_file",
            name: "ai.routing",
            file: "/etc/margince/margince.yaml",
          },
        },
      ],
    });
    render(
      <TaskSheet
        route={TRIAGE}
        canManage
        canSeeCalls={false}
        onClose={() => {}}
      />,
    );
    const sheet = await screen.findByRole("dialog");
    const picker = within(sheet).getByRole("combobox", {
      name: englishCopy["aiTaskSheet.decisionTier"],
    });
    await waitFor(() =>
      expect(picker.getAttribute("aria-describedby")).toBeTruthy(),
    );
    expect(picker).toBeDisabled();
  });
});

describe("a colleague's tier change", () => {
  it("is a conflict the sheet names, never a silent overwrite", async () => {
    const backend = server();
    const user = userEvent.setup();
    const { client } = render(
      <TaskSheet
        route={TRIAGE}
        canManage
        canSeeCalls={false}
        onClose={() => {}}
      />,
    );
    const sheet = await screen.findByRole("dialog");
    const picker = within(sheet).getByRole("combobox", {
      name: englishCopy["aiTaskSheet.decisionTier"],
    });
    await waitFor(() => expect(picker).toBeEnabled());
    backend.moveTier("site_triage", "premium");
    await client.invalidateQueries();
    await user.click(picker);
    await user.click(
      screen.getByRole("option", {
        name: englishCopy["aiTaskSheet.decisionTier.premium"],
      }),
    );
    await user.click(
      within(sheet).getByRole("button", {
        name: englishCopy["aiTaskSheet.save"],
      }),
    );
    expect(
      await within(sheet).findByText(englishCopy["aiTaskSheet.conflict"]),
    ).toBeInTheDocument();
    expect(backend.routingPuts).toHaveLength(0);
  });
});

describe("a save whose second step fails", () => {
  it("keeps the stored tier, so the retry sends only the settings", async () => {
    const backend = server(BOUND, 1);
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <TaskSheet
        route={TRIAGE}
        canManage
        canSeeCalls={false}
        onClose={onClose}
      />,
    );
    const sheet = await screen.findByRole("dialog");
    const picker = within(sheet).getByRole("combobox", {
      name: englishCopy["aiTaskSheet.decisionTier"],
    });
    await waitFor(() => expect(picker).toBeEnabled());
    await user.click(picker);
    await user.click(
      screen.getByRole("option", {
        name: englishCopy["aiTaskSheet.decisionTier.premium"],
      }),
    );
    const timeout = within(sheet).getByRole("combobox", {
      name: englishCopy["aiTaskSheet.decisionTimeout"],
    });
    await waitFor(() => expect(timeout).toBeEnabled());
    await user.click(timeout);
    const choices = screen.getAllByRole("option");
    const other = choices.find(
      (o) => o.getAttribute("aria-selected") !== "true",
    );
    if (!other) throw new Error("the timeout offers no second value");
    await user.click(other);
    const save = within(sheet).getByRole("button", {
      name: englishCopy["aiTaskSheet.save"],
    });
    await user.click(save);
    expect(
      await within(sheet).findByText(englishCopy["aiTaskSheet.saveFailed"]),
    ).toBeInTheDocument();
    expect(backend.routingPuts).toHaveLength(1);
    expect(picker).toHaveTextContent(
      englishCopy["aiTaskSheet.decisionTier.premium"],
    );

    await user.click(save);
    await waitFor(() => expect(onClose).toHaveBeenCalled());
    expect(backend.routingPuts).toHaveLength(1);
    expect(backend.overridePuts()).toBe(2);
  });
});
