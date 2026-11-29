/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { render } from "../../testing/settings.testkit";
import { GrantMatrix, type GrantMatrixRow } from "./grantmatrix";

function row(key: string, name: string): GrantMatrixRow {
  return {
    key,
    name,
    grant: { read: true, create: false, update: false, delete: false },
    cellLabel: (action) => `Allow ${name} to ${action}`,
    pending: false,
    onChange: () => {},
  };
}

afterEach(cleanup);

it("heads each titled run of rows with its own row header", () => {
  render(
    <GrantMatrix
      rowHeader="Object"
      sections={[
        { key: "records", title: "Records", rows: [row("deal", "Deals")] },
        {
          key: "ext-notes",
          title: "notes extension",
          rows: [row("ext_notes_signing_key", "Signing key")],
        },
      ]}
      canManage
      readOnlyReason="Your role can read roles but not change them."
      name="Permissions"
    />,
  );
  expect(
    screen.getAllByRole("rowheader", { name: /Records|notes extension/ }),
  ).toHaveLength(2);
});
