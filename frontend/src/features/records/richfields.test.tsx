/** @vitest-environment happy-dom */
import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  type CreateField,
  type FormRows,
  RecordFormBody,
} from "../../components/create";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";

// Repeatable-row fields (P-15 foundation): emails/phones/domains as
// {value,type,is_primary} rows, threaded through the shared create/edit form
// via the ripple-free `rows`/`setRows` second channel — scalar `values` stays
// untouched so every existing screen's create callback keeps working.

afterEach(() => {
  cleanup();
});

function render(ui: ReactNode) {
  return rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);
}

const emailsField: CreateField = {
  key: "emails",
  label: "create.email",
  type: "repeatable",
  addLabel: "field.addEmail",
  rowFields: [
    { key: "email", label: "create.email", type: "email", required: true },
    {
      key: "email_type",
      label: "field.emailType",
      type: "select",
      options: [
        { value: "work", label: "Work" },
        { value: "personal", label: "Personal" },
      ],
    },
  ],
  primaryKey: "is_primary",
};

function Harness({
  fields,
  onSubmit,
  dialog,
}: Readonly<{
  fields: CreateField[];
  onSubmit: (values: Record<string, string>, rows?: FormRows) => void;
  dialog?: { open: boolean; title: string };
}>) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [rows, setRows] = useState<FormRows>({});
  return (
    <RecordFormBody
      fields={fields}
      values={values}
      setValues={setValues}
      rows={rows}
      setRows={setRows}
      pending={false}
      error={null}
      onSubmit={onSubmit}
      onClose={vi.fn()}
      intent="create"
      dialog={dialog}
    />
  );
}

describe("repeatable-row fields", () => {
  it("adds a blank row when Add is clicked", async () => {
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    expect(screen.queryByLabelText("Email")).toBeNull();
    await userEvent.click(screen.getByText("Add email"));
    expect(screen.getByLabelText("Email *")).toBeTruthy();
    expect(screen.getByLabelText("Type")).toBeTruthy();
  });

  it("names the group above its rows outside a dialog", () => {
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    expect(screen.getByText("Email")).toBeTruthy();
  });

  it("leaves the naming to a dialog that edits this field alone", () => {
    render(
      <Harness
        fields={[emailsField]}
        onSubmit={vi.fn()}
        dialog={{ open: true, title: "Email" }}
      />,
    );
    expect(screen.getAllByText("Email")).toHaveLength(1);
    expect(screen.getByRole("heading", { name: "Email" })).toBeTruthy();
  });

  it("names the group in a dialog that holds other fields too", () => {
    render(
      <Harness
        fields={[{ key: "full_name", label: "create.fullName" }, emailsField]}
        onSubmit={vi.fn()}
        dialog={{ open: true, title: "New contact" }}
      />,
    );
    expect(screen.getByText("Email")).toBeTruthy();
  });

  it("keeps every row's fields named once later rows hide their labels", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    expect(screen.getAllByLabelText("Email *")).toHaveLength(2);
    expect(screen.getAllByLabelText("Type")).toHaveLength(2);
  });

  it("updates a row's values as the user types and selects", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.type(screen.getByLabelText("Email *"), "a@x.test");
    await pickOption(user, screen.getByLabelText("Type"), "Work");
    expect((screen.getByLabelText("Email *") as HTMLInputElement).value).toBe(
      "a@x.test",
    );
    // The dropdown carries its value on its closed face, not in a `value`
    // property — the trigger's only text is the label of what is chosen.
    expect(screen.getByLabelText("Type").textContent).toBe("Work");
  });

  it("marks exactly one row primary", async () => {
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await userEvent.click(screen.getByText("Add email"));
    await userEvent.click(screen.getByText("Add email"));
    const radios = screen.getAllByRole("radio", {
      name: "Primary",
    }) as HTMLInputElement[];
    expect(radios).toHaveLength(2);
    await userEvent.click(radios[0]);
    expect(radios[0].checked).toBe(true);
    expect(radios[1].checked).toBe(false);
    await userEvent.click(radios[1]);
    expect(radios[0].checked).toBe(false);
    expect(radios[1].checked).toBe(true);
  });

  it("removes a row", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    expect(screen.getAllByLabelText("Email *")).toHaveLength(2);
    await user.click(screen.getByRole("button", { name: "Remove row 1" }));
    expect(screen.getAllByLabelText("Email *")).toHaveLength(1);
  });

  it("reorders rows and submits them in the new order", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<Harness fields={[emailsField]} onSubmit={onSubmit} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    const emails = screen.getAllByLabelText("Email *");
    await user.type(emails[0], "first@x.test");
    await user.type(emails[1], "second@x.test");

    // Move the second row up so it leads; the array order is what the save maps
    // to each row's position, so the submitted list carries the new order.
    await user.click(screen.getByRole("button", { name: "Move row 2 up" }));
    expect(screen.getByRole("status").textContent).toBe("Moved to position 1");

    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(onSubmit).toHaveBeenCalledWith(
      {},
      {
        emails: [{ email: "second@x.test" }, { email: "first@x.test" }],
      },
      { another: false },
    );
  });

  it("disables move-up on the first row and move-down on the last", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    expect(
      screen.getByRole("button", { name: "Move row 1 up" }),
    ).toHaveProperty("disabled", true);
    expect(
      screen.getByRole("button", { name: "Move row 2 down" }),
    ).toHaveProperty("disabled", true);
  });

  it("keeps focus on the row that moved, not the slot it left", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    for (let i = 0; i < 3; i++) {
      await user.click(screen.getByText("Add email"));
    }
    // Move the third row up into the middle. Focus must follow it — otherwise a
    // second press would act on whatever row slid into row 3's old position.
    await user.click(screen.getByRole("button", { name: "Move row 3 up" }));
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Move row 2 up" }),
    );
  });

  it("moves focus off the edge button its own move disabled", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    for (let i = 0; i < 3; i++) {
      await user.click(screen.getByText("Add email"));
    }
    // Row 2 to the top disables its own up button, so focus lands on the down
    // button of that row rather than falling to <body>.
    await user.click(screen.getByRole("button", { name: "Move row 2 up" }));
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Move row 1 down" }),
    );
  });

  it("keeps focus at the removed row's position", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    for (let i = 0; i < 3; i++) {
      await user.click(screen.getByText("Add email"));
    }
    // The pressed button leaves the DOM with its row, which would drop focus
    // to <body>; it lands on the remove control of the row that slides into
    // the vacated position instead.
    await user.click(screen.getByRole("button", { name: "Remove row 1" }));
    expect(screen.getAllByLabelText("Email *")).toHaveLength(2);
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Remove row 1" }),
    );
  });

  it("moves focus to the new last row when the last row is removed", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByRole("button", { name: "Remove row 2" }));
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Remove row 1" }),
    );
  });

  it("returns focus to Add when the only row is removed", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByRole("button", { name: "Remove row 1" }));
    expect(document.activeElement).toBe(screen.getByText("Add email"));
  });

  it("moves focus into the first field of a freshly added row", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    await user.click(screen.getByText("Add email"));
    // Focus follows the row the press created rather than staying on Add, so
    // a keyboard user types into the new row without tabbing backwards.
    expect(document.activeElement).toBe(screen.getAllByLabelText("Email *")[1]);
  });

  it("collects the rows for submission", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<Harness fields={[emailsField]} onSubmit={onSubmit} />);
    await user.click(screen.getByText("Add email"));
    await user.type(screen.getByLabelText("Email *"), "a@x.test");
    await pickOption(user, screen.getByLabelText("Type"), "Work");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(onSubmit).toHaveBeenCalledWith(
      {},
      { emails: [{ email: "a@x.test", email_type: "work" }] },
      { another: false },
    );
  });

  // One row has nothing to order or choose between, and the group's label
  // already names its box.
  it("offers Primary and the move buttons only once there are two rows", async () => {
    const user = userEvent.setup();
    render(<Harness fields={[emailsField]} onSubmit={vi.fn()} />);
    await user.click(screen.getByText("Add email"));
    expect(screen.queryByRole("radio", { name: "Primary" })).toBeNull();
    expect(screen.queryByRole("button", { name: /^Move row/ })).toBeNull();
    const label = document.querySelector<HTMLLabelElement>(
      `label[for="${screen.getByLabelText("Email *").id}"]`,
    );
    expect(label?.className).toBe("sr-only");
    await user.click(screen.getByText("Add email"));
    expect(screen.getAllByRole("radio", { name: "Primary" })).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Move row 2 up" })).toBeTruthy();
    expect(label?.className).toBe("t-label");
  });
});
