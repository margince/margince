/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../api/schema";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { OAuthAppDrawer } from "./oauth-app-drawer";

afterEach(cleanup);

type ConnectorApp = components["schemas"]["ConnectorApp"];
type MetaAppCheck = components["schemas"]["MetaAppCheckResult"];

const RETURN_URL =
  "https://api.example.test/v1/channel-connections/whatsapp/signup/callback";

function metaApp(configured: boolean): ConnectorApp {
  return {
    provider: "meta",
    configured,
    client_id: configured ? "4444333322221111" : "",
    config_id: configured ? "1234567890" : undefined,
    source: configured ? "stored" : "none",
    locks: [],
    redirect_uris: [{ purpose: "channel_connect", url: RETURN_URL }],
  };
}

const PASSED: MetaAppCheck = {
  appName: "Front desk messaging",
  lines: [
    { check: "app_secret", result: "passed" },
    { check: "webhook_messages", result: "passed" },
    { check: "webhook_smb_message_echoes", result: "passed" },
    { check: "signup_configuration", result: "at_first_signup" },
  ],
};

/** Mounts the Meta drawer over a stored or absent app. `stored` flips once a
 *  PUT lands, as the server's read would. */
function mount(
  options: Readonly<{ stored?: boolean; check?: MetaAppCheck }> = {},
) {
  let stored = options.stored ?? false;
  const calls: string[] = [];
  installFetchStub({
    "GET /me": meRoute({ capture_settings: ["read", "update"] }),
    "GET /installation/oauth-apps/meta": () => jsonResponse(metaApp(stored)),
    "PUT /installation/oauth-apps/meta": () => {
      calls.push("PUT");
      stored = true;
      return new Response(null, { status: 204 });
    },
    "POST /installation/oauth-apps/meta/check": () => {
      calls.push("check");
      return jsonResponse(options.check ?? PASSED);
    },
  });
  render(
    <StoryProviders>
      <OAuthAppDrawer provider="meta" open onClose={() => undefined} />
    </StoryProviders>,
  );
  return calls;
}

// The drawer's own steps: the unnamed list, not the check's named one. A
// title's first text is its words; a screen reader's state word follows.
function stepTitles(): string[] {
  return screen
    .getAllByRole("listitem")
    .filter((item) => item.classList.contains("checklist-step"))
    .filter((item) => item.closest("ol")?.getAttribute("aria-label") === null)
    .map(
      (item) =>
        item.querySelector(".checklist-title")?.firstChild?.textContent ?? "",
    );
}

describe("the Meta app drawer", () => {
  it("lists the steps in the order Meta asks for them, ending with the check", async () => {
    mount();
    await screen.findByText(en["oauthApp.drawer.meta.beforeTitle"]);
    expect(stepTitles()).toEqual([
      en["oauthApp.drawer.meta.beforeTitle"],
      en["oauthApp.drawer.meta.step1Title"],
      en["oauthApp.drawer.meta.loginTitle"],
      en["oauthApp.drawer.meta.signupTitle"],
      en["oauthApp.drawer.meta.webhookTitle"],
      en["oauthApp.drawer.meta.pasteTitle"],
      en["oauthApp.drawer.meta.checkTitle"],
    ]);
    expect(
      screen.getByText(en["oauthApp.drawer.meta.checkBody"]),
    ).toBeVisible();
  });

  it("asks for Meta's own App ID and App secret, and names the return address", async () => {
    mount();
    expect(
      await screen.findByRole("textbox", { name: en["oauthApp.appId"] }),
    ).toBeVisible();
    expect(screen.getByLabelText(en["oauthApp.appSecret"])).toBeVisible();
    expect(
      screen.queryByRole("textbox", { name: en["oauthApp.clientId"] }),
    ).toBeNull();
    expect(
      await screen.findByText(en["oauthApp.redirect.signup_return"]),
    ).toBeVisible();
    expect(
      screen.queryByText(en["oauthApp.redirect.channel_connect"]),
    ).toBeNull();
  });

  it("labels what the app unlocks, so the chip does not read as a button", async () => {
    mount();
    const unlocks = await screen.findByText(en["oauthApp.unlocks"]);
    expect(unlocks.parentElement).toHaveTextContent(
      `${en["oauthApp.unlocks"]}${en["oauthApp.unlock.whatsapp"]}`,
    );
  });

  it("stays open after a save and shows what Meta confirmed", async () => {
    const calls = mount();
    const user = userEvent.setup();
    // The fields stay locked until the reader's grants are known.
    const appId = await screen.findByRole<HTMLInputElement>("textbox", {
      name: en["oauthApp.appId"],
    });
    await waitFor(() => expect(appId.disabled).toBe(false));
    await user.type(appId, "4444333322221111");
    await user.type(screen.getByLabelText(en["oauthApp.appSecret"]), "s3cret");
    await user.type(
      screen.getByRole("textbox", { name: en["oauthApp.configId"] }),
      "1234567890",
    );
    await user.click(
      screen.getByRole("button", { name: en["oauthApp.meta.save"] }),
    );

    const lines = await screen.findByRole("list", {
      name: en["oauthApp.metaCheck.label"],
    });
    expect(
      within(lines).getByText(en["oauthApp.metaCheck.pairPassed"]),
    ).toBeVisible();
    expect(
      within(lines).getByText("App name: “Front desk messaging”"),
    ).toBeVisible();
    expect(calls).toEqual(["PUT", "check"]);
    expect(screen.getByLabelText(en["oauthApp.appSecret"])).toHaveValue("");
    // The footer's Cancel turns into Close; the drawer's own X is named Close too.
    expect(
      screen.getByText(en["common.close"], { selector: "button" }),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["create.cancel"] }),
    ).not.toBeInTheDocument();
  });

  it("checks a stored app as soon as it opens", async () => {
    const calls = mount({ stored: true });
    expect(
      await screen.findByRole("list", { name: en["oauthApp.metaCheck.label"] }),
    ).toBeVisible();
    expect(calls).toEqual(["check"]);
  });
});
