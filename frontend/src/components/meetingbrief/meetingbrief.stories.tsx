import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { MeetingBriefDrawer } from "./drawer";
import {
  briefEmpty,
  briefGerman,
  briefManager,
  briefModel,
  briefModelPlan,
  briefOmitted,
  briefPrepared,
  briefReady,
  briefScoped,
  briefWithPlan,
  meetingFacts,
  preparedFor,
} from "./fixtures";

const ROUTE = "GET /activities/a-1/meeting-brief";

// The projects a meeting filed under none can be prepared for.
const PROJECTS = [
  {
    project_id: "3f7c1a90-0000-4000-8000-00000000e001",
    name: "Depot retrofit 2026",
    key: "RETRO",
    phase: "delivering" as const,
  },
];

// The drawer is a Modal, portalled to document.body, so `#storybook-root` holds
// the preview decorator and nothing else however well the brief renders. The
// render gate accepts an open dialog as the paint, and the dialog and its title
// are held by drawer.test.tsx.
const meta: Meta<typeof MeetingBriefDrawer> = {
  title: "Records/Record 360/Meeting brief/Drawer",
  component: MeetingBriefDrawer,
};

export default meta;
type Story = StoryObj<typeof MeetingBriefDrawer>;

// One helper rather than a stub literal per story: what varies between these
// stories is the ANSWER, and spelling the route out nine times invites the
// nine to drift apart.
function drawer(
  answer: () => Response,
  extra?: { projects?: typeof PROJECTS },
) {
  installFetchStub({ [ROUTE]: answer });
  return (
    <StoryProviders>
      <MeetingBriefDrawer
        activityId="a-1"
        open
        onClose={() => {}}
        meeting={meetingFacts}
        preparedFor={preparedFor}
        projects={extra?.projects}
      />
    </StoryProviders>
  );
}

// The everyday brief, assembled without a model.
export const Ready: Story = {
  render: () => drawer(() => jsonResponse(briefReady)),
};

// The same facts with a model lane behind them. The head's writer badge turns
// violet and the headline's label takes the ✦; nothing else moves.
export const ModelWritten: Story = {
  render: () => drawer(() => jsonResponse(briefModel)),
};

// The whole PLAN written by a model: its labels carry the ✦ and its step
// numbers the writer's ink. Read it beside `WithPlan` to check the claim: the
// same parts and the same facts, composed rather than written.
export const ModelWrittenPlan: Story = {
  render: () => drawer(() => jsonResponse(briefModelPlan)),
};

export const ModelWrittenPlanDark: Story = {
  render: () => drawer(() => jsonResponse(briefModelPlan)),
  globals: { theme: "dark" },
};

// What a reader sees in the seconds before the brief arrives.
export const Loading: Story = {
  render: () => drawer(() => new Response(null, { status: 200 })),
};

// The read failed: no model could write the brief. The generic sentence
// carries a retry, and the code's own sentence sits under it.
export const Failed: Story = {
  render: () =>
    drawer(() =>
      jsonResponse(
        {
          type: "about:blank",
          title: "Service unavailable",
          status: 503,
          code: "assistant_unavailable",
        },
        503,
      ),
    ),
};

// A cold record. Not an error: nothing has been captured yet.
export const Empty: Story = {
  render: () => drawer(() => jsonResponse(briefEmpty)),
};

// A reader whose grants keep a source out of the brief.
export const Omitted: Story = {
  render: () => drawer(() => jsonResponse(briefOmitted)),
};

// A meeting filed under a project: the scope line states it and the picker
// stands down.
export const Scoped: Story = {
  render: () => drawer(() => jsonResponse(briefScoped)),
};

// A meeting filed under none, with projects to choose from.
export const Unscoped: Story = {
  render: () => drawer(() => jsonResponse(briefReady), { projects: PROJECTS }),
};

// The deterministic preparation plan, added above the sections rather than in
// place of them: the cited summary a reader already had stays in the sheet.
export const WithPlan: Story = {
  render: () => drawer(() => jsonResponse(briefWithPlan)),
};

export const WithPlanDark: Story = {
  render: () => drawer(() => jsonResponse(briefWithPlan)),
  globals: { theme: "dark" },
};

export const WithPlanPhone: Story = {
  render: () => drawer(() => jsonResponse(briefWithPlan)),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A model's full plan for a booked meeting: the request, every move, the
// watch-out with its response, what Anna Weber may ask, and the history.
export const Prepared: Story = {
  render: () => drawer(() => jsonResponse(briefPrepared)),
};

export const PreparedDark: Story = {
  render: () => drawer(() => jsonResponse(briefPrepared)),
  globals: { theme: "dark" },
};

export const PreparedPhone: Story = {
  render: () => drawer(() => jsonResponse(briefPrepared)),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// Long German words, which must wrap inside a 390px sheet.
export const GermanPhone: Story = {
  render: () => drawer(() => jsonResponse(briefGerman)),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// What a lead sees: the same brief, with one layer on top.
export const ManagerCoaching: Story = {
  render: () => drawer(() => jsonResponse(briefManager)),
};

export const ManagerCoachingDark: Story = {
  render: () => drawer(() => jsonResponse(briefManager)),
  globals: { theme: "dark" },
};

export const ManagerCoachingPhone: Story = {
  render: () => drawer(() => jsonResponse(briefManager)),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const Dark: Story = {
  render: () => drawer(() => jsonResponse(briefReady)),
  globals: { theme: "dark" },
};

// The phone sheet: full width, its three bands still paying their own padding.
export const Phone: Story = {
  render: () => drawer(() => jsonResponse(briefReady)),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
