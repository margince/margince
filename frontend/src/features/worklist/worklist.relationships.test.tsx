// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The optional reconnections section names each quiet contact and offers the
// verbs the server sent.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { renderWithQueryClient } from "../../testing/queryrender";
import { day, row, stub } from "../../testing/worklist.testkit";
import { OptionalRelationships } from "./worklist.relationships";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const quiet = (id: string, title: string, days: number) =>
  row({
    id,
    source: "relationship_decay",
    category: "relationships",
    level: 6,
    title,
    consequence: "data_drifts",
    because: [{ kind: "quiet_days", value: { kind: "days", days } }],
    actions: ["open", "dismiss"],
  });

it("names each quiet contact, says more exist, and offers Dismiss all and Stop following", async () => {
  stub(day());
  renderWithQueryClient(
    <OptionalRelationships
      owner=""
      scope="mine"
      day={day({
        optional_relationships: [
          quiet("01930000-0000-7000-8000-000000000031", "Demo contact", 180),
          quiet(
            "01930000-0000-7000-8000-000000000032",
            "Second demo contact",
            120,
          ),
        ],
        optional_relationships_more_available: true,
      })}
    />,
  );
  expect(screen.getByText(en["worklist.relationships.optional"])).toBeVisible();
  expect(screen.getByText("No recent contact with Demo contact")).toBeVisible();
  expect(screen.getByText(en["worklist.relationships.more"])).toBeVisible();
  expect(
    screen.getByRole("button", { name: en["worklist.verb.dismissAll"] }),
  ).toBeVisible();
  const [menu] = screen.getAllByRole("button", { name: /^More actions for/ });
  await userEvent.setup().click(menu);
  expect(
    screen.getByRole("button", { name: en["worklist.verb.stopFollowing"] }),
  ).toBeVisible();
});
