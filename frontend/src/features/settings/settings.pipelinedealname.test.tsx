// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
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

function mount(template?: string, name = "Sales") {
  let pipeline: components["schemas"]["Pipeline"] = {
    id: "pl",
    name,
    version: 3,
    is_default: true,
    position: 0,
    deal_name_template: template,
    stages: [],
  };
  const writes: unknown[] = [];
  stubWithSession(
    {
      "GET /pipelines": () => jsonResponse({ data: [pipeline] }),
      "PATCH /pipelines/pl": (body) => {
        writes.push(body);
        pipeline = { ...pipeline, version: 4 };
        return jsonResponse(pipeline);
      },
    },
    { pipeline: ["read", "update"] },
  );
  render(
    <ToastProvider>
      <SavePageProvider>
        <PipelinesCard />
        <PageSaveBar />
      </SavePageProvider>
    </ToastProvider>,
  );
  return { writes };
}

it("previews the name for a sample company and saves the template", async () => {
  const { writes } = mount();
  const user = userEvent.setup();
  const field = await screen.findByRole("textbox", {
    name: en["pipeline.dealNameTemplate"],
  });
  await user.click(field);
  await user.paste("{company} ({pipeline})");
  expect(screen.getByText(/Acme GmbH \(Sales\)/)).toBeTruthy();
  expect(writes).toEqual([]);
  await user.click(
    await screen.findByRole("button", { name: en["saveBar.save"] }),
  );
  await waitFor(() =>
    expect(writes).toEqual([{ deal_name_template: "{company} ({pipeline})" }]),
  );
});

it("sends null when the template is emptied", async () => {
  const { writes } = mount("Partner {company}");
  const user = userEvent.setup();
  const field = await screen.findByRole("textbox", {
    name: en["pipeline.dealNameTemplate"],
  });
  await user.clear(field);
  await user.click(
    await screen.findByRole("button", { name: en["saveBar.save"] }),
  );
  await waitFor(() => expect(writes).toEqual([{ deal_name_template: null }]));
});

it("cuts the preview by characters, as the server does", async () => {
  const name = `${"a".repeat(119)}😀😀`;
  mount("{pipeline}", name);
  const preview = await screen.findByText(new RegExp(`${"a".repeat(119)}😀$`));
  expect(preview.textContent).not.toContain("😀😀");
});

it("previews a pipeline name holding a dollar sign as written", async () => {
  mount("{pipeline}", "Sales $$ $&");
  expect(await screen.findByText(/Example: Sales \$\$ \$&$/)).toBeTruthy();
});

it("previews a placeholder holding a zero-width space as the server reads it", async () => {
  mount("{com\u200Bpany}");
  expect(await screen.findByText(/Example: Acme GmbH$/)).toBeTruthy();
});
