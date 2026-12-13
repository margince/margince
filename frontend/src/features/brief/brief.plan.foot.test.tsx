/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { StoryProviders } from "../../testing/story-utils";
import { PlanFoot } from "./brief.plan.foot";

afterEach(cleanup);

function foot(over: Partial<Parameters<typeof PlanFoot>[0]>) {
  render(
    <StoryProviders>
      <PlanFoot
        editable
        staged={0}
        unsaved={0}
        saving={false}
        onSave={() => undefined}
        {...over}
      />
    </StoryProviders>,
  );
}

it("names how many ticked rows one Save sends, with no refusal beside it", () => {
  foot({ staged: 2 });
  expect(screen.getByRole("button", { name: "Save 2 changes" })).toBeTruthy();
  expect(screen.queryByText(en["plan.refusedTitle"])).toBeNull();
});

it("keeps the refusal and drops the button once the week has closed under the save", () => {
  foot({ editable: false, staged: 2, unsaved: 2 });
  expect(screen.getByText(en["plan.refusedTitle"])).toBeTruthy();
  expect(
    screen.getByText(en["plan.saveRefused_other"].replace("{count}", "2")),
  ).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("says one refused save in the singular and keeps the selection", () => {
  foot({ editable: false, staged: 1, unsaved: 1 });
  expect(screen.getByText(en["plan.saveRefused_one"])).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});
