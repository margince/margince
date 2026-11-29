// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { openChoiceDialog } from "../../testing/choicedialog.testkit";
import { SEEDED_ASSIGNABLE_ROLES } from "../../testing/roles.testkit";
import { backend, render } from "./users-admin.testkit";
import type { User } from "./users-members";
import { MemberRole } from "./users-rolecell";

const DANA: User = {
  id: "u-1",
  email: "dana@brandt.example",
  display_name: "Dana Kessler",
  timezone: "",
  status: "active",
  is_agent: false,
  roles: ["rep"],
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("marks the role a member holds as the chosen option in the chooser", async () => {
  const user = userEvent.setup();
  vi.stubGlobal("fetch", backend([]));
  render(
    <MemberRole member={DANA} roles={SEEDED_ASSIGNABLE_ROLES} refusal={null} />,
  );
  const roleOf = /Dana Kessler’s role/;
  const { chooser } = await openChoiceDialog(
    user,
    roleOf,
    await screen.findByRole("button", { name: roleOf }),
  );
  await user.click(chooser);

  const held = await screen.findByRole("option", { name: "User" });
  expect(held.getAttribute("aria-selected")).toBe("true");
});
