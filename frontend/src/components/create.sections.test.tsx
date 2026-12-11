// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import {
  type CreateField,
  CreateRecordModal,
  type FormSection,
} from "./create";
import { refusalTitle } from "./create.sections";

afterEach(cleanup);

const ONE_IS_ENOUGH = "Give an email or a phone.";

const reach: FormSection = {
  key: "reach",
  label: "create.reachBy",
  hint: "create.reachByHint",
  validate: (values) =>
    values.email?.trim() || values.phone?.trim() ? undefined : ONE_IS_ENOUGH,
};
const more: FormSection = {
  key: "more",
  label: "create.moreDetails",
  fold: true,
};

const fields: CreateField[] = [
  { key: "name", labelText: "Name", type: "text" },
  { key: "email", labelText: "Email", type: "email", section: reach },
  { key: "phone", labelText: "Phone", type: "text", section: reach },
  { key: "title", labelText: "Title", type: "text", section: more },
  {
    key: "city",
    labelText: "City",
    type: "text",
    section: more,
    required: true,
  },
];

function open(
  props: Partial<{
    onSubmit: () => void;
    fieldRefusals: ReadonlyMap<string, string>;
    refusedAt: number;
  }> = {},
) {
  const onSubmit = props.onSubmit ?? vi.fn();
  const view = (refusals = props) => (
    <LocaleProvider initial="en">
      <CreateRecordModal
        open
        onClose={() => {}}
        title="New contact"
        fields={fields}
        pending={false}
        error={null}
        onSubmit={onSubmit}
        fieldRefusals={refusals.fieldRefusals}
        refusedAt={refusals.refusedAt}
        header={(values) => <p>Saving {values.name || "a new contact"}</p>}
      />
    </LocaleProvider>
  );
  const rendered = render(view());
  return {
    onSubmit,
    rerender: (next: typeof props) => rendered.rerender(view(next)),
  };
}

const box = (name: string) =>
  screen.getByRole("textbox", { name: new RegExp(`^${name}`) });
const fold = () =>
  screen.getByText(en["create.moreDetails"]).closest("details");
function form(): HTMLFormElement {
  const found = document.querySelector("form");
  if (!(found instanceof HTMLFormElement)) throw new Error("no form is drawn");
  return found;
}

describe("a record form's sections", () => {
  it("draws a group under its legend, with its hint", () => {
    open();
    const group = screen.getByRole("group", { name: en["create.reachBy"] });
    expect(group).toContainElement(box("Email"));
    expect(group).toHaveAccessibleDescription(en["create.reachByHint"]);
  });

  it("draws the header from the live answers, first", () => {
    open();
    expect(screen.getByText("Saving a new contact")).toBeVisible();
    fireEvent.change(box("Name"), { target: { value: "Ada" } });
    expect(screen.getByText("Saving Ada")).toBeVisible();
  });

  it("says a group's rule once under it, on every control of the group", () => {
    const { onSubmit } = open();
    fireEvent.change(box("City"), { target: { value: "Berlin" } });
    fireEvent.submit(form());
    expect(onSubmit).not.toHaveBeenCalled();
    const said = screen.getAllByText(ONE_IS_ENOUGH);
    expect(said).toHaveLength(1);
    for (const control of [box("Email"), box("Phone")]) {
      expect(control).toHaveAttribute("aria-invalid", "true");
      expect(control.getAttribute("aria-describedby")).toContain(said[0]?.id);
    }
    expect(document.activeElement).toBe(box("Email"));
  });

  it("drops the group's rule once a field of the group is edited", () => {
    open();
    fireEvent.submit(form());
    fireEvent.change(box("Phone"), { target: { value: "+49 30 1" } });
    expect(screen.queryByText(ONE_IS_ENOUGH)).toBeNull();
    expect(box("Email")).not.toHaveAttribute("aria-invalid");
  });

  it("keeps a fold shut until the reader opens it", () => {
    open();
    expect(fold()).not.toHaveAttribute("open");
  });

  it("opens a fold whose field the form refused, and focuses that field", () => {
    open();
    fireEvent.change(box("Email"), { target: { value: "ada@demo.test" } });
    fireEvent.submit(form());
    expect(fold()).toHaveAttribute("open");
    expect(document.activeElement).toBe(box("City"));
  });

  it("opens a fold whose field the server refused, and focuses that field", () => {
    const { rerender } = open();
    rerender({
      fieldRefusals: new Map([["title", "Title is too long."]]),
      refusedAt: 1,
    });
    expect(fold()).toHaveAttribute("open");
    expect(screen.getByText("Title is too long.")).toBeVisible();
    expect(document.activeElement).toBe(box("Title"));
  });

  it("sends the answers of every section as one form", () => {
    const { onSubmit } = open();
    fireEvent.change(box("Email"), { target: { value: "ada@demo.test" } });
    fireEvent.change(box("City"), { target: { value: "Berlin" } });
    fireEvent.submit(form());
    expect(onSubmit).toHaveBeenCalledWith(
      { email: "ada@demo.test", city: "Berlin" },
      {},
      { another: false },
    );
  });
});

describe("refusalTitle", () => {
  const name = (key: string) =>
    key === "search.kind.company" ? "Company" : key;

  it("names the record a create was making", () => {
    expect(refusalTitle("search.kind.company", name)).toEqual({
      titleKey: "create.notSavedNamed",
      titleValues: { record: "Company" },
    });
  });

  it("falls back to the generic title for an edit or an unnamed record", () => {
    expect(refusalTitle(undefined, name)).toEqual({
      titleKey: "create.notSaved",
    });
  });
});

describe("a group's rule that reads another group's rows", () => {
  const byRows: FormSection = {
    ...reach,
    validate: (values, rows) =>
      values.email?.trim() || rows.emails?.some((row) => row.email?.trim())
        ? undefined
        : ONE_IS_ENOUGH,
  };
  const withRows: CreateField[] = [
    { key: "email", labelText: "Email", type: "email", section: byRows },
    {
      key: "emails",
      labelText: "More emails",
      type: "repeatable",
      addLabel: "field.addEmail",
      section: more,
      rowFields: [{ key: "email", label: "create.email", type: "email" }],
    },
  ];

  it("drops its refusal once a row satisfies the rule", () => {
    render(
      <LocaleProvider initial="en">
        <CreateRecordModal
          open
          onClose={() => {}}
          title="New contact"
          fields={withRows}
          pending={false}
          error={null}
          onSubmit={() => {}}
        />
      </LocaleProvider>,
    );
    fireEvent.submit(form());
    expect(screen.getByText(ONE_IS_ENOUGH)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: en["field.addEmail"] }));
    fireEvent.change(screen.getAllByRole("textbox", { name: /^Email/ })[1], {
      target: { value: "ada@demo.test" },
    });
    expect(screen.queryByText(ONE_IS_ENOUGH)).toBeNull();
  });
});
