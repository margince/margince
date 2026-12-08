// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { en } from "../../i18n/en";
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { messengerContext, messengerScope } from "./messenger.testkit";
import { RecordMessenger } from "./recordmessenger";

afterEach(cleanup);

it.each([false, true])(
  "opens only a confirmed linked Dispact channel (confirmed: %s)",
  async (confirmed) => {
    const legacy = "018f3a1b-0000-7000-8000-00000000c099";
    const reads: string[] = [];
    const path = `/messenger/dispact/deal/${messengerScope.id}`;
    installFetchStub({
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
      "GET /me": meRoute({}, { seat: "full" }),
      [`GET /channel-links/deal/${messengerScope.id}`]: () =>
        jsonResponse({
          state: "linked",
          link: {
            id: legacy,
            provider: "dispact",
            channel_slug: legacy,
            channel_name: "Legacy channel",
            status: "active",
            verbosity: "important",
            created_at: "2026-06-01T00:00:00Z",
            native_identity: confirmed,
          },
        }),
      "GET /messenger/dispact/identity": () =>
        jsonResponse({
          state: "connected",
          provider: "dispact",
          workspace: "T_DEMO",
          grant_version: 1,
          sender: messengerContext.sender,
        }),
      "GET /messenger/dispact/setup": () =>
        jsonResponse({
          configured: true,
          provider: "dispact",
          callback_url: "",
          participant_scopes: [],
          max_group_recipients: 8,
        }),
      [`GET ${path}/team`]: () => jsonResponse({ members: [], complete: true }),
      [`GET ${path}/channels`]: () =>
        jsonResponse({
          conversations: [
            {
              ...messengerContext.conversation,
              id: "canonical-channel-id",
              name: "Discovered channel",
            },
          ],
          next_cursor: "",
        }),
      [`GET ${path}/conversation`]: (_body, request) => {
        reads.push(request.searchParams.get("conversation_id") ?? "");
        return jsonResponse({
          ...messengerContext,
          provider: "dispact",
          conversation: {
            ...messengerContext.conversation,
            id: legacy,
          },
        });
      },
      [`GET ${path}/messages`]: () =>
        jsonResponse({ messages: [], next_cursor: "" }),
    });
    const user = userEvent.setup();
    render(
      <StoryProviders>
        <RecordMessenger
          recordType="deal"
          recordId={messengerScope.id}
          name="Pilot"
        />
      </StoryProviders>,
    );
    await user.click(screen.getByRole("button", { name: "Messenger" }));
    if (confirmed) {
      await screen.findByRole("textbox");
      expect(reads).toEqual([legacy]);
    } else {
      expect(
        await screen.findByText(en["channelLink.confirmHelp"]),
      ).toBeVisible();
      expect(reads).toEqual([]);
    }
  },
);

it.each([
  { who: "a reader", grants: { deal: ["read"] }, canConfirm: false },
  { who: "an editor", grants: { deal: ["read", "update"] }, canConfirm: true },
] as const)(
  "tells $who how an unconfirmed channel gets confirmed",
  async ({ grants, canConfirm }) => {
    const legacy = "018f3a1b-0000-7000-8000-00000000c099";
    installFetchStub({
      "GET /messenger/service": () =>
        jsonResponse({ providers: ["dispact"], active_provider: "dispact" }),
      "GET /me": meRoute(grants as unknown as Parameters<typeof meRoute>[0], {
        seat: "full",
      }),
      [`GET /channel-links/deal/${messengerScope.id}`]: () =>
        jsonResponse({
          state: "linked",
          link: {
            id: legacy,
            provider: "dispact",
            channel_slug: legacy,
            channel_name: "Legacy channel",
            status: "active",
            verbosity: "important",
            created_at: "2026-06-01T00:00:00Z",
            native_identity: false,
          },
        }),
    });
    const user = userEvent.setup();
    render(
      <StoryProviders>
        <RecordMessenger
          recordType="deal"
          recordId={messengerScope.id}
          name="Pilot"
        />
      </StoryProviders>,
    );
    await user.click(screen.getByRole("button", { name: "Messenger" }));
    expect(
      await screen.findByText(en["channelLink.confirmHelp"]),
    ).toBeVisible();
    const confirm = screen.queryByRole("button", {
      name: en["channelLink.confirmChannel"],
    });
    const needsEditor = screen.queryByText(
      en["channelLink.confirmNeedsEditor"],
    );
    if (canConfirm) {
      expect(confirm).not.toBeNull();
      expect(needsEditor).toBeNull();
    } else {
      expect(confirm).toBeNull();
      expect(needsEditor).toBeVisible();
    }
  },
);
