// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, waitFor, within } from "storybook/test";
import { ScreenView } from "./App.views";
import {
  isSetup,
  OVERVIEW_SCENARIOS,
  overviewAddress,
} from "./features/analytics/analytics.overview.scenarios.fixtures";
import { installOverviewServer } from "./features/analytics/analytics.overview.server.fixtures";
import { en as englishCopy } from "./i18n/en";
import type { CoreFeature } from "./lib/corefeatures";
import { routeHash } from "./lib/router";
import { meFixture, READS_RECORDS } from "./testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "./testing/story-utils";

const meta = {
  title: "Shell/Route content",
  component: ScreenView,
  parameters: { layout: "fullscreen" },
} satisfies Meta<typeof ScreenView>;
export default meta;
type Story = StoryObj<typeof ScreenView>;

export const Onboarding: Story = {
  render: () => {
    globalThis.location.hash = routeHash({ screen: "onboarding" });
    installFetchStub({
      "GET /me": meRoute({}, { roles: ["admin"], seat: "full" }),
      "GET /company/context/capabilities": () =>
        jsonResponse({
          rollout: "off",
          read_enabled: false,
          tasks_enabled: false,
          onboarding_enabled: false,
        }),
      "GET /company": () => new Response(null, { status: 204 }),
      "GET /onboarding/state": () => new Response(null, { status: 204 }),
      "GET /voice-profiles": () => jsonResponse({ data: [], page: {} }),
    });
    return (
      <StoryProviders>
        <ScreenView screen="onboarding" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the profile field arrives and the page fades in
    const name = await within(canvasElement).findByRole("textbox", {
      name: englishCopy["co.profileField.display_name"],
    });
    await waitFor(() => expect(name).toBeVisible());
  },
};

export const OnboardingDark: Story = {
  ...Onboarding,
  globals: { theme: "dark" },
};

export const InitialAnalytics: Story = {
  render: () => {
    const pair = OVERVIEW_SCENARIOS.populated.views.sales;
    if (!isSetup(pair)) throw new Error("Populated sales fixture is missing");
    globalThis.location.hash = overviewAddress("sales");
    installOverviewServer(pair);
    return (
      <StoryProviders>
        <ScreenView screen="analytics" id="overview" />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the readings arrive from the stubbed read
    await within(canvasElement).findByRole("region", {
      name: englishCopy["analytics.overview.readings"],
    });
  },
};
export const InitialAnalyticsDark: Story = {
  ...InitialAnalytics,
  globals: { theme: "dark" },
};

// An address no page answers, with its one way on. That is Home where Home is
// on, and the first page the installation keeps where it turned Home off.
function unknownAddress(disabled: readonly CoreFeature[]): Story["render"] {
  return () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(
          meFixture({
            allow: READS_RECORDS,
            settingsAvailability: { disabled_features: [...disabled] },
          }),
        ),
    });
    return (
      <StoryProviders>
        <ScreenView screen={disabled.includes("home") ? "home" : "not-found"} />
      </StoryProviders>
    );
  };
}

export const UnknownAddress: Story = { render: unknownAddress([]) };

export const UnknownAddressWithHomeOff: Story = {
  render: unknownAddress(["home"]),
};
