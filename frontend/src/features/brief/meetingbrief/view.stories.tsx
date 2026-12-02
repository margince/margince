import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../../testing/story-utils";
import {
  briefEmpty,
  briefReady,
  briefWithRequest,
  meetingFacts,
  preparedFor,
} from "./fixtures";
import { type BriefViewState, MeetingBriefView } from "./view";
// `.pe-disclosure` in the foot belongs to the contact record's sheet, which the
// drawer reaches through the page around it. A story mounting the body alone
// reaches neither, and the assembled-now line then draws at body size.
import "../../contacts/contact360.css";

// The brief's body as a pure component: state in, prose out, no fetching. The
// connected drawer's stories (meetingbrief.stories.tsx) cover the read; these
// cover the four states the body itself can be in, from a fixture.
//
// Every date here is fixed rather than relative: the suite runs at +200 days
// under `make fe-clock-drift` and must reach the same verdict there.

const meta: Meta<typeof MeetingBriefView> = {
  title: "Records/Record 360/Meeting brief/Body",
  component: MeetingBriefView,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof MeetingBriefView>;

function body(state: BriefViewState) {
  return () => (
    <StoryProviders>
      <MeetingBriefView
        state={state}
        meeting={meetingFacts}
        preparedFor={preparedFor}
        onOpenRecord={() => {}}
        titleId="meeting-brief-title"
        onClose={() => {}}
        formatDay={(iso) => iso.slice(0, 10)}
        formatStart={(iso) => iso.slice(0, 16).replace("T", " ")}
      />
    </StoryProviders>
  );
}

/** The prepared brief: the header band, the nine sections in the hierarchy a
 *  reader two minutes from a room needs, and the foot's disclosure that the
 *  prose was assembled just now. */
export const Prepared: Story = {
  render: body({ kind: "ready", brief: briefReady }),
};

/** A booking the buyer asked for: the start and booked length under the title,
 *  and the call plan above the cited sections. */
export const BuyerRequest: Story = {
  render: body({ kind: "ready", brief: briefWithRequest }),
};

/** The buyer's request in the dark theme: the call plan and the start line sit
 *  on the dark surface. */
export const BuyerRequestDark: Story = {
  globals: { theme: "dark" },
  render: body({ kind: "ready", brief: briefWithRequest }),
};

/** A cold record. Not an error — the foot still says when the brief was
 *  assembled, because a reader has to be able to tell "nothing recorded" from
 *  "not read yet". */
export const NothingRecorded: Story = {
  render: body({ kind: "ready", brief: briefEmpty }),
};

/** The read failed. The generic sentence carries the retry and the server's own
 *  sentence sits under it, so a reason a reader can act on is not thrown away. */
export const Failed: Story = {
  render: body({
    kind: "failed",
    message: "That meeting is filed under a different engagement.",
    onRetry: () => {},
  }),
};

/** The reader may not open this meeting's brief. It is a boundary, not a fault,
 *  so it offers no retry. */
export const Withheld: Story = {
  render: body({ kind: "withheld" }),
};

/** The same body in the dark theme: the foot's disclosure is the smallest role
 *  on the surface, and the smallest role is where the dark lift shows first. */
export const PreparedDark: Story = {
  globals: { theme: "dark" },
  render: body({ kind: "ready", brief: briefReady }),
};
