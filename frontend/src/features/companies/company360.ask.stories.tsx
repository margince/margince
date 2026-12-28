// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { AskSection } from "./company360.ask";

const openDeal = "The depot rollout is open and waits for a revised quote.";

const answer: components["schemas"]["CompanyAnswer"] = {
  company_id: "o-1",
  question: "whats_open",
  generated_at: "2026-08-13T09:00:00Z",
  generated_by: "model",
  sentences: [
    {
      text: openDeal,
      evidence: [
        { entity_type: "deal", entity_id: "d-1", name: "Depot rollout" },
      ],
    },
    {
      text: "Dana asked for the renewal paperwork before the board meets.",
      evidence: [
        { entity_type: "activity", entity_id: "a-1", name: "Re: Renewal" },
      ],
    },
  ],
};

function Ask({ reply }: Readonly<{ reply: () => Response }>) {
  installFetchStub({
    "GET /me": meRoute({ company: ["read"] }),
    "POST /companies/o-1/ask": reply,
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 720 }}>
        <AskSection
          companyId="o-1"
          onOpenRecord={() => undefined}
          onOpenReceipt={undefined}
        />
      </div>
    </StoryProviders>
  );
}

async function pressWhatsOpen(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.click(
    await canvas.findByRole("button", { name: en["co.ask.q.whats_open"] }),
  );
  return canvas;
}

const meta: Meta = {
  title: "Records/Company 360/Ask Margince",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const BeforeAsking: Story = {
  render: () => <Ask reply={() => jsonResponse(answer)} />,
};

export const AnsweredWithSources: Story = {
  render: () => <Ask reply={() => jsonResponse(answer)} />,
  play: async ({ canvasElement }) => {
    // state: the answer arrives only after a question is pressed
    const canvas = await pressWhatsOpen(canvasElement);
    await expect(
      await canvas.findByText(openDeal, { exact: false }),
    ).toBeVisible();
    await expect(canvas.getByText("Depot rollout")).toBeVisible();
  },
};

export const Refused: Story = {
  render: () => <Ask reply={permissionDenied} />,
  play: async ({ canvasElement }) => {
    // state: the refusal is said only after a question is pressed
    const canvas = await pressWhatsOpen(canvasElement);
    await expect(await canvas.findByRole("alert")).toHaveTextContent(
      `${en["co.ask.failed"]} ${en["common.permissionDenied"]}`,
    );
  },
};
