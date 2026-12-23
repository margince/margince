/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import type { ReactNode } from "react";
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

function show(provider: "dispact" | "slack", addCustomerChannel?: ReactNode) {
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
        dispactBot={(setUpFacts) => (
          <section
            aria-label={`Dispact bot stand-in, ${setUpFacts ? "selected" : "left over"}`}
          />
        )}
        customerPanels={<section aria-label="Customer panels stand-in" />}
        addCustomerChannel={addCustomerChannel}
      />
    </StoryProviders>,
  );
}

it("draws the Dispact bot inside the company service card and the customer panels in their own group", async () => {
  show("dispact");
  const team = await screen.findByRole("region", {
    name: en["messenger.serviceTitle"],
  });
  const service = within(team).getByRole("region", {
    name: en["messenger.serviceChoice"],
  });
  expect(
    await within(service).findByRole("region", {
      name: "Dispact bot stand-in, selected",
    }),
  ).toBeVisible();
  const customer = screen.getByRole("region", {
    name: en["messenger.customerGroup"],
  });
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
    within(
      within(team).getByRole("region", { name: en["messenger.serviceChoice"] }),
    ).getByRole("region", { name: "Dispact bot stand-in, left over" }),
  ).toBeVisible();
  expect(
    screen.queryByRole("region", { name: "Dispact bot stand-in, selected" }),
  ).toBeNull();
});

it("puts Add customer channel on the customer group only", async () => {
  show("dispact", <button type="button">{en["addChannel.open"]}</button>);
  const customer = await screen.findByRole("region", {
    name: en["messenger.customerGroup"],
  });
  const team = screen.getByRole("region", {
    name: en["messenger.serviceTitle"],
  });
  expect(
    within(customer).getByRole("button", { name: en["addChannel.open"] }),
  ).toBeVisible();
  expect(
    within(team).queryByRole("button", { name: en["addChannel.open"] }),
  ).toBeNull();
});

it("puts Expand all on the team group, and it turns into Collapse all", async () => {
  show("dispact");
  const team = await screen.findByRole("region", {
    name: en["messenger.serviceTitle"],
  });
  fireEvent.click(
    within(team).getByRole("button", { name: en["messenger.expandAll"] }),
  );
  expect(
    within(team).getByRole("button", { name: en["messenger.collapseAll"] }),
  ).toBeVisible();
});
