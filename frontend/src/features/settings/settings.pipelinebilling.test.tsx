// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { pickOption } from "../../design-system/select-testing";
import { ToastProvider } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { render } from "../../testing/settings.testkit";
import { jsonResponse, stubWithSession } from "../../testing/story-utils";
import { PipelinesCard } from "./settings.pipelines";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function mount() {
  let pipeline: components["schemas"]["Pipeline"] = {
    id: "pl",
    name: "Sales",
    version: 3,
    is_default: true,
    position: 0,
    stages: [
      {
        id: "proposal",
        pipeline_id: "pl",
        name: "Proposal",
        semantic: "open",
        position: 1,
        win_probability: 50,
      },
    ],
  };
  const writes: unknown[] = [];
  stubWithSession(
    {
      "GET /pipelines": () => jsonResponse({ data: [pipeline] }),
      "PATCH /pipelines/pl": (body) => {
        writes.push(body);
        pipeline = {
          ...pipeline,
          billing_asked_from_stage_id: "proposal",
          version: 4,
        };
        return jsonResponse(pipeline);
      },
    },
    { pipeline: ["read", "update"] },
  );
  const requests = vi.spyOn(globalThis, "fetch");
  const { client } = render(
    <ToastProvider>
      <SavePageProvider>
        <PipelinesCard />
        <PageSaveBar />
      </SavePageProvider>
    </ToastProvider>,
  );
  const changeElsewhere = (change: Partial<typeof pipeline>) => {
    pipeline = { ...pipeline, ...change, version: (pipeline.version ?? 0) + 1 };
  };
  return { writes, requests, client, changeElsewhere };
}

it("holds a billing-stage choice until the page saves it at the opened version", async () => {
  const { writes, requests } = mount();
  const user = userEvent.setup();
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: en["pipeline.billingStage"] }),
    "Proposal",
  );
  expect(writes).toEqual([]);
  await user.click(
    await screen.findByRole("button", { name: en["saveBar.save"] }),
  );
  await waitFor(() =>
    expect(writes).toEqual([{ billing_asked_from_stage_id: "proposal" }]),
  );
  const patch = requests.mock.calls
    .map(([input]) => input)
    .find((input) => input instanceof Request && input.method === "PATCH");
  expect(patch instanceof Request && patch.headers.get("If-Match")).toBe("3");
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: en["saveBar.save"] }),
    ).toBeNull(),
  );
  expect(
    screen.getByRole("combobox", { name: en["pipeline.billingStage"] })
      .textContent,
  ).toContain("Proposal");
});

it("discards a billing-stage choice without sending it", async () => {
  const { writes } = mount();
  const user = userEvent.setup();
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: en["pipeline.billingStage"] }),
    "Proposal",
  );
  await user.click(
    await screen.findByRole("button", { name: en["saveBar.discard"] }),
  );
  expect(writes).toEqual([]);
  expect(
    screen.getByRole("combobox", { name: en["pipeline.billingStage"] })
      .textContent,
  ).toContain(en["pipeline.billingAtWin"]);
});

it("saves a billing stage and a name template edited together in one write", async () => {
  const { writes, requests } = mount();
  const user = userEvent.setup();
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: en["pipeline.billingStage"] }),
    "Proposal",
  );
  await user.click(
    screen.getByRole("textbox", { name: en["pipeline.dealNameTemplate"] }),
  );
  await user.paste("{company}");
  await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));
  await waitFor(() =>
    expect(writes).toEqual([
      {
        billing_asked_from_stage_id: "proposal",
        deal_name_template: "{company}",
      },
    ]),
  );
  const patches = requests.mock.calls
    .map(([input]) => input)
    .filter((input) => input instanceof Request && input.method === "PATCH");
  expect(
    patches.map(
      (patch) => patch instanceof Request && patch.headers.get("If-Match"),
    ),
  ).toEqual(["3"]);
});

it("follows the live pipeline while the template holds only spaces", async () => {
  const { client, changeElsewhere } = mount();
  const user = userEvent.setup();
  await user.type(
    await screen.findByRole("textbox", {
      name: en["pipeline.dealNameTemplate"],
    }),
    " ",
  );
  changeElsewhere({ billing_asked_from_stage_id: "proposal" });
  await client.invalidateQueries({ queryKey: ["pipelines"] });
  await waitFor(() =>
    expect(
      screen.getByRole("combobox", { name: en["pipeline.billingStage"] })
        .textContent,
    ).toContain("Proposal"),
  );
  expect(screen.queryByRole("button", { name: en["saveBar.save"] })).toBeNull();
});
