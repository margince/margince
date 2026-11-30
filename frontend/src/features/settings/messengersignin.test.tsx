/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { MessengerSignIn } from "./messengersignin";

afterEach(cleanup);

function show(
  service: unknown,
  grants: Parameters<typeof meRoute>[0] = {},
  state = "needs_consent",
) {
  installFetchStub({
    "GET /me": meRoute(grants, { seat: "full" }),
    "GET /messenger/service": () => jsonResponse(service),
    "GET /messenger/dispact/identity": () => jsonResponse({ state }),
    "GET /messenger/dispact/setup": () =>
      jsonResponse({
        provider: "dispact",
        configured: true,
        participant_scopes: [],
      }),
  });
  render(
    <StoryProviders>
      <MessengerSignIn />
    </StoryProviders>,
  );
}

it("offers a member the sign-in to the company service without any setup control", async () => {
  show({ providers: ["dispact"], active_provider: "dispact" });
  expect(await screen.findByText(en["messenger.signInHelp"])).toBeVisible();
  expect(
    screen.queryByRole("button", { name: en["messenger.companySetup"] }),
  ).toBeNull();
});

it("points an administrator to the company setup", async () => {
  show(
    { providers: ["dispact"], active_provider: "dispact" },
    { channel_connection: ["read", "create", "update", "delete"] },
  );
  expect(
    await screen.findByRole("button", { name: en["messenger.companySetup"] }),
  ).toBeVisible();
});

it("says no service is chosen yet", async () => {
  show({ providers: [] });
  expect(
    await screen.findByText(en["messenger.signInNoService"]),
  ).toBeVisible();
});

it("offers the only connected service when none is chosen", async () => {
  show({ providers: ["dispact"] });
  expect(await screen.findByText(en["messenger.signInHelp"])).toBeVisible();
});

it("offers no sign-in while two services are connected and none is chosen", async () => {
  show({ providers: ["dispact", "slack"] });
  expect(
    await screen.findByText(en["messenger.signInNoService"]),
  ).toBeVisible();
  expect(screen.queryByText(en["messenger.signInHelp"])).toBeNull();
});

it("shows the company setup shortcut exactly when the Integrations page opens", async () => {
  show(
    { providers: ["dispact"], active_provider: "dispact" },
    { capture_settings: ["read", "update"] },
  );
  expect(await screen.findByText(en["messenger.signInHelp"])).toBeVisible();
  expect(
    screen.queryByRole("button", { name: en["messenger.companySetup"] }),
  ).toBeNull();
});
