// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect } from "react";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { RetryEventsOutcome, useRetryEvents } from "./connectors.retryevents";

// The line under one business account's row after Retry failed events: how
// many retained events were queued again, or why the retry was refused.
const meta: Meta<typeof RetryEventsOutcome> = {
  title: "Settings/Data/Integrations/Business account retry result",
  component: RetryEventsOutcome,
};
export default meta;
type Story = StoryObj<typeof RetryEventsOutcome>;

const account = "018f3a1b-0000-7000-8000-0000000000a1";

// The outcome draws only once a retry has run, so the story runs it once.
function Retried() {
  const retry = useRetryEvents(["story-retry-list"]);
  const { mutate } = retry;
  useEffect(() => mutate(account), [mutate]);
  return <RetryEventsOutcome retry={retry} account={account} />;
}

function retryStory(answer: () => Response) {
  return () => {
    installFetchStub({
      [`POST /channel-connections/${account}/retry`]: answer,
    });
    return (
      <StoryProviders>
        <Retried />
      </StoryProviders>
    );
  };
}

export const Queued: Story = {
  render: retryStory(() => jsonResponse({ retried: 3 })),
};

export const Refused: Story = {
  render: retryStory(() => jsonResponse({ code: "internal" }, 500)),
};

export const QueuedDark: Story = {
  globals: { theme: "dark" },
  render: retryStory(() => jsonResponse({ retried: 3 })),
};
