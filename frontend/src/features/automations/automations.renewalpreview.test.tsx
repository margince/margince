/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { StoryProviders } from "../../testing/story-utils";
import { RenewalPreviewDetails } from "./automations.renewalpreview";

afterEach(cleanup);

const renewal = {
  missing_dates: 2,
  recurs_yearly: false,
  samples: [
    {
      entity_id: "customer-1",
      occurrence_date: "2027-01-05",
      reminder_date: "2026-12-06",
    },
  ],
};

function preview(value: typeof renewal) {
  render(
    <StoryProviders>
      <RenewalPreviewDetails renewal={value} />
    </StoryProviders>,
  );
}

it("counts the records with no renewal date and names the next reminder", () => {
  preview(renewal);
  expect(
    screen.getByText("2 visible records have no renewal date"),
  ).toBeVisible();
  expect(screen.getByText(/^Remind on /)).toBeVisible();
});

it("counts the records with no renewal date when no reminder can be named", () => {
  preview({ missing_dates: 4, recurs_yearly: false, samples: [] });
  expect(
    screen.getByText("4 visible records have no renewal date"),
  ).toBeVisible();
  expect(screen.queryByText(/^Remind on /)).toBeNull();
});
