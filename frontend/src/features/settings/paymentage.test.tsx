// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { PaymentAgeSettings } from "./paymentage";

type Settings = Pick<
  components["schemas"]["InstallationSettings"],
  "payment_long_overdue_days" | "locks"
>;

const ENVIRONMENT_LOCK = {
  key: "installation.payment_long_overdue_days",
  origin: {
    source: "env",
    name: "MARGINCE_INSTALLATION_PAYMENT_LONG_OVERDUE_DAYS",
  },
} as const;

afterEach(cleanup);

function mount(writable: boolean, locks: Settings["locks"] = []) {
  const patches: unknown[] = [];
  let settings: Settings = { payment_long_overdue_days: 365, locks };
  installFetchStub({
    "GET /me": () =>
      jsonResponse(
        meFixture({
          allow: {
            installation_settings: writable ? ["read", "update"] : ["read"],
          },
        }),
      ),
    "GET /installation/settings": () => jsonResponse(settings),
    "PATCH /installation/settings": (body) => {
      patches.push(body);
      if (body !== null && typeof body === "object")
        settings = { ...settings, ...body };
      return jsonResponse(settings);
    },
  });
  render(
    <StoryProviders>
      <PaymentAgeSettings />
    </StoryProviders>,
  );
  return patches;
}

it("saves the typed age in days on Enter", async () => {
  const patches = mount(true);
  const user = userEvent.setup();
  const input = await screen.findByLabelText(en["payments.ageLabel"]);
  await waitFor(() => expect(input).toBeEnabled());
  await user.clear(input);
  await user.type(input, "730{Enter}");
  await waitFor(() =>
    expect(patches).toEqual([{ payment_long_overdue_days: 730 }]),
  );
});

it("is read-only to a seat without the update grant", async () => {
  mount(false);
  expect(await screen.findByLabelText(en["payments.ageLabel"])).toBeDisabled();
});

it("is read-only where the installation's environment sets the age", async () => {
  mount(true, [ENVIRONMENT_LOCK]);
  expect(await screen.findByLabelText(en["payments.ageLabel"])).toBeDisabled();
});
