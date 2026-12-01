import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { MeetingNotesText, TimelineBody } from "./timelinetext";

export default {
  title: "Components/Text and data display/Timeline body",
  component: TimelineBody,
} satisfies Meta<typeof TimelineBody>;
export const OriginalTask: StoryObj<typeof TimelineBody> = {
  render: () => (
    <StoryProviders locale="de">
      <TimelineBody
        body="Bitte den Vertrag prüfen."
        entry={{
          id: "task-original",
          kind: "task",
          language: "de",
          sourceVersion: 1,
        }}
      />
    </StoryProviders>
  ),
};

export const CalendarInternalNotes: StoryObj<typeof TimelineBody> = {
  render: () => (
    <StoryProviders>
      <MeetingNotesText notes="The buyer approved the renewal. Follow up on Friday." />
    </StoryProviders>
  ),
};
