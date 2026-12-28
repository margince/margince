// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { HIDE_RULE_MAX, type HideRule } from "../../lib/hiderules";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HideRules } from "./hide-rules";

// The seat's standing rules: each hides later mail from a sender or a domain.

const meta: Meta = {
  title: "Settings/You/Connections/Hide rules",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const RULES: HideRule[] = [
  {
    id: "r1",
    scope: "sender",
    value: "newsletter@updates.example.com",
    created_at: "2026-09-01T09:15:00Z",
  },
  {
    id: "r2",
    scope: "domain",
    value: "notices.example.org",
    created_at: "2026-09-02T09:15:00Z",
  },
];

function screen(
  list: () => Response | Promise<Response>,
  actions: ("read" | "update")[] = ["update"],
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: actions }),
      "GET /capture/hide-rules": list,
    });
    return (
      <StoryProviders>
        <HideRules />
      </StoryProviders>
    );
  };
}

const answer = (data: HideRule[]) => () => jsonResponse({ data });

/** One rule for a sender and one for a domain. */
export const Rules: Story = { render: screen(answer(RULES)) };

export const RulesDark: Story = {
  globals: { theme: "dark" },
  render: screen(answer(RULES)),
};

/** A long address wraps on a phone, and the button stays on screen. */
export const RulesPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: screen(
    answer([
      ...RULES,
      {
        id: "r3",
        scope: "sender",
        value:
          "weekly-product-announcements-and-offers@marketing.newsletters.example.com",
        created_at: "2026-09-03T09:15:00Z",
      },
    ]),
  ),
};

/** No rule yet. */
export const Empty: Story = { render: screen(answer([])) };

export const Loading: Story = {
  render: screen(() => new Promise<Response>(() => {})),
};

/** The rules could not be read. */
export const Failed: Story = {
  render: screen(() => jsonResponse({ title: "Internal Server Error" }, 500)),
};

/** The reader's role may not read mail. */
export const Refused: Story = {
  render: screen(
    () =>
      jsonResponse(
        { title: "Forbidden", status: 403, code: "permission_denied" },
        403,
      ),
    [],
  ),
};

/** The reader sees their rules and may not change them. */
export const ReadOnly: Story = { render: screen(answer(RULES), ["read"]) };

/** The seat holds as many rules as it may keep. */
export const AtTheCap: Story = {
  render: screen(
    answer(
      Array.from({ length: HIDE_RULE_MAX }, (_, i) => ({
        id: `f${i}`,
        scope: "sender",
        value: `sender${i + 1}@example.com`,
        created_at: "2026-09-01T09:15:00Z",
      })),
    ),
  ),
};
