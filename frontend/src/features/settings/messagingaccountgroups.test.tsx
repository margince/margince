/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MessagingAccountGroups } from "./messagingaccountgroups";
import { UNUSED_INSTALLATION_ROUTES } from "./settingspages.fixtures";

afterEach(cleanup);

function show(provider: "dispact" | "slack") {
  installFetchStub({
    ...UNUSED_INSTALLATION_ROUTES,
    "GET /me": meRoute({
      capture_settings: ["read", "update"],
      channel_connection: ["read", "create", "update", "delete"],
    }),
    "GET /messenger/service": () =>
      jsonResponse({ providers: [provider], active_provider: provider }),
  });
  render(
    <StoryProviders>
      <MessagingAccountGroups
        dispactBot={(selected) => (
          <section
            aria-label={`Dispact bot stand-in, ${selected ? "selected" : "left over"}`}
          />
        )}
        customerPanels={<section aria-label="Customer panels stand-in" />}
      />
    </StoryProviders>,
  );
}

it("draws the Dispact bot inside the team group and the customer panels in their own", async () => {
  show("dispact");
  const team = await screen.findByRole("region", {
    name: en["messenger.serviceTitle"],
  });
  const customer = screen.getByRole("region", {
    name: en["messenger.customerGroup"],
  });
  expect(
    await within(team).findByRole("region", {
      name: "Dispact bot stand-in, selected",
    }),
  ).toBeVisible();
  expect(
    within(customer).getByRole("region", { name: "Customer panels stand-in" }),
  ).toBeVisible();
  expect(
    within(customer).queryByRole("region", {
      name: "Dispact bot stand-in, selected",
    }),
  ).toBeNull();
});

it("keeps the Dispact bot reachable beside the Slack setup when Slack is selected", async () => {
  show("slack");
  const team = await screen.findByRole("region", {
    name: en["messenger.serviceTitle"],
  });
  expect(
    await within(team).findByRole("region", { name: en["messenger.apps"] }),
  ).toBeVisible();
  expect(
    screen.queryByRole("region", { name: "Dispact bot stand-in, selected" }),
  ).toBeNull();
});
