// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { composeStories } from "@storybook/react-vite";
import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import * as shell from "./App.recordfocus.stories";
import * as contact from "./features/contacts/contactfocus.pane.stories";
import * as deal from "./features/deals/deal360/dealfocus.pane.stories";
import * as lead from "./features/leads/leadfocus.pane.stories";

afterEach(cleanup);

const card = () =>
  document.querySelector(".focus-card:not(.focus-card-skeleton)");

describe.each([
  ["deal", composeStories(deal)],
  ["lead", composeStories(lead)],
  ["contact", composeStories(contact)],
])("the %s's Focus card in a pane", (_, { Busy, Loading, ReadFailed }) => {
  it("draws the card without a verb row", async () => {
    render(<Busy />);
    await waitFor(() => expect(card()).not.toBeNull(), { timeout: 5000 });
    expect(document.querySelector(".focus-card-verbs")).toBeNull();
  });

  it("holds the card's skeleton while the record is read", () => {
    render(<Loading />);
    expect(document.querySelector(".focus-card-skeleton")).not.toBeNull();
  });

  it("says in one line that the record could not be read", async () => {
    render(<ReadFailed />);
    await waitFor(
      () => expect(document.querySelector(".t-danger")).not.toBeNull(),
      { timeout: 5000 },
    );
    expect(card()).toBeNull();
  });
});

it("draws a record's card through the shell's host", async () => {
  const { DealCard } = composeStories(shell);
  render(<DealCard />);
  await waitFor(() => expect(card()).not.toBeNull(), { timeout: 5000 });
  expect(document.querySelector(".focus-card-verbs")).toBeNull();
});
