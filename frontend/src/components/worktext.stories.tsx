// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WorkRow } from "../design-system/workrow";
import { taskRow } from "../testing/brief.fixtures";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { WorkText } from "./worktext";

const meta = {
  title: "Patterns/Work text",
  component: WorkText,
} satisfies Meta<typeof WorkText>;
export default meta;

const TITLE = "Den Vertrag prüfen";
const item = {
  ...taskRow("task-1", TITLE),
  system_display: {
    locale: "en" as const,
    source_version: 1,
    generated_parts: ["subject" as const],
  },
};

/** A title the model wrote in German, for an English reader. The app's own words follow it. */
export const Translated: StoryObj = {
  render: () => {
    installFetchStub({
      "POST /activities/task-1/reader-rendering": () =>
        jsonResponse({
          activity_id: "task-1",
          target_language: "en",
          source_version: 1,
          part: "subject",
          subject: "Review the contract",
          unchanged: false,
          generated_at: "2026-11-09T00:00:00Z",
        }),
    });
    const client = storyQueryClient();
    client.setQueryData(["me"], {
      ...meFixture(),
      reader_rendering_available: true,
    });
    return (
      <StoryProviders client={client}>
        <WorkRow
          title="Phase 2"
          detail={<WorkText item={item} text={`${TITLE} · no owner`} />}
          href="#/home"
        />
      </StoryProviders>
    );
  },
};
