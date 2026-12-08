import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import { DrawerHead } from "../../../design-system/drawerbands";
import { Heading } from "../../../design-system/heading";
import { StoryProviders } from "../../../testing/story-utils";
import {
  briefModel,
  briefReady,
  briefWithRequest,
  meetingFacts,
  preparedFor,
} from "./fixtures";
import { BriefRoom, WhenLine } from "./header";
// The band's own sheet. The drawer reaches it through view.tsx; a story that
// renders the band alone reaches nothing without it.
import "./meetingbrief.css";

// The brief's header band on its own: when the meeting starts, what it is,
// who is in the room, and which writer produced the prose.
//
// The band is rendered from what the OPENING PAGE holds, not from the wire:
// the subject and the contact are props. So a story here is a caller's
// knowledge rather than a server answer.

const meta: Meta<typeof BriefRoom> = {
  title: "Records/Record 360/Meeting brief/Header band",
  component: BriefRoom,
};
export default meta;
type Story = StoryObj<typeof BriefRoom>;

type Brief = components["schemas"]["MeetingBrief"];

// The head as the view composes it: the when line, the title, then the room.
function Head({ brief, known }: Readonly<{ brief: Brief; known: boolean }>) {
  return (
    <DrawerHead>
      <div className="mb-head">
        <WhenLine
          brief={brief}
          formatStart={(iso) => iso.slice(0, 16).replace("T", " ")}
        />
        <Heading size="xlarge" as="h2">
          {known ? meetingFacts.subject : "Meeting brief"}
        </Heading>
        <BriefRoom
          brief={brief}
          meeting={known ? meetingFacts : undefined}
          preparedFor={known ? preparedFor : undefined}
        />
      </div>
    </DrawerHead>
  );
}

function band(brief: Brief) {
  return () => (
    <StoryProviders>
      <Head brief={brief} known />
    </StoryProviders>
  );
}

/** Everything a caller can hand over: the start and length, the subject as the
 *  title, the faces and names with the company, and the writer badge. */
export const Prepared: Story = { render: band(briefWithRequest) };

/** The same band for prose a model wrote. Only the badge moves — indigo is a
 *  claim about who decided, and the facts above it are the same facts. */
export const ModelWritten: Story = { render: band(briefModel) };

/** The band in the dark theme: the when line and the names sit on a muted
 *  role, and a muted role is where the dark accent lift shows. */
export const Dark: Story = {
  globals: { theme: "dark" },
  render: band(briefWithRequest),
};

/** A caller that holds none of the meeting's facts — the deal page opens the
 *  drawer from an activity id alone. The title falls back to "Meeting brief"
 *  and the band draws no room line rather than inventing one. */
export const ActivityIdOnly: Story = {
  render: () => (
    <StoryProviders>
      <Head brief={briefReady} known={false} />
    </StoryProviders>
  ),
};
