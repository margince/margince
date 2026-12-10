/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LeadActions } from "./leads.actions";
import { useLeadPatch } from "./leads.patch";
import { lead } from "./leads.testkit";

afterEach(cleanup);

type Lead = components["schemas"]["Lead"];

const LEAD: Lead = {
  ...lead,
  phone: "+49 40 1234 5678",
  title: "Head of Fleet",
};

function Verbs() {
  const writer = useLeadPatch(LEAD, LEAD.id, () => {});
  return (
    <LeadActions
      lead={LEAD}
      id={LEAD.id}
      writer={writer}
      onQualify={() => {}}
      onDisqualify={() => {}}
      onLogged={() => {}}
      terminalReasonId="lead-terminal"
      emailOpen={false}
      onEmailOpenChange={() => {}}
    />
  );
}

it("leaves the verbs that log out for a role that may not log, with no reason to read", async () => {
  installFetchStub({
    "GET /me": meRoute({ lead: ["read", "update"] }, { seat: "full" }),
    "GET /leads/l-1": () => jsonResponse(LEAD),
  });
  render(
    <StoryProviders>
      <Verbs />
    </StoryProviders>,
  );
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: en["log.title"] })).toBeNull(),
  );
  expect(
    screen.queryByRole("button", { name: en["contact.action.email"] }),
  ).toBeNull();
  expect(screen.queryByText(en["record.actionRefused"])).toBeNull();
});
