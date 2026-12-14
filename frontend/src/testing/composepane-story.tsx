// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { ComposeWindow } from "../features/mail/composewindow";
import { deal } from "./brief.fixtures";
import { CONNECTED_ROSTER } from "./mailroster.testkit";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  refuseUnrouted,
  StoryProviders,
} from "./story-utils";

// The composer drawn in its opener's panel, as the Worklist drawer draws it for a
// deal whose next step is a mail: a reply to the buyer's last message, drafted
// from the row's sentence as it opens. The stories beside the panel, its foot
// and Home's draft all write from this one record.

/** Serves the composer to a surface that opens it through the shell. */
export { ChannelReplyHost } from "../app/channelreplyhost";

export const PANE_DEAL = "018f3a1b-0000-7000-8000-00000000d0a1";
export const PANE_CONTACT = "018f3a1b-0000-7000-8000-00000000c0a1";
export const PANE_MESSAGE = "018f3a1b-0000-7000-8000-00000000a0a1";

export const PANE_WORDS = { title: "Margince draft", send: "Send reply" };

/** The model's answer to the buyer's question, which the panel opens on. */
export const PANE_DRAFT: components["schemas"]["EmailDraft"] = {
  subject: "Re: Q3 numbers",
  body: "Guten Tag Frau Kessler, the comparison you asked for is attached.",
  to: ["ana@kessler.test"],
  ai_generated: true,
  ai_disclosure: "Drafted with AI assistance. Review before sending.",
  voice_profile_version: null,
  draft_ref: "vd-pane",
};

const MESSAGE: components["schemas"]["Activity"] = {
  id: PANE_MESSAGE,
  kind: "email",
  direction: "inbound",
  subject: "Q3 numbers",
  occurred_at: "2026-08-31T05:00:00Z",
  occurred_precision: "instant",
  offers_email: true,
  writable: true,
  is_done: false,
  source: "manual",
  captured_by: "human:018f3a1b-0000-7000-8000-000000000001",
  created_at: "2026-08-31T05:00:00Z",
  updated_at: "2026-08-31T05:00:00Z",
};

const RECIPIENT: components["schemas"]["ReplyRecipient"] = {
  full_name: "Ana Kessler",
  first_name: "Ana",
  address: "ana@kessler.test",
  mailbox_user_ids: [],
  viewer_on_conversation: true,
  deal_owner_user_id: null,
};

const SIGN_OFF: components["schemas"]["EmailSignOff"] = {
  text: "Best regards\nJonas",
  kind: "closing",
};

/** Every read the panel's composer makes, and a send the story may answer. */
export function stubPaneComposer(routes: RouteMap = {}): void {
  installFetchStub(
    {
      "GET /me": meRoute({
        activity: ["read", "create"],
        deal: ["read"],
        contact: ["read"],
      }),
      "GET /connectors": () => jsonResponse(CONNECTED_ROSTER),
      "GET /voice-profiles": () => jsonResponse(emptyPage),
      "GET /shared-mailboxes/replyable": () => jsonResponse({ data: [] }),
      "GET /activities": () => jsonResponse(emptyPage),
      "GET /users": () => jsonResponse(emptyPage),
      [`GET /deals/${PANE_DEAL}`]: () =>
        jsonResponse(deal(PANE_DEAL, "Pilot rollout")),
      [`GET /activities/${PANE_MESSAGE}`]: () => jsonResponse(MESSAGE),
      [`GET /activities/${PANE_MESSAGE}/reply-recipient`]: () =>
        jsonResponse(RECIPIENT),
      [`POST /activities/${PANE_MESSAGE}/draft-email`]: () =>
        jsonResponse(PANE_DRAFT),
      "POST /emails:sign-off": () => jsonResponse(SIGN_OFF),
      "GET /mail-drafts": () => new Response(null, { status: 204 }),
      "PUT /mail-drafts": (body) =>
        jsonResponse({
          ...(body as object),
          id: "018f3a1b-0000-7000-8000-00000000f0a1",
          version: 1,
          agent_drafted: false,
          created_at: "2026-08-31T05:00:00Z",
          updated_at: "2026-08-31T05:00:00Z",
        }),
      ...routes,
    },
    refuseUnrouted,
  );
}

/** The composer in a panel the width of the Worklist drawer's focus side. */
export function PaneComposer() {
  return (
    <StoryProviders>
      <div className="home-focus">
        <ComposeWindow
          activityId={PANE_MESSAGE}
          entityType="deal"
          entityId={PANE_DEAL}
          contactId={PANE_CONTACT}
          intent="Ana Kessler asked for the Q3 comparison."
          draftOnOpen
          pane={PANE_WORDS}
          open
          onClose={() => {}}
        />
      </div>
    </StoryProviders>
  );
}
