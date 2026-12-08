// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { userEvent, within } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { WebhookBodyContentType } from "./webhookpreview";
import { WebhookTemplateEditor } from "./webhooktemplate";

// The body editor of a webhook subscription. Its Preview tab shows what a
// delivery of a sample event would send, or why the server refused to render it.
const TEMPLATE = '{\n  "text": "{{ type }} on {{ entity.type }}"\n}';
const RENDERED = '{\n  "text": "deal.stage_changed on deal"\n}';

function routePreview(refuse: boolean) {
  installFetchStub({
    "POST /webhook-subscriptions/body-preview": () =>
      refuse
        ? jsonResponse(
            {
              title: "Service Unavailable",
              status: 503,
              detail: "The preview could not be rendered just now.",
            },
            503,
          )
        : jsonResponse({
            body: RENDERED,
            content_type: "application/json",
            byte_length: new TextEncoder().encode(RENDERED).length,
          }),
  });
}

function Editor({ refuse = false }: Readonly<{ refuse?: boolean }>) {
  routePreview(refuse);
  const [value, setValue] = useState<{
    template: string;
    contentType: WebhookBodyContentType;
  }>({ template: TEMPLATE, contentType: "application/json" });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 640 }}>
        <WebhookTemplateEditor
          template={value.template}
          contentType={value.contentType}
          eventTypes={["deal.stage_changed", "deal.created"]}
          onChange={setValue}
        />
      </div>
    </StoryProviders>
  );
}

async function openPreview(canvasElement: HTMLElement) {
  const canvas = within(canvasElement);
  await userEvent.click(
    await canvas.findByRole("button", {
      name: englishCopy["webhooks.body.tab.preview"],
    }),
  );
  return canvas;
}

const meta: Meta = {
  title: "Settings/Data/Integrations/Webhook body template",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

export const TemplateTab: Story = { render: () => <Editor /> };

export const PreviewRendered: Story = {
  render: () => <Editor />,
  play: async ({ canvasElement }) => {
    // state: the preview tab opens only on a press of Preview
    const canvas = await openPreview(canvasElement);
    await canvas.findByTestId("webhook-preview-body");
  },
};

export const PreviewRefused: Story = {
  render: () => <Editor refuse />,
  play: async ({ canvasElement }) => {
    // state: the refusal exists only once the preview tab asks the server
    const canvas = await openPreview(canvasElement);
    await canvas.findByText(englishCopy["webhooks.previewFailed"]);
  },
};
