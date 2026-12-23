/** @vitest-environment happy-dom */
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import { RecordFields } from "./recordfields";
import type { RecordFieldSave } from "./recordfieldtypes";

afterEach(cleanup);
function wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider
      client={
        new QueryClient({
          defaultOptions: {
            queries: { retry: false },
            mutations: { retry: false },
          },
        })
      }
    >
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
}
const fields = [
  { key: "name", labelText: "Name" },
  { key: "title", labelText: "Title" },
];
const record = {
  id: "record-1",
  version: 1,
  name: "Original",
  title: "Director",
};
function editor(save: RecordFieldSave, current = record) {
  return (
    <RecordFields
      title="Details"
      kind="contact"
      fields={fields}
      record={current}
      canEdit
      save={save}
    />
  );
}

describe("record fields", () => {
  it("saves only the changed field against the version the user started editing", async () => {
    const save = vi.fn<RecordFieldSave>(async () => undefined);
    const user = userEvent.setup();
    const view = render(editor(save), { wrapper });
    await user.click(screen.getByRole("button", { name: /^Change Name/ }));
    await user.clear(screen.getByRole("textbox", { name: "Name" }));
    await user.type(
      screen.getByRole("textbox", { name: "Name" }),
      "My correction",
    );
    view.rerender(editor(save, { ...record, version: 2, title: "CEO" }));
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith({ name: "My correction" }, {}, record),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
  });
  it("retains a failed draft and permits cancelling without another write", async () => {
    const save = vi.fn<RecordFieldSave>(async () => {
      throw new Error("offline");
    });
    const user = userEvent.setup();
    render(editor(save), { wrapper });
    await user.click(screen.getByRole("button", { name: /^Change Name/ }));
    const input = screen.getByRole("textbox", { name: "Name" });
    await user.clear(input);
    await user.type(input, "Keep my work{Enter}");
    await screen.findByRole("alert");
    expect(input).toHaveValue("Keep my work");
    await user.keyboard("{Escape}");
    await user.click(
      await screen.findByRole("button", { name: en["unsaved.discard"] }),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("textbox", { name: "Name" }),
      ).not.toBeInTheDocument(),
    );
    expect(save).toHaveBeenCalledTimes(1);
  });
  it("shows a date field in the reader's format, never the stored ISO day", () => {
    render(
      <RecordFields
        title="Details"
        kind="deal"
        fields={[{ key: "close", labelText: "Expected close", type: "date" }]}
        record={{ id: "d1", version: 1, close: "2026-03-01" }}
        canEdit
        save={vi.fn<RecordFieldSave>(async () => undefined)}
      />,
      { wrapper },
    );
    expect(screen.getByText("1 Mar 2026")).toBeInTheDocument();
    expect(screen.queryByText("2026-03-01")).not.toBeInTheDocument();
  });
  it("renders unset fields, and does not write an unchanged value", async () => {
    const save = vi.fn<RecordFieldSave>(async () => undefined);
    const user = userEvent.setup();
    render(editor(save, { ...record, title: "" }), { wrapper });
    expect(
      screen.getByRole("button", { name: /^Change Title/ }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /^Change Name/ }));
    await user.keyboard("{Enter}");
    expect(save).not.toHaveBeenCalled();
  });
  it("keeps a coupled edit local until Save and preserves all submitted rows", async () => {
    const save = vi.fn<RecordFieldSave>(async () => undefined);
    const user = userEvent.setup();
    render(
      <RecordFields
        title="Details"
        kind="contact"
        record={{
          id: "c-1",
          version: 3,
          emails: [
            { email: "first@example.test" },
            { email: "second@example.test" },
          ],
        }}
        fields={[
          {
            key: "emails",
            labelText: "Email addresses",
            type: "repeatable",
            rowFields: [{ key: "email", label: "create.email", type: "email" }],
            addLabel: "field.addEmail",
          },
        ]}
        canEdit
        save={save}
      />,
      { wrapper },
    );
    await user.click(
      screen.getByRole("button", { name: /^Change Email addresses/ }),
    );
    const inputs = screen.getAllByRole("textbox", { name: /Email/ });
    await user.clear(inputs[0]);
    await user.type(inputs[0], "corrected@example.test");
    expect(save).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(save).toHaveBeenCalledWith(
        {},
        {
          emails: [
            { email: "corrected@example.test" },
            { email: "second@example.test" },
          ],
        },
        expect.objectContaining({ version: 3 }),
      ),
    );
  });
  it("does not offer edits to a reader without permission", () => {
    render(
      <RecordFields
        title="Details"
        kind="contact"
        fields={fields}
        record={record}
        canEdit={false}
        save={async () => undefined}
      />,
      { wrapper },
    );
    expect(screen.getByText("Original")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /Change/ }),
    ).not.toBeInTheDocument();
  });

  it("stacks a value and the link that opens it, editable or not", () => {
    const profile = "https://www.linkedin.com/in/example";
    const css = readFileSync(
      join(
        dirname(fileURLToPath(import.meta.url)),
        "../design-system/fieldgrid.css",
      ),
      "utf8",
    );
    for (const canEdit of [false, true]) {
      const view = render(
        <RecordFields
          title="Details"
          kind="contact"
          fields={[{ key: "linkedin", labelText: "LinkedIn" }]}
          record={{ id: "record-1", version: 1, linkedin: profile }}
          links={{ linkedin: { href: profile, label: "Open profile" } }}
          canEdit={canEdit}
          save={async () => undefined}
        />,
        { wrapper },
      );
      // Inline siblings with no gap read as "…/in/exampleOpen profile". The
      // pair is read off the render, so a renamed class fails here.
      const link = screen.getByRole("link", { name: "Open profile" });
      const value = link.previousElementSibling;
      const pair = `> .${value?.classList[0]} + .${link.classList[0]})`;
      expect(css).toContain(`.fieldgrid-value:has(${pair}`);
      view.unmount();
    }
  });
});

it("marks the one row a refused group save names, not the dialog's foot", async () => {
  const problem = {
    code: "validation_error",
    detail: "refused",
    details: {
      errors: [
        {
          field: "phones[1].phone",
          code: "phone_needs_country_code",
          message: "the number needs its country prefix",
        },
      ],
    },
  };
  const save = vi.fn<RecordFieldSave>(async () => {
    throw new ProblemError(problem, (key) => en[key]);
  });
  const user = userEvent.setup();
  render(
    <RecordFields
      title="Details"
      kind="contact"
      record={{
        id: "c-1",
        version: 3,
        phones: [{ phone: "+49301234567" }, { phone: "+49301234568" }],
      }}
      fields={[
        {
          key: "phones",
          labelText: "Phone numbers",
          type: "repeatable",
          rowFields: [{ key: "phone", label: "create.phone" }],
          addLabel: "field.addPhone",
        },
      ]}
      canEdit
      save={save}
    />,
    { wrapper },
  );
  await user.click(
    screen.getByRole("button", { name: /^Change Phone numbers/ }),
  );
  const [, second] = screen.getAllByRole("textbox", { name: /Phone/ });
  await user.clear(second as HTMLElement);
  await user.type(second as HTMLElement, "0301234567");
  await user.click(screen.getByRole("button", { name: "Save" }));

  const sentence = en["common.phone.needsCountryCode"];
  expect(await screen.findByText(sentence)).toBeVisible();
  expect(screen.getAllByText(sentence)).toHaveLength(1);
  const [kept, refused] = screen.getAllByRole("textbox", { name: /Phone/ });
  expect(refused).toHaveAttribute("aria-invalid", "true");
  expect(kept).not.toHaveAttribute("aria-invalid", "true");
});

it("refuses an address it cannot read and keeps the dialog open", async () => {
  const user = userEvent.setup();
  const save = vi.fn<RecordFieldSave>(async () => undefined);
  render(
    <RecordFields
      title="Details"
      kind="lead"
      fields={[{ key: "email", labelText: "Email", type: "email" }]}
      record={{ id: "l1", email: "valid@example.test" }}
      canEdit
      save={save}
    />,
    { wrapper },
  );
  await user.click(screen.getByRole("button", { name: /^Change Email/ }));
  const input = screen.getByRole("textbox", { name: "Email" });
  expect(input).toHaveAttribute("type", "email");
  await user.clear(input);
  await user.type(input, "invalid");
  await user.click(screen.getByRole("button", { name: "Save" }));
  expect(screen.getByRole("dialog", { name: "Email" })).toBeInTheDocument();
  // The app's own sentence on the field, not the browser's bubble.
  expect(
    await screen.findByText(
      "Enter a full address for Email, like name@company.com.",
    ),
  ).toBeInTheDocument();
  expect(input).toHaveAttribute("aria-invalid", "true");
  expect(save).not.toHaveBeenCalled();
});
it("connects the reference label to its search input", async () => {
  const user = userEvent.setup();
  render(
    <RecordFields
      title="Details"
      kind="company"
      fields={[
        {
          key: "parent_id",
          labelText: "Parent",
          searchTargets: async () => [],
        },
      ]}
      record={{ id: "c1" }}
      canEdit
      save={async () => undefined}
    />,
    { wrapper },
  );
  await user.click(screen.getByRole("button", { name: /^Change Parent/ }));
  const label = document.querySelector("label");
  if (!label) throw new Error("Reference field has no label");
  await user.click(label);
  expect(screen.getByRole("searchbox", { name: "Parent" })).toHaveFocus();
});

it("keeps a rendered group's link in place and pauses its edit while another field saves", async () => {
  const user = userEvent.setup();
  let release = () => {};
  const save = vi.fn<RecordFieldSave>(
    () =>
      new Promise<void>((resolve) => {
        release = resolve;
      }),
  );
  render(
    <RecordFields
      title="Details"
      kind="contact"
      fields={[
        ...fields,
        { key: "tags", labelText: "Tags", type: "multiselect" },
      ]}
      record={{ ...record, tags: "a" }}
      renderValues={{ tags: <a href="https://tags.example">a</a> }}
      canEdit
      save={save}
    />,
    { wrapper },
  );
  expect(screen.getByRole("button", { name: "Change Tags" })).toBeEnabled();
  await user.click(screen.getByRole("button", { name: /^Change Name/ }));
  await user.type(screen.getByRole("textbox", { name: "Name" }), "!{Enter}");
  await waitFor(() => expect(save).toHaveBeenCalled());
  expect(screen.queryByRole("button", { name: "Change Tags" })).toBeNull();
  expect(screen.getByRole("link", { name: "a" })).toBeInTheDocument();
  release();
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Change Tags" })).toBeEnabled(),
  );
});

it("draws a record nobody here may edit with no room for an edit button", () => {
  const { container } = render(
    <RecordFields
      title="Details"
      kind="contact"
      fields={[
        ...fields,
        { key: "tags", labelText: "Tags", type: "multiselect" },
      ]}
      record={{ ...record, tags: "a" }}
      canEdit={false}
      save={async () => undefined}
    />,
    { wrapper },
  );
  expect(screen.getByText("Tags")).toBeInTheDocument();
  expect(container.querySelector(".editable-value")).toBeNull();
});

it("edits a group in a dialog titled by the row, never inside the row", async () => {
  const user = userEvent.setup();
  render(
    <RecordFields
      title="Details"
      kind="contact"
      fields={[{ key: "tags", labelText: "Tags", type: "multiselect" }]}
      record={{ ...record, tags: "a" }}
      renderValues={{ tags: <a href="https://tags.example">a</a> }}
      canEdit
      save={async () => undefined}
    />,
    { wrapper },
  );
  await user.click(screen.getByRole("button", { name: "Change Tags" }));
  const dialog = await screen.findByRole("dialog", { name: "Tags" });
  expect(dialog).not.toContainElement(screen.getByRole("link", { name: "a" }));
  const shown = within(dialog)
    .getAllByText("Tags")
    .filter((label) => !label.classList.contains("sr-only"));
  expect(shown).toHaveLength(1);
});

// The anchor's name is also /me's brand and the settings company profile.
it.each([
  { anchor: true, refreshed: true },
  { anchor: false, refreshed: false },
])(
  "refreshes /me and the company profile after an edit only when is_anchor is $anchor",
  async ({ anchor, refreshed }) => {
    const user = userEvent.setup();
    const client = new QueryClient();
    for (const queryKey of [["me"], ["company"], ["company", "c1"]]) {
      client.setQueryData(queryKey, {});
    }
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <RecordFields
            title="Details"
            kind="company"
            fields={[{ key: "display_name", labelText: "Name" }]}
            record={{
              id: "c1",
              version: 1,
              display_name: "Acme",
              is_anchor: anchor,
            }}
            canEdit
            save={async () => undefined}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    await user.click(screen.getByRole("button", { name: /^Change Name/ }));
    await user.type(screen.getByRole("textbox", { name: "Name" }), "!{Enter}");

    await waitFor(() =>
      expect(client.getQueryState(["company", "c1"])?.isInvalidated).toBe(true),
    );
    expect(client.getQueryState(["me"])?.isInvalidated).toBe(refreshed);
    expect(client.getQueryState(["company"])?.isInvalidated).toBe(refreshed);
  },
);

it("holds a group dialog's corner close and Escape while its save is out", async () => {
  const user = userEvent.setup();
  let release = () => {};
  const save = vi.fn<RecordFieldSave>(
    () =>
      new Promise<void>((resolve) => {
        release = resolve;
      }),
  );
  render(
    <RecordFields
      title="Details"
      kind="contact"
      record={{ id: "c-1", version: 3, emails: [{ email: "a@example.test" }] }}
      fields={[
        {
          key: "emails",
          labelText: "Email addresses",
          type: "repeatable",
          rowFields: [{ key: "email", label: "create.email", type: "email" }],
          addLabel: "field.addEmail",
        },
      ]}
      canEdit
      save={save}
    />,
    { wrapper },
  );
  await user.click(
    screen.getByRole("button", { name: /^Change Email addresses/ }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["history.field.emails"],
  });
  const close = within(dialog).getByRole("button", {
    name: en["common.close"],
  });
  expect(close).toBeEnabled();
  await user.type(within(dialog).getByRole("textbox", { name: /Email/ }), "m");
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(save).toHaveBeenCalled());
  expect(close).toBeDisabled();
  await user.keyboard("{Escape}");
  expect(screen.getByRole("dialog", { name: en["history.field.emails"] })).toBe(
    dialog,
  );
  expect(
    screen.queryByRole("dialog", { name: en["unsaved.title"] }),
  ).toBeNull();
  release();
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});
