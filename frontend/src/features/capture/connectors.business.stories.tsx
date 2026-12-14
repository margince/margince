import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { GrantSpec } from "../../testing/mefixture";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BusinessAccountsPanel } from "./connectors.business";

const meta: Meta<typeof BusinessAccountsPanel> = {
  title: "Settings/Data/Integrations/Business accounts",
  component: BusinessAccountsPanel,
};
export default meta;
type Story = StoryObj<typeof BusinessAccountsPanel>;
// A WhatsApp number with capture off, so its row offers Resume capture, and an
// Official Account whose access expired.
export const Accounts: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-demo",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: false,
                readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
                mailVisibility: "held",
              },
            ],
          }),
        "GET /channel-connections/zalo-oa": () =>
          jsonResponse({
            data: [
              {
                id: "oa-demo",
                displayName: "Customer desk",
                status: "reauth_required",
                captureEnabled: true,
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
        <BusinessAccountsPanel provider="zalo-oa" />
      </StoryProviders>
    );
  },
};
// Meta refused one number's token at Check setup: Needs attention, with Replace
// credentials as the row's action. The other holds failed work, so its menu
// offers Retry failed events.
export const TokenRefusedAndFailedWork: Story = {
  render: () => {
    const received = {
      captureEnabled: true,
      readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
      mailVisibility: "held",
      lastReceivedAt: "2026-03-04T09:00:00Z",
      lastProcessedAt: "2026-03-04T09:00:05Z",
    };
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                ...received,
                id: "wa-refused",
                displayPhoneNumber: "+49 170 1234567",
                status: "reauth_required",
              },
              {
                ...received,
                id: "wa-failed",
                displayPhoneNumber: "+49 170 7654321",
                status: "connected",
                lastErrorClass: "retained_events",
                failedEvents: true,
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

// Home's Fix names one account: its row comes into view with a focus ring.
export const OpenedByAFix: Story = {
  ...TokenRefusedAndFailedWork,
  beforeEach: () => {
    const prior = globalThis.location.hash;
    globalThis.location.hash =
      "#/settings/integrations/telegram?record=wa-failed";
    return () => {
      globalThis.location.hash = prior;
    };
  },
};

export const OpenedByAFixDark: Story = {
  ...OpenedByAFix,
  globals: { theme: "dark" },
};

// A message still retried leaves its number Receiving with no Retry. The
// other number's tries ran out, so it asks for Retry.
export const StillRetryingThenFailed: Story = {
  render: () => {
    const received = {
      captureEnabled: true,
      readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
      mailVisibility: "held",
      lastReceivedAt: "2026-03-04T09:00:00Z",
      lastProcessedAt: "2026-03-04T08:58:00Z",
      status: "connected",
    };
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                ...received,
                id: "wa-retrying",
                displayPhoneNumber: "+49 170 1234567",
                lastReceivedAt: new Date(Date.now() - 60_000).toISOString(),
                lastProcessedAt: new Date(
                  Date.now() - 3 * 60_000,
                ).toISOString(),
                lastErrorClass: "internal",
                failedEvents: false,
              },
              {
                ...received,
                id: "wa-gave-up",
                displayPhoneNumber: "+49 170 7654321",
                lastErrorClass: "retained_events",
                failedEvents: true,
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};
// A provider that limits a number with nothing failed leaves it Receiving with
// no Retry. An Official Account whose token the provider refused offers Replace
// credentials, not Retry.
export const LimitedAndRefusedToken: Story = {
  render: () => {
    const received = {
      captureEnabled: true,
      readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
      mailVisibility: "held",
      lastReceivedAt: "2026-03-04T09:00:00Z",
      lastProcessedAt: "2026-03-04T09:00:05Z",
      status: "connected",
    };
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                ...received,
                id: "wa-limited",
                displayPhoneNumber: "+49 170 1234567",
                lastErrorClass: "rate_limited",
                failedEvents: false,
              },
            ],
          }),
        "GET /channel-connections/zalo-oa": () =>
          jsonResponse({
            data: [
              {
                ...received,
                id: "oa-refused",
                displayName: "Customer desk",
                lastErrorClass: "auth",
                failedEvents: false,
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
        <BusinessAccountsPanel provider="zalo-oa" />
      </StoryProviders>
    );
  },
};
// A number that has had messages, all filed: Capturing, with the last message's
// time, no test hint, and who answers its new conversations.
function capturingStory(planStatus: "enabled" | "paused") {
  return () => {
    stubWithSession(
      {
        "GET /users": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000a1",
                display_name: "Rita Reader",
                status: "active",
                is_agent: false,
                can_own_records: true,
              },
            ],
            page: { has_more: false },
          }),
        "GET /channel-connections/wa-live/conversation-handling": () =>
          jsonResponse({
            reader_ids: [],
            automation: {
              id: "plan-live",
              name: "WhatsApp handling",
              status: planStatus,
              version: 1,
              params: {
                mode: "one_colleague",
                routing: { owners: ["018f3a1b-0000-7000-8000-0000000000a1"] },
              },
            },
          }),
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-live",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: true,
                readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
                mailVisibility: "held",
                lastReceivedAt: "2026-11-01T10:00:00Z",
                lastProcessedAt: "2026-11-01T10:00:05Z",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  };
}

export const Capturing: Story = { render: capturingStory("enabled") };

// The same number with its plan paused: the row says nobody is assigned.
export const HandlingPaused: Story = { render: capturingStory("paused") };

// No account yet: the card's one row is Set up.
export const Empty: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () => jsonResponse({ data: [] }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

// The installation serves no messaging channel: the card keeps its row and
// says who turns it on.
export const NotAvailable: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/zalo-oa": () =>
          jsonResponse(
            {
              status: 503,
              code: "channel_connections_not_configured",
              title: "Service Unavailable",
            },
            503,
          ),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="zalo-oa" />
      </StoryProviders>
    );
  },
};

// A reader who may not change accounts sees the card and who sees them instead.
export const Withheld: Story = {
  render: () => {
    stubWithSession({}, { channel_connection: ["read"] });
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

export const NewerServerStatus: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-future",
                displayPhoneNumber: "+49 170 1234567",
                status: "awaiting_review",
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

function connectedWhatsapp(grants: GrantSpec["channel_connection"]) {
  return () => {
    stubWithSession(
      {
        "GET /teams": () => jsonResponse({ data: [], page: {} }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-demo",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: true,
                mailVisibility: "held",
              },
            ],
          }),
      },
      { channel_connection: grants },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  };
}

const accountMenu = async (canvasElement: HTMLElement) =>
  openedMenuLines(
    await within(canvasElement).findByRole("button", {
      name: /^Actions for /,
    }),
  );

// What the account does, then Disconnect alone below a separator.
export const AccountMenu: Story = {
  render: connectedWhatsapp(["read", "create", "update", "delete"]),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, Disconnect stands in a group of its own
    const lines = await accountMenu(canvasElement);
    await expect(lines.slice(-2)).toEqual(["|", "Disconnect"]);
    await expect(lines.filter((line) => line === "|")).toHaveLength(1);
  },
};

// A seat that may not disconnect: the emptied group takes its separator along.
export const AccountMenuWithoutDisconnect: Story = {
  render: connectedWhatsapp(["read", "create", "update"]),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    const lines = await accountMenu(canvasElement);
    await expect(lines).not.toContain("|");
    await expect(lines).not.toContain("Disconnect");
  },
};

// The newest message arrived twenty minutes after the last one filed, and
// nothing has been filed since: the worker is not running.
export const Delayed: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-delayed",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: true,
                readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
                mailVisibility: "held",
                // Relative to now, so the story keeps showing a 20-minute gap.
                lastReceivedAt: new Date(
                  Date.now() - 20 * 60_000,
                ).toISOString(),
                lastProcessedAt: new Date(
                  Date.now() - 40 * 60_000,
                ).toISOString(),
              },
            ],
          }),
      },
      { channel_connection: ["read", "create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};

// Two files in customers' messages could not be downloaded: the row counts them
// and links the record the latest such message is filed on.
export const FailedMedia: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /teams": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000e1",
                name: "Sales desk",
              },
            ],
            page: {},
          }),
        "GET /channel-connections/whatsapp": () =>
          jsonResponse({
            data: [
              {
                id: "wa-media",
                displayPhoneNumber: "+49 170 1234567",
                status: "connected",
                captureEnabled: true,
                readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
                mailVisibility: "held",
                lastReceivedAt: "2026-11-01T10:00:00Z",
                lastProcessedAt: "2026-11-01T10:00:05Z",
                failedMediaDownloads: 2,
                failedMediaSince: "2026-10-30T08:00:00Z",
                lastFailedMediaActivityId:
                  "018f3a1b-0000-7000-8000-0000000000a1",
              },
            ],
          }),
        "GET /activities/018f3a1b-0000-7000-8000-0000000000a1": () =>
          jsonResponse({
            id: "018f3a1b-0000-7000-8000-0000000000a1",
            links: [
              {
                entity_type: "contact",
                entity_id: "018f3a1b-0000-7000-8000-0000000000c1",
              },
            ],
          }),
        "GET /records/references": () =>
          jsonResponse({
            data: [
              {
                id: "018f3a1b-0000-7000-8000-0000000000c1",
                name: "Linh Tran",
                archived: false,
              },
            ],
          }),
      },
      {
        channel_connection: ["read", "create", "update", "delete"],
        contact: ["read"],
      },
    );
    return (
      <StoryProviders>
        <BusinessAccountsPanel provider="whatsapp" />
      </StoryProviders>
    );
  },
};
