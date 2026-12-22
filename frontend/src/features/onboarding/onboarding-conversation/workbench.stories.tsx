// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { meFixture } from "../../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../../testing/story-utils";
import { configuredAiProfile } from "../onboarding.stories.fixtures";
import { initialConversationState } from "./conversation-machine";
import type { ConversationState } from "./conversation-types";
import { ConversationWorkbench, WorkbenchEntranceScope } from "./workbench";

// The shell all four conversation acts render inside: brand line, orb, rail of
// steps, the runtime footer, and the board. Everything on it comes from two
// requests — the configured model (GET /ai/profile) and who is signed in
// (GET /me) — so the stories are the states of those two answers.
//
// The signed-in chip at the rail's foot is the one that has bitten before: an
// unrouted session probe reads as a MALFORMED session, not as an absent one,
// and the foot then draws an anonymous chip in a story that claims a contact.
// Every story here routes the probe explicitly and says which answer it means.

const state: ConversationState = {
  ...initialConversationState,
  act: "company",
  phase: "co.review",
};

function Shell({
  session,
  modelReady = true,
}: Readonly<{ session: RouteMap[string]; modelReady?: boolean }>) {
  installFetchStub({
    "GET /me": session,
    "GET /installation/setup": () =>
      jsonResponse({
        complete: modelReady,
        steps: [{ step: "ai_models", configured: modelReady, blocking: true }],
      }),
    "GET /ai/profile": () => jsonResponse(configuredAiProfile),
  });
  return (
    <StoryProviders>
      {/* Each story gets its own entrance scope, so every capture shows the
          workspace assembling once — the shell's first appearance — rather
          than inheriting a "already shown" flag from the story before it. */}
      <WorkbenchEntranceScope>
        <ConversationWorkbench
          core="idle"
          railState={state}
          status="Ready"
          title="Company profile"
          sub="The work surface each act fills; here it stands in for one."
        >
          <div className="ob-conv-artifact" />
        </ConversationWorkbench>
      </WorkbenchEntranceScope>
    </StoryProviders>
  );
}

const meta: Meta<typeof Shell> = {
  title: "Onboarding/Conversation/Workbench",
  component: Shell,
  parameters: { layout: "fullscreen" },
};
export default meta;

type Story = StoryObj<typeof Shell>;

// The ordinary case: the session resolved and carries a display name, so the
// rail's foot names the contact and keys their chip's tint on their address —
// the stable identity, so a later rename does not move them to a new colour.
export const SignedIn: Story = {
  render: () => <Shell session={meRoute({ automation: ["update"] })} />,
};

// The only full-bleed capture of the band at 390px with the runtime chip in it:
// `uat-phone` drives the capture gate to that width.
export const SignedInPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <Shell session={meRoute({ automation: ["update"] })} />,
};

// A seat that never set a display name. The name falls back to the address,
// which is why the monogram splits on `@` and `.` as well as whitespace:
// "jana.roth@gradion.test" reads as JR here, not as a lone J shared with
// every colleague whose address starts the same way.
export const NameFromAddress: Story = {
  render: () => {
    const me = meFixture({ allow: { automation: ["update"] } });
    return (
      <Shell
        session={() =>
          jsonResponse({
            ...me,
            user: {
              ...me.user,
              display_name: "",
              email: "jana.roth@gradion.test",
            },
          })
        }
      />
    );
  },
};

// The probe has not landed yet. The rail is fully usable meanwhile — steps,
// status, runtime, and the theme control at the foot — and the contact row is
// simply absent rather than drawn as an anonymous stand-in for nobody.
export const IdentityUnresolved: Story = {
  render: () => (
    <Shell session={() => new Promise<Response>(() => undefined)} />
  ),
};

// The model step was skipped, so the band carries no research status and no
// runtime chip: neither can be true yet.
export const NoModelBound: Story = {
  render: () => (
    <Shell session={meRoute({ automation: ["update"] })} modelReady={false} />
  ),
};
