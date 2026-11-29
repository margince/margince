// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { render } from "../../testing/settings.testkit";
import { InternalMailHistoryScope } from "./internalmailhistoryscope";

afterEach(cleanup);

// The scope is controlled, so the test holds the value as the settings card does.
function Scope() {
  const [value, setValue] = useState<string | undefined>(undefined);
  return (
    <InternalMailHistoryScope
      value={value}
      disabled={false}
      onChange={setValue}
    />
  );
}

it("asks for the start date once the history import is authorized", async () => {
  const user = userEvent.setup();
  render(<Scope />);
  const since = englishCopy["internalMail.historySince"];
  expect(screen.queryByLabelText(since)).toBeNull();

  await user.click(screen.getByRole("checkbox"));
  expect(screen.getByRole("checkbox")).toBeChecked();
  expect(screen.getByLabelText(since)).toBeVisible();
});
