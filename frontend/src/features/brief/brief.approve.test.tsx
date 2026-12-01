/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  decisionRow,
  lapsed,
  readingsDay,
  singles,
} from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefScreen } from "./brief";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

it("approving the one decision from its drawer takes it off the agenda and keeps the other rows", async () => {
  const approval = singles[1];
  if (!approval) throw new Error("the fixture needs a second single decision");
  let decided = false;
  stubApi({
    "GET /worklist": () =>
      jsonResponse(
        readingsDay({}, [
          ...(decided
            ? []
            : [
                {
                  ...decisionRow(approval.id, false),
                  kind: approval.kind,
                  title: approval.summary ?? approval.kind,
                },
              ]),
          ...readingsDay().queue,
        ]),
      ),
    [`GET /approvals/${approval.id}`]: () => jsonResponse(approval),
    [`POST /approvals/${approval.id}/approve`]: () => {
      decided = true;
      return jsonResponse({ ...approval, status: "approved" });
    },
  });
  const user = userEvent.setup();
  const { container } = render(<BriefScreen />);
  await user.click(await screen.findByRole("button", { name: "Decide" }));
  const drawer = within(await screen.findByRole("dialog"));
  await user.click(
    await drawer.findByRole("button", { name: en["brief.approval.approve"] }),
  );
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "Decide" })).toBeNull(),
  );
  await waitFor(() =>
    expect(
      container.querySelectorAll("#brief-today .brief-triage > li"),
    ).toHaveLength(2),
  );
});

it("opens a lapsed decision with its expiry said and no way to send it", async () => {
  stubApi({
    "GET /worklist": () =>
      jsonResponse(
        readingsDay({}, [
          {
            ...decisionRow(lapsed.id, true),
            kind: lapsed.kind,
            title: lapsed.summary ?? lapsed.kind,
          },
          ...readingsDay().queue,
        ]),
      ),
    [`GET /approvals/${lapsed.id}`]: () => jsonResponse(lapsed),
  });
  const user = userEvent.setup();
  render(<BriefScreen />);
  await user.click(await screen.findByRole("button", { name: "Decide" }));
  const drawer = within(await screen.findByRole("dialog"));
  expect(
    (await drawer.findAllByText(en["decision.expired"])).length,
  ).toBeGreaterThan(0);
  expect(
    drawer.queryByRole("button", { name: en["brief.approval.email"] }),
  ).toBeNull();
});
