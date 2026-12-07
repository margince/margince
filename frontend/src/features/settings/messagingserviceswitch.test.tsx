/** @vitest-environment happy-dom */
import { en } from "../../i18n/en";
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { useMe } from "../../lib/session";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { MessagingServiceSwitch } from "./messagingserviceswitch";

afterEach(cleanup);

const ADMIN: GrantSpec = { channel_connection: ["read", "update", "delete"] };
const READER: GrantSpec = { channel_connection: ["read", "update"] };

// The rows a page passes in, drawn only once /me has answered, so a case about
// a missing control waits for the grants instead of passing before they load.
function GrantsAnswered() {
  return useMe().isSuccess ? <p>Grants answered</p> : null;
}

function show(allow: GrantSpec, routes: RouteMap) {
  installFetchStub({ "GET /me": meRoute(allow, { seat: "full" }), ...routes });
  render(
    <StoryProviders>
      <MessagingServiceSwitch>
        <GrantsAnswered />
      </MessagingServiceSwitch>
    </StoryProviders>,
  );
}

const actionsFor = (name: string) =>
  en["table.rowActions"].replace("{name}", name);

async function useThisServiceButton() {
  const button = await screen.findByRole("button", {
    name: en["messenger.useService"],
  });
  await waitFor(() => expect(button).toBeEnabled());
  return button;
}

it("uses the first service only after the dialog confirms it", async () => {
  const choices: unknown[] = [];
  let providers: string[] = [];
  show(ADMIN, {
    "GET /messenger/service": () => jsonResponse({ providers }),
    "PUT /messenger/service": (body) => {
      choices.push(body);
      providers = ["teams"];
      return jsonResponse({ providers, active_provider: "teams" });
    },
  });
  const user = userEvent.setup();
  const use = await useThisServiceButton();
  expect(
    screen.getByText(en["messenger.serviceLabelHelp"]),
  ).toBeInTheDocument();
  await user.click(
    screen.getByRole("combobox", { name: en["messenger.serviceLabel"] }),
  );
  await user.click(
    await screen.findByRole("option", { name: "Microsoft Teams" }),
  );
  await user.click(use);
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.useService"],
  });
  expect(choices).toEqual([]);
  expect(
    within(dialog).getByText(/Use Microsoft Teams for your company/),
  ).toBeVisible();
  await user.click(
    within(dialog).getByRole("button", { name: en["messenger.useService"] }),
  );
  await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(
    await screen.findByRole("heading", { name: "Microsoft Teams" }),
  ).toBeVisible();
  expect(screen.getByText(en["messenger.inUse"])).toBeVisible();
});

it("asks Slack's app type inside the dialog and holds the confirm until it is answered", async () => {
  const choices: unknown[] = [];
  show(ADMIN, {
    "GET /messenger/service": () => jsonResponse({ providers: [] }),
    "PUT /messenger/service": (body) => {
      choices.push(body);
      return jsonResponse({ providers: ["slack"], active_provider: "slack" });
    },
  });
  const user = userEvent.setup();
  const use = await useThisServiceButton();
  expect(
    screen.queryByRole("combobox", { name: en["channelProfile.distribution"] }),
  ).toBeNull();
  await user.click(
    screen.getByRole("combobox", { name: en["messenger.serviceLabel"] }),
  );
  await user.click(await screen.findByRole("option", { name: "Slack" }));
  await user.click(use);
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.useService"],
  });
  const confirm = within(dialog).getByRole("button", {
    name: en["messenger.useService"],
  });
  expect(confirm).toBeDisabled();
  await user.click(
    within(dialog).getByRole("combobox", {
      name: en["channelProfile.distribution"],
    }),
  );
  await user.click(
    await screen.findByRole("option", { name: en["channelProfile.internal"] }),
  );
  expect(confirm).toBeEnabled();
  await user.click(confirm);
  await waitFor(() =>
    expect(choices).toEqual([
      { provider: "slack", slack_distribution: "internal" },
    ]),
  );
});

it("changes the service from the row's menu through a dialog that picks the provider", async () => {
  const choices: unknown[] = [];
  show(ADMIN, {
    "GET /messenger/service": () =>
      jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
    "PUT /messenger/service": (body) => {
      choices.push(body);
      return jsonResponse({ providers: ["teams"], active_provider: "teams" });
    },
  });
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: actionsFor("Dispact") }),
  );
  await user.click(
    screen.getByRole("button", { name: en["messenger.switchService"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.switchService"],
  });
  const confirm = within(dialog).getByRole("button", {
    name: en["messenger.useService"],
  });
  expect(confirm).toBeDisabled();
  await user.click(
    within(dialog).getByRole("combobox", {
      name: en["messenger.serviceLabel"],
    }),
  );
  await user.click(
    await screen.findByRole("option", { name: "Microsoft Teams" }),
  );
  expect(confirm).toBeEnabled();
  await user.click(confirm);
  await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
});

it("disconnects the service of the row whose menu was opened", async () => {
  const disconnected: string[] = [];
  show(ADMIN, {
    "GET /messenger/service": () =>
      jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
    "DELETE /messenger/service/dispact": () => {
      disconnected.push("dispact");
      return new Response(null, { status: 204 });
    },
  });
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: actionsFor("Dispact") }),
  );
  await user.click(
    screen.getByRole("button", { name: en["messenger.disconnectService"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.disconnectService"],
  });
  expect(disconnected).toEqual([]);
  expect(
    within(dialog).getByText(en["messenger.disconnectServiceBody"]),
  ).toBeVisible();
  await user.click(
    within(dialog).getByRole("button", {
      name: en["messenger.disconnectService"],
    }),
  );
  await waitFor(() => expect(disconnected).toEqual(["dispact"]));
});

it("disconnects the left-over service, not the one in use, when two remain", async () => {
  const disconnected: string[] = [];
  const remove = (provider: string) => () => {
    disconnected.push(provider);
    return new Response(null, { status: 204 });
  };
  show(ADMIN, {
    "GET /messenger/service": () =>
      jsonResponse({
        providers: ["dispact", "slack"],
        active_provider: "dispact",
      }),
    "DELETE /messenger/service/dispact": remove("dispact"),
    "DELETE /messenger/service/slack": remove("slack"),
  });
  const user = userEvent.setup();
  expect(
    await screen.findByText(en["messenger.serviceConflict"]),
  ).toBeVisible();
  await user.click(
    await screen.findByRole("button", { name: actionsFor("Slack") }),
  );
  await user.click(
    screen.getByRole("button", { name: en["messenger.disconnectService"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.disconnectService"],
  });
  await user.click(
    within(dialog).getByRole("button", {
      name: en["messenger.disconnectService"],
    }),
  );
  await waitFor(() => expect(disconnected).toEqual(["slack"]));
});

it("shows a reader without the delete grant the service in use with no menu", async () => {
  show(READER, {
    "GET /messenger/service": () =>
      jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
  });
  await screen.findByText("Grants answered");
  expect(screen.getByRole("heading", { name: "Dispact" })).toBeVisible();
  expect(
    screen.queryByRole("button", { name: actionsFor("Dispact") }),
  ).toBeNull();
});

it("locks the first choice for a reader without the delete grant and says why", async () => {
  show(READER, {
    "GET /messenger/service": () => jsonResponse({ providers: [] }),
  });
  await screen.findByText("Grants answered");
  const use = await screen.findByRole("button", {
    name: en["messenger.useService"],
  });
  expect(use).toBeDisabled();
  expect(use).toHaveAccessibleDescription(en["channelInstall.adminRequired"]);
  expect(
    screen.getByRole("combobox", { name: en["messenger.serviceLabel"] }),
  ).toBeDisabled();
  expect(screen.getByText(en["messenger.chooseService"])).toBeVisible();
});

it("keeps the service and shows the refusal in the dialog when the change is refused", async () => {
  const choices: unknown[] = [];
  show(ADMIN, {
    "GET /messenger/service": () =>
      jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
    "PUT /messenger/service": (body) => {
      choices.push(body);
      return jsonResponse(
        { status: 403, code: "permission_denied", title: "Permission denied" },
        403,
      );
    },
  });
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: actionsFor("Dispact") }),
  );
  await user.click(
    screen.getByRole("button", { name: en["messenger.switchService"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["messenger.switchService"],
  });
  await user.click(
    within(dialog).getByRole("combobox", {
      name: en["messenger.serviceLabel"],
    }),
  );
  await user.click(
    await screen.findByRole("option", { name: "Microsoft Teams" }),
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["messenger.useService"] }),
  );
  await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
  expect(await within(dialog).findByRole("alert")).toBeVisible();
  expect(screen.getByRole("dialog")).toBe(dialog);
  expect(screen.getByRole("heading", { name: "Dispact" })).toBeInTheDocument();
});
