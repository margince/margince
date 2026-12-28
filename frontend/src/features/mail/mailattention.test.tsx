// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { MailAttention } from "./mailattention";

const put = vi.hoisted(() => vi.fn());
vi.mock("../../api/client", () => ({ api: { PUT: put } }));
afterEach(() => {
  cleanup();
  put.mockReset();
});

function show(
  canCorrect: boolean,
  layers?: ("core" | "workspace" | "member")[],
  instructionsChanged?: boolean,
) {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <MailAttention
          id="mail"
          attention={{
            digest: "a".repeat(64),
            version: 7,
            category: "automation",
            origin: "machine",
            reason: "notice",
            can_correct: canCorrect,
            fresh: true,
            requests: 0,
            promises: 0,
            layers,
            instructions_changed: instructionsChanged,
          }}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("shows the suppression reason without an edit button to a reader", () => {
  show(false);
  expect(screen.getByText(en["mailAttention.automation"])).toBeTruthy();
  expect(screen.getByText(en["mailAttention.notice"])).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("names the layers a decision ran under, and nothing when none was stored", () => {
  show(false, ["core", "workspace"]);
  expect(
    screen.getByText(
      `${en["mailAttention.layers"]} ${en["mailAttention.layer.core"]}, ${en["mailAttention.layer.workspace"]}`,
    ),
  ).toBeTruthy();
  cleanup();
  show(false);
  expect(
    screen.queryByText(en["mailAttention.layers"], { exact: false }),
  ).toBeNull();
});

it("says a category was chosen under earlier instructions only when the server does", () => {
  show(false, ["core", "member"], true);
  expect(
    screen.getByText(en["mailAttention.instructionsChanged"]),
  ).toBeTruthy();
  expect(screen.getByText(en["mailAttention.automation"])).toBeTruthy();
  expect(screen.queryByText(en["mailAttention.stale"])).toBeNull();
  cleanup();
  show(false, ["core", "member"]);
  expect(
    screen.queryByText(en["mailAttention.instructionsChanged"]),
  ).toBeNull();
});

it("can correct a suppressed notice from the keyboard under the version that was read", async () => {
  const user = userEvent.setup();
  put.mockResolvedValue({ response: { status: 204 } });
  show(true);
  await user.tab();
  await user.keyboard("{Enter}");
  const choice = await screen.findByRole("combobox", {
    name: en["mailAttention.label"],
  });
  choice.focus();
  await user.keyboard("{Enter}{Home}{Enter}");
  const save = screen.getByRole("button", { name: "Save" });
  save.focus();
  await user.keyboard("{Enter}");
  await waitFor(() =>
    expect(put).toHaveBeenCalledWith("/activities/{id}/mail-attention", {
      params: { path: { id: "mail" } },
      body: { category: "work", digest: "a".repeat(64), version: 7 },
    }),
  );
});
