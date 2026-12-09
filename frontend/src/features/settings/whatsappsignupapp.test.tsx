/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { ProviderList } from "../../design-system/providerrow";
import { en } from "../../i18n/en";
import { useMe } from "../../lib/session";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WhatsAppSignupAppRow } from "./whatsappsignupapp";

afterEach(cleanup);

// Drawn once /me has answered, so a refusal is read from the grants and not
// from the moment before they load.
function GrantsAnswered() {
  return useMe().isSuccess ? <p>Grants answered</p> : null;
}

function show(allow: GrantSpec) {
  const calls: string[] = [];
  installFetchStub({
    "GET /me": meRoute(allow, { seat: "full" }),
    "GET /installation/oauth-apps/meta": () => {
      calls.push("GET /installation/oauth-apps/meta");
      return jsonResponse({
        provider: "meta",
        configured: false,
        client_id: "",
        source: "none",
        locks: [],
        redirect_uris: [],
      });
    },
  });
  render(
    <StoryProviders>
      {/* The WhatsApp card's list, under its h3 panel title. */}
      <ProviderList headingLevel="h4">
        <WhatsAppSignupAppRow />
      </ProviderList>
      <GrantsAnswered />
    </StoryProviders>,
  );
  return calls;
}

it("draws the Meta app as a row headed at its list's level and lets a manager set it up", async () => {
  show({ capture_settings: ["read", "update"] });
  expect(
    await screen.findByRole("heading", { name: en["oauthApp.meta.title"] }),
  ).toBeVisible();
  expect(screen.getAllByRole("heading")).toHaveLength(1);
  expect(
    screen.getByRole("heading", { name: en["oauthApp.meta.title"], level: 4 }),
  ).toBeVisible();
  const setUp = await screen.findByRole("button", {
    name: en["oauthApp.meta.setUp"],
  });
  await waitFor(() => expect(setUp).toBeEnabled());
  expect(screen.queryByText(en["oauthApp.noWriteReason"])).toBeNull();
  await userEvent.setup().click(setUp);
  expect(
    await screen.findByRole("dialog", {
      name: en["oauthApp.drawer.meta.title"],
    }),
  ).toBeVisible();
});

it("refuses the Meta app setup to a reader without the settings grant and says why", async () => {
  show({ capture_settings: ["read"] });
  await screen.findByText("Grants answered");
  const setUp = await screen.findByRole("button", {
    name: en["oauthApp.meta.setUp"],
  });
  expect(setUp).toBeDisabled();
  expect(setUp).toHaveAccessibleDescription(en["oauthApp.noWriteReason"]);
  expect(screen.getByText(en["oauthApp.noWriteReason"])).toBeVisible();
});

it("withholds the Meta app from a reader without the settings read, and never asks for it", async () => {
  const calls = show({ channel_connection: ["read"] });
  await screen.findByText("Grants answered");
  expect(
    screen.getByRole("heading", { name: en["oauthApp.meta.title"] }),
  ).toBeVisible();
  expect(screen.getByText(en["state.withheld"])).toBeVisible();
  expect(screen.queryByRole("button")).toBeNull();
  expect(calls).toEqual([]);
});
