/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { IntroDecisionDrawer } from "./introdecision";
import type { IntroRequest } from "./introrequests";

const request: IntroRequest = {
  id: "3f7c1a90-0000-4000-8000-00000000a001",
  contact_id: "3f7c1a90-0000-4000-8000-00000000c001",
  origin: "asked",
  requester_user_id: "3f7c1a90-0000-4000-8000-00000000u001",
  requester_display_name: "Jonas Weber",
  introducer_user_id: "3f7c1a90-0000-4000-8000-00000000u002",
  route_type: "direct",
  note_generated_by: "human",
  note_ai_generated: false,
  name_drop_allowed: false,
  fallback_policy: "none",
  status: "requested",
  requested_at: "2026-08-13T09:00:00Z",
  due_at: "2026-08-20T09:00:00Z",
  version: 1,
};

afterEach(cleanup);

it("keeps the drawer open on a refused answer and shows the server's cause", async () => {
  const user = userEvent.setup();
  const closed = vi.fn();
  installFetchStub({
    "GET /me": meRoute({ contact: ["read", "update"] }),
    [`POST /intro-requests/${request.id}/decision`]: () =>
      jsonResponse(
        {
          title: "Conflict",
          status: 409,
          detail: "The ask was withdrawn by its requester.",
        },
        409,
      ),
  });
  render(
    <StoryProviders>
      <IntroDecisionDrawer
        contactId={request.contact_id}
        contactName="Dana Buyer"
        request={request}
        open
        onClose={closed}
      />
    </StoryProviders>,
  );

  await user.click(
    await screen.findByRole("button", {
      name: en["contact.intro.decideAction"],
    }),
  );

  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain(en["contact.intro.decideNotSaved"]);
  expect(alert.textContent).toContain(
    "The ask was withdrawn by its requester.",
  );
  expect(closed).not.toHaveBeenCalled();
});
