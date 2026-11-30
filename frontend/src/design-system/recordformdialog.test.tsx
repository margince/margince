/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button, TextInput } from "./atoms";
import { RecordFormDialog } from "./recordformdialog";

afterEach(cleanup);

function drawn(fieldCount: number) {
  render(
    <LocaleProvider initial="en">
      <RecordFormDialog
        open
        title="New company"
        onClose={() => undefined}
        fieldCount={fieldCount}
        form={
          <form id="record-form">
            <TextInput aria-label="Display name" />
          </form>
        }
        actions={
          <Button variant="primary" type="submit" form="record-form">
            Create
          </Button>
        }
      />
    </LocaleProvider>,
  );
}

describe("RecordFormDialog", () => {
  it("draws a short form as a centred dialog", () => {
    drawn(4);
    expect(screen.getByRole("dialog").className).toContain("modal-form");
  });

  it("draws a long form as a drawer", () => {
    drawn(8);
    expect(screen.getByRole("dialog").className).toContain("modal-drawer");
  });
});
