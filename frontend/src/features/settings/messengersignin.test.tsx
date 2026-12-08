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

it.each([
  ["needs_consent", false, "messenger.appMissing"],
  ["needs_consent", true, "messenger.appReady"],
  ["connected", true, "messenger.appReady"],
  ["connected", false, "messenger.appMissing"],
] as const)(
  "a Dispact member who is %s, app set up %s, reads %s once",
  async (state, configured, line) => {
    installFetchStub({
      "GET /me": meRoute({}, { seat: "full" }),
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
      "GET /messenger/dispact/identity": () => jsonResponse({ state }),
      "GET /messenger/dispact/setup": () =>
        jsonResponse({
          provider: "dispact",
          configured,
          participant_scopes: [],
        }),
    });
    render(
      <StoryProviders>
        <MessengerSignIn />
      </StoryProviders>,
    );
    if (state === "connected") {
      await screen.findByRole("button", { name: en["messenger.disconnect"] });
    }
    expect(await screen.findAllByText(en[line])).toHaveLength(1);
  },
);

it("tells a Teams member only whether the app is ready, never the company setup", async () => {
  const callback = "https://api.example.test/v1/messenger/teams/callback";
  installFetchStub({
    "GET /me": meRoute({}, { seat: "full" }),
    "GET /messenger/service": () =>
      jsonResponse({ providers: ["teams"], active_provider: "teams" }),
    "GET /messenger/teams/identity": () =>
      jsonResponse({ state: "needs_consent" }),
    "GET /messenger/teams/setup": () =>
      jsonResponse({
        provider: "teams",
        configured: true,
        callback_url: callback,
        participant_scopes: ["Chat.ReadWrite", "ChatMessage.Send"],
        max_group_recipients: 10,
      }),
  });
  render(
    <StoryProviders>
      <MessengerSignIn />
    </StoryProviders>,
  );
  expect(await screen.findByText(en["messenger.appReady"])).toBeVisible();
  expect(screen.queryByText(en["messenger.setupDetails"])).toBeNull();
  expect(screen.queryByText("Chat.ReadWrite")).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["oauthApp.copy"] }),
  ).toBeNull();
  expect(document.body.textContent).not.toContain("Entra");
  expect(document.body.textContent).not.toContain(callback);
});
