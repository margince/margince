// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { Chapter, Chapters } from "../../design-system/chapter";
import { en } from "../../i18n/en";
import { company } from "../../testing/company.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyHoldSection } from "./companyhold";

const HELD = {
  id: "hold-1",
  kind: "domain",
  value: "brandt.example",
  created_at: "2026-08-01T09:00:00Z",
};

function holdStory(holds: unknown[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /capture/counterparty-holds": () => jsonResponse({ data: holds }),
    });
    return (
      <StoryProviders>
        <Chapters>
          <Chapter id="co-record" title="Record keeping">
            <CompanyHoldSection
              company={{
                ...company,
                website_url: "https://www.brandt.example",
              }}
            />
          </Chapter>
        </Chapters>
      </StoryProviders>
    );
  };
}

async function open({ canvasElement }: { canvasElement: HTMLElement }) {
  // state: the section opens only on a press of its summary
  await userEvent.click(
    await within(canvasElement).findByText(
      (text) =>
        text === en["co.record.mailDefault"] ||
        text === en["co.record.mailPrivate"],
    ),
  );
}

const meta = {
  title: "Records/Company 360/Rail/Correspondence hold",
  component: CompanyHoldSection,
  parameters: { layout: "padded" },
} satisfies Meta<typeof CompanyHoldSection>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Folded: Story = {
  args: { company: undefined },
  render: holdStory([]),
};

export const NotHeld: Story = {
  args: { company: undefined },
  render: holdStory([]),
  play: open,
};

export const Held: Story = {
  args: { company: undefined },
  render: holdStory([HELD]),
  play: open,
};
