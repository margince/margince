/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { formatFixture } from "../../testing/import.fixtures";
import { meFixture } from "../../testing/mefixture";
import { ImportCard } from "./import";
import { jsonResponse, render, stubRoutes } from "./import.testkit";

const CONTACT = "c-ada";
const RUN_PAGE = "#/settings/import/run";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.restoreAllMocks();
  globalThis.location.hash = "";
});

const activityProfile = {
  run_id: "019ff-run",
  source_ref: "ws/import/acts",
  object: "activity",
  file_name: "calls.csv",
  rows_profiled: 2,
  row_count: 2,
  columns: [
    { header: "subject", fill_rate: 1, samples: ["Call"] },
    { header: "occurred_at", fill_rate: 1, samples: ["2025-03-02"] },
  ],
  suggested_mapping: { subject: "subject", occurred_at: "occurred_at" },
  targets: ["subject", "occurred_at", "links"],
};

const withActivities = {
  ...formatFixture,
  order: [...formatFixture.order, "activity"],
  files: [
    ...formatFixture.files,
    {
      file: "activities.csv",
      object: "activity",
      columns: ["subject", "occurred_at", "links"].map((name) => ({
        name,
        description: `The activity's ${name}.`,
        required_on_new_row: name !== "subject",
        custom: false,
      })),
    },
  ],
};

describe("importing activities from a contact's page", () => {
  it("opens the import on a contact with the type preset and no links column needed", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    const sent = stubRoutes({
      "GET /me": () =>
        jsonResponse(
          meFixture({
            roles: ["admin"],
            allow: { import_run: ["create", "update", "read"] },
          }),
        ),
      "GET /imports/format": () => jsonResponse(withActivities),
      [`GET /contacts/${CONTACT}`]: () =>
        jsonResponse({ id: CONTACT, full_name: "Ada Lovelace" }),
      "POST /imports/sources": () => jsonResponse(activityProfile),
    });
    globalThis.location.hash = `${RUN_PAGE}?object=activity&contact=${CONTACT}`;
    render(<ImportCard subpage="run" />);

    expect(
      await screen.findByText("Importing into Ada Lovelace"),
    ).toBeVisible();
    await user.upload(
      await screen.findByLabelText(en["import.hub.uploadLabel"]),
      new File(["subject,occurred_at\nCall,2025-03-02\n"], "calls.csv"),
    );
    await user.click(await screen.findByRole("button", { name: /Next: map/ }));
    await user.click(await screen.findByRole("button", { name: "Run test" }));

    const upload = sent.find((one) => one.path === "POST /imports/sources");
    expect(JSON.stringify(upload?.body)).toContain("activity");
    const saves = await waitFor(() => {
      const patches = sent
        .filter((one) => one.path.startsWith("PATCH /imports/"))
        .map((one) => one.body);
      expect(patches).toContainEqual(
        expect.objectContaining({
          preset_links: [{ type: "contact", id: CONTACT }],
        }),
      );
      return patches;
    });
    expect(
      JSON.stringify(saves),
      "no links column is mapped to a target",
    ).not.toContain('"links"');
  });
});
