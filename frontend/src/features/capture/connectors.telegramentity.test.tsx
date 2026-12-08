/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { useMe } from "../../lib/session";
import { meFixture } from "../../testing/mefixture";
import { useChannelConnections } from "./connectors.telegram";
import {
  type ChannelConnection,
  render,
  stubApi,
} from "./connectors.telegram.testkit";
import { TelegramChannelPanel } from "./connectors.telegramchannel";

// Shares the rows' cache entries, so it appears only once the grants and the
// bot list they read have both arrived.
function Settled() {
  const me = useMe();
  const channels = useChannelConnections();
  return me.isSuccess && channels.isSuccess ? <span>settled</span> : null;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Telegram bot's legal entity", () => {
  const entity = (
    id: string,
    name: string,
    isDefault: boolean,
  ): components["schemas"]["LegalEntity"] => ({
    id,
    is_default: isDefault,
    display_name: name,
    address: {},
    member_count: 0,
    version: 1,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
  });
  const acme = entity("018f3a1b-0000-7000-8000-0000000000e1", "Acme", true);
  const wien = entity(
    "018f3a1b-0000-7000-8000-0000000000e2",
    "Acme Wien",
    false,
  );
  const bot: ChannelConnection = {
    id: "018f3a1b-0000-7000-8000-0000000000d1",
    provider: "telegram",
    channelId: "555000111",
    channelLabel: "acme_sales_bot",
    status: "connected",
    version: 1,
    legalEntityId: acme.id,
  };
  const admin = meFixture({
    allow: {
      channel_connection: ["read", "create", "update", "delete"],
      legal_entity: ["read"],
    },
  });

  it("is chosen on the bot's row once the company has two entities", async () => {
    const chosenEntities: unknown[] = [];
    stubApi({
      channels: [bot],
      me: admin,
      entities: [acme, wien],
      chosenEntities,
    });
    const user = userEvent.setup();
    render(<TelegramChannelPanel />);

    await user.click(
      await screen.findByRole("button", {
        name: "Change Legal entity of Telegram Acme",
      }),
    );
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Legal entity of Telegram" }),
      "Acme Wien",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await vi.waitFor(() =>
      expect(chosenEntities).toEqual([
        {
          path: `/v1/channel-connections/${bot.id}/legal-entity`,
          legalEntityId: wien.id,
        },
      ]),
    );
  });

  it("is not shown while the company has one entity", async () => {
    stubApi({ channels: [bot], me: admin, entities: [acme] });
    render(
      <>
        <TelegramChannelPanel />
        <Settled />
      </>,
    );
    await screen.findByTestId("telegram-connection");
    await screen.findByText("settled");
    expect(screen.queryByText(/Legal entity of/)).toBeNull();
  });
});
