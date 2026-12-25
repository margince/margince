// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { HomeDeals } from "../../lib/homedeals";
import { homeDeals } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeSystem } from "./home.system";
import "./home.css";
import "./home.drawer.css";

// The drawer's System tab, read from Home's own answer. A read that did not
// answer in full names what is missing and never draws the all-clear.
const meta: Meta = {
  title: "Shell/Home/System",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const issues: HomeDeals["system"]["issues"] = [
  {
    id: "i1",
    kind: "capture",
    title: "sales@acme.example",
    occurrences: 3,
    fix: {
      screen: "capture_settings",
      record_id: "00000000-0000-4000-8000-000000000042",
    },
  },
  {
    id: "i2",
    kind: "automation",
    title: "Follow up after a demo",
    occurrences: 1,
    fix: { screen: "automation" },
  },
];

// Fix on an automation opens the automations page only for a reader who may
// change automations; the grants are part of what each frame shows.
function systemStory(
  system: HomeDeals["system"],
  allow: Parameters<typeof meRoute>[0] = { automation: ["read", "update"] },
): Story["render"] {
  return () => {
    installFetchStub({
      "GET /me": meRoute(allow),
      "GET /home/deals": () => jsonResponse(homeDeals([], [], { system })),
    });
    return <HomeSystem />;
  };
}

export const Issues: Story = {
  render: systemStory({ visible: true, state: { state: "loaded" }, issues }),
};

export const IssuesDark: Story = {
  ...Issues,
  globals: { theme: "dark" },
};

const nameless = (id: string): HomeDeals["system"]["issues"][number] => ({
  id,
  kind: "ai_work",
  occurrences: 1,
  fix: { screen: "system_health", record_id: id },
});

/** Failures that read alike and open the same fix are one row with their sum, the nameless ones last. */
export const FailuresThatReadAlike: Story = {
  render: systemStory({
    visible: true,
    state: { state: "loaded" },
    issues: [
      nameless("n1"),
      nameless("n2"),
      nameless("n3"),
      {
        id: "s1",
        kind: "ai_work",
        title: "Record summary",
        occurrences: 7,
        fix: { screen: "ai_activity" },
      },
      ...issues,
    ],
  }),
};

export const IssuesWithoutAutomationGrant: Story = {
  render: systemStory(
    { visible: true, state: { state: "loaded" }, issues },
    {},
  ),
};

export const AllClear: Story = {
  render: systemStory({
    visible: true,
    state: { state: "loaded" },
    issues: [],
  }),
};

export const PartlyRead: Story = {
  render: systemStory({
    visible: true,
    state: { state: "partial", failed_sources: ["mail"] },
    issues: [],
  }),
};

export const NotRead: Story = {
  render: systemStory({
    visible: true,
    state: { state: "failed", failed_sources: ["mail"] },
    issues: [],
  }),
};

// A messaging account names its channel and cause; Fix opens its row under
// Messaging accounts.
const messagingIssues: HomeDeals["system"]["issues"] = [
  {
    id: "m1",
    kind: "messaging",
    title: "Support line",
    occurrences: 1,
    messaging: { provider: "whatsapp", concern: "token_refused" },
    fix: {
      screen: "messaging_accounts",
      record_id: "00000000-0000-4000-8000-000000000051",
    },
  },
  {
    id: "m3",
    kind: "messaging",
    title: "Orders line",
    occurrences: 1,
    messaging: { provider: "whatsapp", concern: "token_expiring" },
    fix: {
      screen: "messaging_accounts",
      record_id: "00000000-0000-4000-8000-000000000053",
    },
  },
  {
    id: "m2",
    kind: "messaging",
    title: "Sales bot",
    occurrences: 1,
    messaging: { provider: "telegram", concern: "polling_stopped" },
    fix: {
      screen: "messaging_accounts",
      record_id: "00000000-0000-4000-8000-000000000052",
    },
  },
  ...issues.slice(0, 1),
];

export const MessagingAccounts: Story = {
  render: systemStory(
    { visible: true, state: { state: "loaded" }, issues: messagingIssues },
    { channel_connection: ["read", "update"] },
  ),
};

export const MessagingAccountsDark: Story = {
  ...MessagingAccounts,
  globals: { theme: "dark" },
};
