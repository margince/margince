/** @vitest-environment happy-dom */
import { takesPress } from "../../design-system/pressable";
import { en } from "../../i18n/en";
import "@testing-library/jest-dom/vitest";
import type { QueryClient } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { MESSENGER_PROVIDERS } from "../../lib/messagingproviders";
import { useMe } from "../../lib/session";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import { MessagingServiceSwitch } from "./messagingserviceswitch";

afterEach(cleanup);

const ADMIN: GrantSpec = { channel_connection: ["read", "update", "delete"] };
const READER: GrantSpec = { channel_connection: ["read", "update"] };

// The rows a page passes in, drawn only once /me has answered. A case about a
// missing control then waits for the grants rather than passing before them.
function GrantsAnswered() {
  return useMe().isSuccess ? <p>Grants answered</p> : null;
}

function show(allow: GrantSpec, routes: RouteMap, client?: QueryClient) {
  installFetchStub({ "GET /me": meRoute(allow, { seat: "full" }), ...routes });
  render(
    <StoryProviders client={client}>
      <MessagingServiceSwitch>
        <GrantsAnswered />
      </MessagingServiceSwitch>
    </StoryProviders>,
  );
}

// The picker's label for Teams, read from the list the picker draws.
const TEAMS =
  MESSENGER_PROVIDERS.find((item) => item.value === "teams")?.label ?? "teams";

const fill = (text: string, name: string) => text.replace("{name}", name);
const actionsFor = (name: string) => fill(en["table.rowActions"], name);

async function openChooser(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", {
      name: en["messenger.chooseServiceCta"],
    }),
  );
  return screen.findByRole("dialog", {
    name: en["messenger.chooseServiceCta"],
  });
}

async function openChange(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: actionsFor("Dispact") }),
  );
  await user.click(
    screen.getByRole("button", { name: en["messenger.switchService"] }),
  );
  return screen.findByRole("dialog", {
    name: fill(en["messenger.useServiceTitle"], "Dispact"),
  });
}

const picker = (dialog: HTMLElement) =>
  within(dialog).getByRole("combobox", { name: en["messenger.serviceLabel"] });

const confirmOf = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: en["messenger.useService"] });

describe("with no service chosen", () => {
  it("hands focus to the card's title when a grant refresh took the Choose service button", async () => {
    const client = storyQueryClient();
    let revoked = false;
    show(
      ADMIN,
      {
        "GET /messenger/service": () => jsonResponse({ providers: [] }),
        "GET /me": () => meRoute(revoked ? READER : ADMIN, { seat: "full" })(),
      },
      client,
    );
    const user = userEvent.setup();
    const dialog = await openChooser(user);
    revoked = true;
    await client.invalidateQueries({ queryKey: ["me"] });
    const choose = { name: en["messenger.chooseServiceCta"], hidden: true };
    await waitFor(() =>
      expect(
        screen
          .queryAllByRole("button", choose)
          .filter((b) => !dialog.contains(b)),
      ).toHaveLength(0),
    );
    await user.click(
      within(dialog).getByRole("button", { name: en["create.cancel"] }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
      ).toHaveFocus(),
    );
  });

  it("shows a Not set up row whose Choose service is the only way to pick", async () => {
    show(ADMIN, {
      "GET /messenger/service": () => jsonResponse({ providers: [] }),
    });
    expect(
      await screen.findByRole("heading", {
        name: en["messenger.serviceLabel"],
      }),
    ).toBeVisible();
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    expect(
      screen.getByText(en["messenger.serviceLabelHelp"]),
    ).toBeInTheDocument();
    expect(
      await screen.findByRole("button", {
        name: en["messenger.chooseServiceCta"],
      }),
    ).toBeEnabled();
    expect(screen.queryByRole("combobox")).toBeNull();
  });

  it("tells a reader without the delete grant that an administrator chooses, with no button", async () => {
    show(READER, {
      "GET /messenger/service": () => jsonResponse({ providers: [] }),
    });
    await screen.findByText("Grants answered");
    expect(
      await screen.findByText(en["messenger.adminChoosesService"]),
    ).toBeVisible();
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["messenger.chooseServiceCta"] }),
    ).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
  });

  it("refuses the confirm until a service is picked, then uses it only once confirmed", async () => {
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
    const dialog = await openChooser(user);
    expect(picker(dialog)).toHaveTextContent(en["messenger.pickService"]);
    expect(confirmOf(dialog)).toHaveAttribute("aria-disabled", "true");
    expect(confirmOf(dialog)).toHaveAccessibleDescription(
      en["messenger.pickService"],
    );
    await pickOption(user, picker(dialog), TEAMS);
    expect(
      within(dialog).getByRole("heading", {
        name: fill(en["messenger.useServiceTitle"], TEAMS),
      }),
    ).toBeVisible();
    expect(
      within(dialog).getByText(fill(en["messenger.firstServiceBody"], TEAMS)),
    ).toBeVisible();
    expect(confirmOf(dialog)).toHaveClass("btn-primary");
    expect(choices).toEqual([]);
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByRole("heading", { name: TEAMS })).toBeVisible();
    expect(screen.getByText(en["messenger.inUse"])).toBeVisible();
  });

  it("asks Slack's app type in the dialog and holds the confirm until it is answered", async () => {
    const choices: unknown[] = [];
    show(ADMIN, {
      "GET /messenger/service": () => jsonResponse({ providers: [] }),
      "PUT /messenger/service": (body) => {
        choices.push(body);
        return jsonResponse({ providers: ["slack"], active_provider: "slack" });
      },
    });
    const user = userEvent.setup();
    const dialog = await openChooser(user);
    expect(
      within(dialog).queryByRole("combobox", {
        name: en["channelProfile.distribution"],
      }),
    ).toBeNull();
    await pickOption(user, picker(dialog), "Slack");
    expect(confirmOf(dialog)).toHaveAttribute("aria-disabled", "true");
    expect(confirmOf(dialog)).toHaveAccessibleDescription(
      en["messenger.chooseSlackPlan"],
    );
    await pickOption(
      user,
      within(dialog).getByRole("combobox", {
        name: en["channelProfile.distribution"],
      }),
      en["channelProfile.internal"],
    );
    expect(takesPress(confirmOf(dialog))).toBe(true);
    await user.click(confirmOf(dialog));
    await waitFor(() =>
      expect(choices).toEqual([
        { provider: "slack", slack_distribution: "internal" },
      ]),
    );
  });

  it("forgets the picked service on Cancel and hands focus back to Choose service", async () => {
    const choices: unknown[] = [];
    show(ADMIN, {
      "GET /messenger/service": () => jsonResponse({ providers: [] }),
      "PUT /messenger/service": (body) => {
        choices.push(body);
        return jsonResponse({ providers: [] });
      },
    });
    const user = userEvent.setup();
    const first = await openChooser(user);
    await pickOption(user, picker(first), TEAMS);
    await user.click(
      within(first).getByRole("button", { name: en["create.cancel"] }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const opener = screen.getByRole("button", {
      name: en["messenger.chooseServiceCta"],
    });
    await waitFor(() => expect(opener).toHaveFocus());
    expect(choices).toEqual([]);
    const again = await openChooser(user);
    expect(picker(again)).toHaveTextContent(en["messenger.pickService"]);
    expect(confirmOf(again)).toHaveAttribute("aria-disabled", "true");
  });

  it("starts empty again once a confirmed choice is disconnected", async () => {
    let inUse: string[] = [];
    const choices: unknown[] = [];
    show(ADMIN, {
      "GET /messenger/service": () =>
        jsonResponse({ providers: inUse, active_provider: inUse[0] }),
      "PUT /messenger/service": (body) => {
        choices.push(body);
        inUse = ["teams"];
        return new Response(null, { status: 204 });
      },
      "DELETE /messenger/service/teams": () => {
        inUse = [];
        return new Response(null, { status: 204 });
      },
    });
    const user = userEvent.setup();
    const first = await openChooser(user);
    await pickOption(user, picker(first), TEAMS);
    await user.click(confirmOf(first));
    await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
    await user.click(
      await screen.findByRole("button", { name: actionsFor(TEAMS) }),
    );
    await user.click(
      screen.getByRole("button", { name: en["messenger.disconnectService"] }),
    );
    const leave = await screen.findByRole("dialog", {
      name: en["messenger.disconnectService"],
    });
    await user.click(
      within(leave).getByRole("button", {
        name: en["messenger.disconnectService"],
      }),
    );
    const again = await openChooser(user);
    expect(picker(again)).toHaveTextContent(en["messenger.pickService"]);
  });

  it("offers no first choice from an empty list a later read failed to confirm", async () => {
    const client = storyQueryClient();
    let failing = false;
    show(
      ADMIN,
      {
        "GET /messenger/service": () =>
          failing
            ? jsonResponse({ status: 500, title: "Server error" }, 500)
            : jsonResponse({ providers: [] }),
      },
      client,
    );
    const choose = en["messenger.chooseServiceCta"];
    expect(await screen.findByRole("button", { name: choose })).toBeVisible();
    failing = true;
    await client.invalidateQueries({ queryKey: ["messenger-service"] });
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    expect(screen.queryByRole("button", { name: choose })).toBeNull();
  });

  it("focuses the card's title once a first choice is confirmed", async () => {
    show(ADMIN, {
      "GET /messenger/service": () => jsonResponse({ providers: [] }),
      "PUT /messenger/service": () =>
        jsonResponse({ providers: ["teams"], active_provider: "teams" }),
    });
    const user = userEvent.setup();
    const dialog = await openChooser(user);
    await pickOption(user, picker(dialog), TEAMS);
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
      ).toHaveFocus(),
    );
  });
});

describe("with one service in use", () => {
  const dispact = () =>
    jsonResponse({ providers: ["dispact"], active_provider: "dispact" });

  it("opens Change service on the service in use and refuses to choose it again", async () => {
    const choices: unknown[] = [];
    show(ADMIN, {
      "GET /messenger/service": dispact,
      "PUT /messenger/service": (body) => {
        choices.push(body);
        return jsonResponse({ providers: ["teams"], active_provider: "teams" });
      },
    });
    const user = userEvent.setup();
    const dialog = await openChange(user);
    expect(picker(dialog)).toHaveTextContent("Dispact");
    expect(confirmOf(dialog)).toHaveAttribute("aria-disabled", "true");
    expect(confirmOf(dialog)).toHaveAccessibleDescription(
      fill(en["messenger.alreadyInUse"], "Dispact"),
    );
    await pickOption(user, picker(dialog), TEAMS);
    expect(
      within(dialog).getByText(fill(en["messenger.switchServiceBody"], TEAMS)),
    ).toBeVisible();
    expect(takesPress(confirmOf(dialog))).toBe(true);
    expect(confirmOf(dialog)).toHaveClass("btn-danger");
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
  });

  it("keeps the service and shows the refusal in the dialog when the change is refused", async () => {
    const choices: unknown[] = [];
    show(ADMIN, {
      "GET /messenger/service": dispact,
      "PUT /messenger/service": (body) => {
        choices.push(body);
        return jsonResponse(
          {
            status: 403,
            code: "permission_denied",
            title: "Permission denied",
          },
          403,
        );
      },
    });
    const user = userEvent.setup();
    const dialog = await openChange(user);
    await pickOption(user, picker(dialog), TEAMS);
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(choices).toEqual([{ provider: "teams" }]));
    expect(await within(dialog).findByRole("alert")).toBeVisible();
    expect(screen.getByRole("dialog")).toBe(dialog);
    expect(
      screen.getByRole("heading", { name: "Dispact" }),
    ).toBeInTheDocument();
  });

  it("returns focus to the card's title once a change from a row's menu is confirmed", async () => {
    show(ADMIN, {
      "GET /messenger/service": dispact,
      "PUT /messenger/service": () =>
        jsonResponse({ providers: ["teams"], active_provider: "teams" }),
    });
    const user = userEvent.setup();
    const dialog = await openChange(user);
    await pickOption(user, picker(dialog), TEAMS);
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
      ).toHaveFocus(),
    );
  });

  it("returns focus to the row's menu when the change is cancelled", async () => {
    show(ADMIN, { "GET /messenger/service": dispact });
    const user = userEvent.setup();
    const dialog = await openChange(user);
    await user.click(
      within(dialog).getByRole("button", { name: en["create.cancel"] }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: actionsFor("Dispact") }),
      ).toHaveFocus(),
    );
  });

  it("disconnects the service of the row whose menu was opened", async () => {
    const disconnected: string[] = [];
    show(ADMIN, {
      "GET /messenger/service": dispact,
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
    expect(within(dialog).queryByRole("combobox")).toBeNull();
    await user.click(
      within(dialog).getByRole("button", {
        name: en["messenger.disconnectService"],
      }),
    );
    await waitFor(() => expect(disconnected).toEqual(["dispact"]));
  });

  it("shows a reader without the delete grant the service in use with no menu", async () => {
    show(READER, { "GET /messenger/service": dispact });
    await screen.findByText("Grants answered");
    expect(screen.getByRole("heading", { name: "Dispact" })).toBeVisible();
    expect(
      screen.queryByRole("button", { name: actionsFor("Dispact") }),
    ).toBeNull();
    expect(screen.getByText(en["messenger.adminChoosesService"])).toBeVisible();
  });
});

describe("with two services in use", () => {
  const conflict = (writes: unknown[]) => ({
    "GET /messenger/service": () =>
      jsonResponse({
        providers: ["dispact", "slack"],
        active_provider: "dispact",
      }),
    "PUT /messenger/service": (body: unknown) => {
      writes.push(body);
      return jsonResponse({ providers: ["slack"], active_provider: "slack" });
    },
    "DELETE /messenger/service/dispact": () => {
      writes.push("delete dispact");
      return new Response(null, { status: 204 });
    },
    "DELETE /messenger/service/slack": () => {
      writes.push("delete slack");
      return new Response(null, { status: 204 });
    },
  });

  it("warns that several are connected and marks each row In use with a Keep verb", async () => {
    show(ADMIN, conflict([]));
    const warning = await screen.findByText(
      en["messenger.serviceConflictTitle"],
    );
    expect(warning.closest(".callout")).toHaveClass("callout-warning");
    expect(screen.getByText(en["messenger.serviceConflict"])).toBeVisible();
    const badges = screen.getAllByText(en["messenger.inUse"]);
    expect(badges).toHaveLength(2);
    for (const badge of badges)
      expect(badge.closest(".badge")).toHaveClass("badge-warning");
    for (const name of ["Dispact", "Slack"])
      expect(
        await screen.findByRole("button", {
          name: fill(en["messenger.keepService"], name),
        }),
      ).toBeVisible();
  });

  it("draws no Not set up row beside the services in conflict", async () => {
    // No service is the active one while two are connected.
    show(ADMIN, {
      ...conflict([]),
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact", "slack"] }),
    });
    await screen.findByText(en["messenger.serviceConflictTitle"]);
    expect(screen.getAllByText(en["messenger.inUse"])).toHaveLength(2);
    expect(screen.queryByText(en["connectors.tile.notSetUp"])).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["messenger.chooseServiceCta"] }),
    ).toBeNull();
  });

  it("hands focus to the card's title when another admin resolved the conflict a Keep dialog answered", async () => {
    const client = storyQueryClient();
    let resolved = false;
    show(
      ADMIN,
      {
        ...conflict([]),
        "GET /messenger/service": () =>
          jsonResponse(
            resolved
              ? { providers: ["dispact"], active_provider: "dispact" }
              : { providers: ["dispact", "slack"] },
          ),
      },
      client,
    );
    const user = userEvent.setup();
    const keep = fill(en["messenger.keepService"], "Dispact");
    await user.click(await screen.findByRole("button", { name: keep }));
    const dialog = await screen.findByRole("dialog");
    resolved = true;
    await client.invalidateQueries({ queryKey: ["messenger-service"] });
    // The Dispact row stays, but its Keep button went with the conflict.
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: keep, hidden: true }),
      ).toBeNull(),
    );
    await user.click(
      within(dialog).getByRole("button", { name: en["create.cancel"] }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
      ).toHaveFocus(),
    );
  });

  it("keeps the row's own service from its Keep verb", async () => {
    const writes: unknown[] = [];
    show(ADMIN, conflict(writes));
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: fill(en["messenger.keepService"], "Dispact"),
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: fill(en["messenger.useServiceTitle"], "Dispact"),
    });
    expect(picker(dialog)).toHaveTextContent("Dispact");
    expect(
      within(dialog).getByText(
        fill(en["messenger.switchServiceBody"], "Dispact"),
      ),
    ).toBeVisible();
    expect(takesPress(confirmOf(dialog))).toBe(true);
    await user.click(confirmOf(dialog));
    await waitFor(() => expect(writes).toEqual([{ provider: "dispact" }]));
  });

  it("asks Slack's app type before keeping Slack", async () => {
    const writes: unknown[] = [];
    show(ADMIN, conflict(writes));
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: fill(en["messenger.keepService"], "Slack"),
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: fill(en["messenger.useServiceTitle"], "Slack"),
    });
    expect(confirmOf(dialog)).toHaveAccessibleDescription(
      en["messenger.chooseSlackPlan"],
    );
    await pickOption(
      user,
      within(dialog).getByRole("combobox", {
        name: en["channelProfile.distribution"],
      }),
      en["channelProfile.internal"],
    );
    await user.click(confirmOf(dialog));
    await waitFor(() =>
      expect(writes).toEqual([
        { provider: "slack", slack_distribution: "internal" },
      ]),
    );
  });

  it("offers only Disconnect service in the selected service's menu", async () => {
    show(ADMIN, conflict([]));
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: actionsFor("Dispact") }),
    );
    expect(
      await screen.findByRole("button", {
        name: en["messenger.disconnectService"],
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["messenger.switchService"] }),
    ).toBeNull();
  });

  // The server refuses to disconnect any service but the selected one.
  it("gives a left-over service only its Keep verb", async () => {
    show(ADMIN, conflict([]));
    expect(
      await screen.findByRole("button", {
        name: fill(en["messenger.keepService"], "Slack"),
      }),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", { name: actionsFor("Slack") }),
    ).toBeNull();
  });

  it("offers Disconnect on every row while no service is selected", async () => {
    show(ADMIN, {
      ...conflict([]),
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact", "slack"] }),
    });
    for (const name of ["Dispact", "Slack"])
      expect(
        await screen.findByRole("button", { name: actionsFor(name) }),
      ).toBeVisible();
  });

  it("disconnects the selected service from its row's menu", async () => {
    const writes: unknown[] = [];
    show(ADMIN, conflict(writes));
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
    await user.click(
      within(dialog).getByRole("button", {
        name: en["messenger.disconnectService"],
      }),
    );
    await waitFor(() => expect(writes).toEqual(["delete dispact"]));
  });
});

it("keeps the rows a page passes in when the read of the service fails", async () => {
  show(ADMIN, {
    "GET /messenger/service": () =>
      jsonResponse(
        {
          status: 503,
          code: "service_unavailable",
          title: "Service unavailable",
        },
        503,
      ),
  });
  expect(
    await screen.findByRole("button", { name: en["common.retry"] }),
  ).toBeVisible();
  expect(await screen.findByText("Grants answered")).toBeVisible();
  expect(
    screen.queryByRole("button", { name: en["messenger.chooseServiceCta"] }),
  ).toBeNull();
});

it("takes the service rows away when a refresh is refused", async () => {
  const client = storyQueryClient();
  let refused = false;
  show(
    ADMIN,
    {
      "GET /messenger/service": () =>
        refused
          ? jsonResponse(
              { status: 403, code: "permission_denied", title: "Forbidden" },
              403,
            )
          : jsonResponse({
              providers: ["dispact"],
              active_provider: "dispact",
            }),
    },
    client,
  );
  expect(
    await screen.findByRole("button", { name: actionsFor("Dispact") }),
  ).toBeVisible();
  refused = true;
  await client.invalidateQueries({ queryKey: ["messenger-service"] });
  expect(await screen.findByRole("alert")).toBeVisible();
  expect(screen.queryByRole("heading", { name: "Dispact" })).toBeNull();
  expect(screen.queryByText(en["messenger.inUse"])).toBeNull();
  expect(screen.getByText("Grants answered")).toBeVisible();
});

it("hands focus to the card's title when a refused refresh took the row that opened the dialog", async () => {
  const client = storyQueryClient();
  let refused = false;
  show(
    ADMIN,
    {
      "GET /messenger/service": () =>
        refused
          ? jsonResponse(
              { status: 403, code: "permission_denied", title: "Forbidden" },
              403,
            )
          : jsonResponse({
              providers: ["dispact"],
              active_provider: "dispact",
            }),
    },
    client,
  );
  const user = userEvent.setup();
  const dialog = await openChange(user);
  refused = true;
  await client.invalidateQueries({ queryKey: ["messenger-service"] });
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: actionsFor("Dispact") }),
    ).toBeNull(),
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
    ).toHaveFocus(),
  );
});

it("hands focus to the card's title when another admin's change took the row that opened the dialog", async () => {
  const client = storyQueryClient();
  let gone = false;
  show(
    ADMIN,
    {
      "GET /messenger/service": () =>
        jsonResponse(
          gone
            ? { providers: [] }
            : { providers: ["dispact"], active_provider: "dispact" },
        ),
    },
    client,
  );
  const user = userEvent.setup();
  const dialog = await openChange(user);
  gone = true;
  await client.invalidateQueries({ queryKey: ["messenger-service"] });
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: actionsFor("Dispact") }),
    ).toBeNull(),
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("heading", { name: en["messenger.serviceChoice"] }),
    ).toHaveFocus(),
  );
});
