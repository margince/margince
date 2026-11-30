// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

export const RECORD = "018f3a1b-0000-7000-8000-00000000a001";
export const CHANNEL: components["schemas"]["ChannelLink"] = {
  id: "018f3a1b-0000-7000-8000-00000000a002",
  provider: "slack",
  channel_slug: "C_PILOT",
  channel_name: "Pilot delivery",
  channel_url: "https://fixture.slack.com/archives/C_PILOT",
  status: "active",
  verbosity: "important",
  message_detail: "full",
  created_at: "2026-06-01T00:00:00Z",
};
export const PREVIEW: components["schemas"]["ChannelDeliveryPreview"] = {
  link_id: CHANNEL.id,
  version: 7,
  provider: "slack",
  workspace: "Sales team",
  channel_name: CHANNEL.channel_name,
  audience: [{ id: "U_JORDAN", name: "Jordan Lee" }],
  overview_text: "Berlin pilot: Legal approval is required before starting.",
  update_text:
    "Jules accepted 14 June. Security now requests 12 June; Jules has not accepted the earlier date.",
  pending_updates: 2,
  excluded_updates: 1,
  verbosity: "important",
  message_detail: "full",
};
