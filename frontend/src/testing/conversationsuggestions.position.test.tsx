// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ContactRail } from "../features/contacts/contactrail";
import { LeadDetails } from "../features/leads/leaddetails";
import { useLeadPatch } from "../features/leads/leads.patch";
import { lead } from "../features/leads/leads.testkit";
import { en } from "../i18n/en";
import { view } from "./contactpage.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "./story-utils";

function Lead() {
  const writer = useLeadPatch(lead, lead.id, () => undefined);
  return <LeadDetails lead={lead} writer={writer} />;
}
afterEach(cleanup);
it.each(["contact", "lead"])(
  "offers missing recipients before the %s details",
  async (kind) => {
    const id = kind === "contact" ? view.contact.id : lead.id;
    installFetchStub({
      "GET /me": meRoute({
        contact: ["read", "create"],
        lead: ["read"],
        activity: ["read"],
      }),
      [`GET /${kind}s/${id}/conversation-suggestions`]: () =>
        jsonResponse({
          data: [
            {
              address: "bob@buyer.test",
              display_name: "Bob Buyer",
              activity_id: "mail",
            },
          ],
        }),
    });
    render(
      <StoryProviders>
        {kind === "contact" ? (
          <ContactRail
            view={view}
            consent={{ guard: undefined, loading: false, failed: false }}
            writeRefusalId="refusal"
          />
        ) : (
          <Lead />
        )}
      </StoryProviders>,
    );
    const heading = await screen.findByRole("heading", {
      name: en["conversationSuggestions.title"],
    });
    const panel = heading.closest("section");
    const details = document.querySelector(".recorddetails");
    if (!panel || !details)
      throw new Error("Missing recipient box or record details");
    expect(
      panel.compareDocumentPosition(details) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).not.toBe(0);
  },
);
