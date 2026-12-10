// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, useT } from "../i18n";
import { contactEmailRows, mapContactUpdate } from "./contactformfields";
import { type FormRows, RecordFormBody } from "./create";

afterEach(cleanup);

function EditForm({
  onSubmit,
}: Readonly<{
  onSubmit: (values: Record<string, string>, rows?: FormRows) => void;
}>) {
  const t = useT();
  const [values, setValues] = useState<Record<string, string>>({});
  const [rows, setRows] = useState<FormRows>({
    emails: [{ email: "ada@example.test", email_type: "work", is_primary: "" }],
  });
  return (
    <RecordFormBody
      fields={[contactEmailRows(t)]}
      values={values}
      setValues={setValues}
      rows={rows}
      setRows={setRows}
      pending={false}
      error={null}
      onSubmit={onSubmit}
      onClose={vi.fn()}
      intent="save"
    />
  );
}

describe("an edit form with one stored row that is not marked primary", () => {
  it("offers no Primary choice, and the save sends that row as primary", () => {
    const onSubmit = vi.fn();
    render(
      <LocaleProvider initial="en">
        <EditForm onSubmit={onSubmit} />
      </LocaleProvider>,
    );
    expect(screen.queryByRole("radio")).toBeNull();
    const form = document.querySelector("form");
    if (!(form instanceof HTMLFormElement)) throw new Error("no form is drawn");
    fireEvent.submit(form);
    const [values, rows] = onSubmit.mock.lastCall ?? [];
    expect(mapContactUpdate(values, rows).emails).toEqual([
      {
        email: "ada@example.test",
        email_type: "work",
        is_primary: true,
        position: 0,
      },
    ]);
  });
});
