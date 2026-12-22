// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { pickOption } from "../design-system/select-testing";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  refuseUnrouted,
  StoryProviders,
} from "../testing/story-utils";
import { ChannelSyncSettings } from "./channelsyncsettings";
import { MessengerStory } from "./messenger/messenger.stories.testkit";
import {
  messengerContext,
  messengerScope,
} from "./messenger/messenger.testkit";

const record = "018f3a1b-0000-7000-8000-00000000a001";
const link = "018f3a1b-0000-7000-8000-00000000a002";
const channel: components["schemas"]["ChannelLink"] = {
  id: link,
  provider: "slack",
  channel_slug: "C_ONE",
  channel_name: "Pilot",
  channel_url: "https://fixture.slack.com/archives/C_ONE",
  verbosity: "important",
  status: "active",
  send_crm_updates: false,
  created_at: "2026-06-01T00:00:00Z",
};
const preview: components["schemas"]["ChannelDeliveryPreview"] = {
  link_id: link,
  version: 7,
  provider: "slack",
  workspace: "Sales team",
  channel_name: "Pilot",
  audience: [{ id: "U_REP", name: "Rita Rep" }],
  overview_text: "*Pilot*\nOwner <@rep@example.test|Rita Rep>",
  update_text: "Legal has not approved the agreement.",
  pending_updates: 1,
  excluded_updates: 0,
  verbosity: "important",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function mount(answer = preview, shown = channel) {
  const patch = vi.fn((_body: unknown) =>
    jsonResponse({
      state: "linked",
      link: { ...channel, send_crm_updates: true },
    }),
  );
  installFetchStub(
    {
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /channel-links/deal/${record}/delivery-preview`]: () =>
        jsonResponse(answer),
      [`PATCH /channel-links/deal/${record}`]: patch,
    },
    refuseUnrouted,
  );
  render(
    <StoryProviders>
      <ChannelSyncSettings
        channel={shown}
        recordType="deal"
        recordId={record}
        onClose={() => {}}
        onSaved={() => {}}
      >
        {null}
      </ChannelSyncSettings>
    </StoryProviders>,
  );
  return patch;
}

it("requires review of the actual audience and content before enabling outgoing sync", async () => {
  const patch = mount();
  fireEvent.click(
    screen.getByRole("switch", { name: en["channelLink.postDirection"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  await within(dialog).findByText("Legal has not approved the agreement.");
  expect(within(dialog).getByText(/Sales team/)).toBeVisible();
  expect(within(dialog).getAllByText("Rita Rep").length).toBeGreaterThan(0);
  expect(dialog).not.toHaveTextContent("<@rep@example.test");
  expect(patch).not.toHaveBeenCalled();
  fireEvent.click(
    within(dialog).getByRole("button", { name: en["channelPreview.enable"] }),
  );
  await waitFor(() =>
    expect(patch.mock.calls[0]?.[0]).toEqual({
      send_crm_updates: true,
      expected_link_id: link,
      expected_version: 7,
    }),
  );
});

it("refuses an audience preview for a replaced channel association", async () => {
  const patch = mount({ ...preview, link_id: record });
  fireEvent.click(
    screen.getByRole("switch", { name: en["channelLink.postDirection"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  await within(dialog).findByText(en["channelDelivery.linkChanged"]);
  expect(
    within(dialog).getByRole("button", { name: en["channelPreview.enable"] }),
  ).toBeDisabled();
  expect(patch).not.toHaveBeenCalled();
});

const linkId = "018f3a1b-0000-7000-8000-00000000c002";

function mountSlack(followed: string | undefined, answer?: () => Response) {
  const slackChannel = {
    ...channel,
    id: linkId,
    channel_slug: messengerContext.conversation.id,
    native_identity: true,
    root_id: followed,
  };
  const patch = vi.fn(
    (_body: unknown) =>
      answer?.() ??
      jsonResponse({
        state: "linked",
        link: { ...slackChannel, root_id: "1" },
      }),
  );
  render(
    <MessengerStory
      linked
      routes={{ [`PATCH /channel-links/deal/${messengerScope.id}`]: patch }}
    >
      <ChannelSyncSettings
        channel={slackChannel}
        recordType="deal"
        recordId={messengerScope.id}
        onClose={() => {}}
        onSaved={() => {}}
      >
        {null}
      </ChannelSyncSettings>
    </MessengerStory>,
  );
  return patch;
}

async function chooseFirstConversation(user: UserEvent) {
  await user.click(
    screen.getByRole("checkbox", { name: en["channelLink.followOne"] }),
  );
  const follow = screen.getByRole("button", {
    name: en["channelLink.followConversation"],
  });
  expect(follow).toBeDisabled();
  await user.click(
    await screen.findByRole("combobox", {
      name: en["channelLink.chooseConversation"],
    }),
  );
  await user.click(
    await screen.findByRole("option", { name: /buyer can start the pilot/ }),
  );
  await user.click(follow);
}

it("narrows a whole-channel link to a conversation the channel's list offers", async () => {
  const user = userEvent.setup();
  const patch = mountSlack(undefined);
  expect(
    screen.getByRole("checkbox", { name: en["channelLink.followOne"] }),
  ).not.toBeChecked();
  await chooseFirstConversation(user);
  await waitFor(() =>
    expect(patch.mock.calls[0]?.[0]).toEqual({
      root_id: "1",
      expected_link_id: linkId,
    }),
  );
});

it("says why a link that already follows a conversation keeps it", async () => {
  const user = userEvent.setup();
  mountSlack(undefined, () =>
    jsonResponse(
      {
        code: "channel_conversation_already_chosen",
        detail: "This link already follows one conversation.",
      },
      409,
    ),
  );
  await chooseFirstConversation(user);
  expect(
    await screen.findByText(en["channelLink.verbosityFailed"]),
  ).toBeVisible();
  expect(
    screen.getByText(en["channelLink.refused.conversationAlreadyChosen"]),
  ).toBeVisible();
});

it("shows a link that follows one conversation and offers no second choice", () => {
  mountSlack("1");
  expect(screen.getByText(en["channelLink.oneConversation"])).toBeVisible();
  expect(screen.getByText(en["channelLink.conversationChosen"])).toBeVisible();
  expect(
    screen.queryByRole("checkbox", { name: en["channelLink.followOne"] }),
  ).toBeNull();
});

it("offers no conversation choice on a chat that reads no single conversation", () => {
  mount(preview, { ...channel, provider: "dispact", native_identity: false });
  expect(screen.queryByText(en["channelLink.conversation"])).toBeNull();
});

it("offers the conversation choice on a Dispact chat that reads single conversations", () => {
  mount(preview, { ...channel, provider: "dispact", native_identity: true });
  expect(
    screen.getByRole("checkbox", { name: en["channelLink.followOne"] }),
  ).not.toBeChecked();
});

it("writes the posting level with the replaced-link guard, holds Close while it saves, and says Saved", async () => {
  const bodies: unknown[] = [];
  let answer: (response: Response) => void = () => {};
  installFetchStub(
    {
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`PATCH /channel-links/deal/${record}`]: (body) => {
        bodies.push(body);
        return new Promise<Response>((resolve) => {
          answer = resolve;
        });
      },
    },
    refuseUnrouted,
  );
  render(
    <StoryProviders>
      <ToastProvider>
        <ToastRegion />
        <ChannelSyncSettings
          channel={channel}
          recordType="deal"
          recordId={record}
          onClose={() => {}}
          onSaved={() => {}}
        >
          {null}
        </ChannelSyncSettings>
      </ToastProvider>
    </StoryProviders>,
  );
  const user = userEvent.setup();
  const level = screen.getByRole("combobox", {
    name: en["channelLink.verbosity"],
  });
  await pickOption(user, level, en["channelLink.verbosity.silent"]);
  await waitFor(() => expect(level).toHaveAttribute("aria-busy", "true"));
  expect(bodies).toEqual([{ verbosity: "silent", expected_link_id: link }]);
  for (const close of screen.getAllByRole("button", {
    name: en["common.close"],
  })) {
    expect(close).toBeDisabled();
  }
  answer(jsonResponse({ state: "linked", link: channel }));
  expect(await screen.findByText(en["settings.saved"])).toBeVisible();
});

it("holds the posting level while a switch saves", async () => {
  installFetchStub(
    {
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`PATCH /channel-links/deal/${record}`]: () =>
        new Promise<Response>(() => {}),
    },
    refuseUnrouted,
  );
  render(
    <StoryProviders>
      <ChannelSyncSettings
        channel={channel}
        recordType="deal"
        recordId={record}
        onClose={() => {}}
        onSaved={() => {}}
      >
        {null}
      </ChannelSyncSettings>
    </StoryProviders>,
  );
  const user = userEvent.setup();
  await user.click(
    screen.getByRole("switch", { name: en["channelLink.readDirection"] }),
  );
  await waitFor(() =>
    expect(
      screen.getByRole("combobox", { name: en["channelLink.verbosity"] }),
    ).toBeDisabled(),
  );
});

it("reloads the preview after a refused click and sends the new version on the next one", async () => {
  const bodies: unknown[] = [];
  let previews = 0;
  installFetchStub(
    {
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /channel-links/deal/${record}/delivery-preview`]: () => {
        previews += 1;
        return jsonResponse({ ...preview, version: previews === 1 ? 7 : 8 });
      },
      [`PATCH /channel-links/deal/${record}`]: (body: unknown) => {
        bodies.push(body);
        return bodies.length === 1
          ? jsonResponse(
              {
                type: "about:blank",
                title: "conflict",
                status: 409,
                code: "conflict",
                detail: "conflict",
              },
              409,
            )
          : jsonResponse({
              state: "linked",
              link: { ...channel, send_crm_updates: true },
            });
      },
    },
    refuseUnrouted,
  );
  render(
    <StoryProviders>
      <ChannelSyncSettings
        channel={channel}
        recordType="deal"
        recordId={record}
        onClose={() => {}}
        onSaved={() => {}}
      >
        {null}
      </ChannelSyncSettings>
    </StoryProviders>,
  );
  fireEvent.click(
    screen.getByRole("switch", { name: en["channelLink.postDirection"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  const enable = within(dialog).getByRole("button", {
    name: en["channelPreview.enable"],
  });
  await waitFor(() => expect(enable).toBeEnabled());
  fireEvent.click(enable);
  await within(dialog).findByText(en["channelDelivery.linkChangedWhileOpen"]);
  expect(within(dialog).queryByText(/^conflict$/)).toBeNull();
  expect(screen.queryByText(en["channelLink.verbosityFailed"])).toBeNull();
  await waitFor(() => expect(previews).toBe(2));
  await waitFor(() => expect(enable).toBeEnabled());
  fireEvent.click(enable);
  await waitFor(() => expect(bodies).toHaveLength(2));
  expect(bodies[1]).toMatchObject({ expected_version: 8 });
});

it("leaves no refusal on the settings dialog once a refused preview is closed", async () => {
  installFetchStub(
    {
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /channel-links/deal/${record}/delivery-preview`]: () =>
        jsonResponse({ ...preview, version: 7 }),
      [`PATCH /channel-links/deal/${record}`]: () =>
        jsonResponse(
          {
            type: "about:blank",
            title: "conflict",
            status: 409,
            code: "conflict",
            detail: "conflict",
          },
          409,
        ),
    },
    refuseUnrouted,
  );
  render(
    <StoryProviders>
      <ChannelSyncSettings
        channel={channel}
        recordType="deal"
        recordId={record}
        onClose={() => {}}
        onSaved={() => {}}
      >
        {null}
      </ChannelSyncSettings>
    </StoryProviders>,
  );
  fireEvent.click(
    screen.getByRole("switch", { name: en["channelLink.postDirection"] }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["channelPreview.title"],
  });
  const enable = within(dialog).getByRole("button", {
    name: en["channelPreview.enable"],
  });
  await waitFor(() => expect(enable).toBeEnabled());
  fireEvent.click(enable);
  await within(dialog).findByText(en["channelDelivery.linkChangedWhileOpen"]);
  fireEvent.click(
    within(dialog).getByRole("button", { name: en["create.cancel"] }),
  );
  await waitFor(() =>
    expect(
      screen.queryByRole("dialog", { name: en["channelPreview.title"] }),
    ).toBeNull(),
  );
  expect(screen.queryByText(en["channelLink.verbosityFailed"])).toBeNull();
  expect(screen.queryByText(/^conflict$/)).toBeNull();
});
