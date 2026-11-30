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

it("states one reason on the refused verbs, in their description and title", async () => {
  installFetchStub({
    "GET /me": meRoute({ lead: ["read", "update"] }, { seat: "full" }),
    "GET /leads/l-1": () => jsonResponse(LEAD),
  });
  render(
    <StoryProviders>
      <Verbs />
    </StoryProviders>,
  );
  const why = en["record.actionRefused"];
  const log = await screen.findByRole("button", { name: en["log.title"] });
  await waitFor(() => expect(log).toHaveAccessibleDescription(why));
  expect(log).toHaveAttribute("title", `${en["log.title"]}. ${why}`);
  const email = screen.getByRole("button", {
    name: en["contact.action.email"],
  });
  expect(email).toHaveAccessibleDescription(why);
});
