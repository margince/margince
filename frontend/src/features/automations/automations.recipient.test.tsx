/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { configuredAutomation } from "./automations.fixtures";
import { AutomationRecipientSummary } from "./automations.recipient";

afterEach(cleanup);

function summary(recipient: string, owner: boolean) {
  render(
    <StoryProviders>
      <AutomationRecipientSummary
        action="create_task"
        automation={{
          ...configuredAutomation("au-2", Date.parse("2026-12-01T10:00:00Z")),
          key: "renewal_reminder",
          params: { recipient },
          ...(owner ? {} : { owner_id: undefined }),
        }}
      />
    </StoryProviders>,
  );
}

it("says a task goes to the record's owner when the rule names the owner", () => {
  summary("record_owner", true);
  expect(
    screen.getByText(englishCopy["auto.recipient.tasksToOwner"]),
  ).toBeVisible();
});

it("says a task goes to the authorizer before anyone has authorized the rule", () => {
  summary("authorizer", false);
  expect(
    screen.getByText(englishCopy["auto.recipient.tasksToAuthorizer"]),
  ).toBeVisible();
});
