// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { type PolishedWords, PolishWording } from "./logactivity.polish";

const OWN: PolishedWords = {
  subject: "call anna re pricing",
  body: "she wants 40 seats before 12.12.2026",
};

function Polish({ words: first }: Readonly<{ words: PolishedWords }>) {
  const [words, setWords] = useState(first);
  return (
    <>
      <p className="t-body">{words.subject}</p>
      <PolishWording
        words={words}
        onChange={setWords}
        offered
        entityType="contact"
        entityId="c-1"
      />
    </>
  );
}

const meta: Meta<typeof Polish> = {
  title: "Patterns/Polish wording",
  component: Polish,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ activity: ["read", "create"] }),
        "POST /rewrites": () =>
          jsonResponse({
            subject: "Call Anna about pricing",
            body: "She wants 40 seats before 12.12.2026.",
            language: "en",
          }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: { words: OWN },
};
export default meta;
type Story = StoryObj<typeof Polish>;

export const OverTypedWords: Story = {};

/** The words a model worked over carry the AI mark. */
export const WorkedOver: Story = {
  args: { words: { ...OWN, aiAssisted: true } },
};
