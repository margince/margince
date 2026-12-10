// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { problemMessageOf, throwProblem } from "../lib/problem";
import { seedWriter } from "../testing/mefixture";
import { CreateAction, type CreateConflict, type CreateField } from "./create";

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

const nameField: CreateField = {
  key: "name",
  labelText: "Name",
  type: "text",
  required: true,
};
const fields: CreateField[] = [
  nameField,
  { key: "email", labelText: "Email", type: "email" },
];

const phoneRows: CreateField = {
  key: "phones",
  labelText: "Phone",
  type: "repeatable",
  addLabel: "field.addPhone",
  rowFields: [{ key: "phone", label: "create.phone", type: "text" }],
};

function mount(
  props: Readonly<{
    create: () => Promise<{ id: string }>;
    fields?: CreateField[];
    onCreated?: (created: { id: string }, saved: { another: boolean }) => void;
    conflict?: CreateConflict | readonly CreateConflict[];
    existingLink?: (existing: { id: string; code: string }) => ReactNode;
  }>,
) {
  const client = seedWriter(
    new QueryClient({ defaultOptions: { mutations: { retry: false } } }),
  );
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <CreateAction
          requires={{ object: "contact", action: "create" }}
          label="New contact"
          fields={props.fields ?? fields}
          create={props.create}
          onCreated={props.onCreated}
          conflict={props.conflict}
          existingLink={props.existingLink}
          resolveExisting={(_code, id) => ({ screen: "contacts", id })}
          invalidate="contacts"
          screen="contacts"
          submitLabel="create.saveContact"
          another={{ label: "create.saveAnother" }}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const nameBox = () => screen.getByRole("textbox", { name: /^Name/ });
const saveAnother = () =>
  screen.getByRole("button", { name: en["create.saveAnother"] });
const save = () =>
  screen.getByRole("button", { name: en["create.saveContact"] });

async function openWithName(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByText("New contact"));
  await user.type(nameBox(), "Ada");
}

describe("a create form with a second verb that keeps it open", () => {
  it("keeps one submit button, so Enter still presses the primary", async () => {
    const user = userEvent.setup();
    mount({ create: async () => ({ id: "c1" }) });
    await user.click(screen.getByText("New contact"));
    const dialog = screen.getByRole("dialog");
    expect(dialog.querySelectorAll('[type="submit"]')).toHaveLength(1);
    expect(save()).toHaveProperty("type", "submit");
    expect(saveAnother()).toHaveProperty("type", "button");
  });

  it("saves as the primary on Enter and opens the record", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    // One box, as user-event takes Enter for a submit only in a form of one.
    mount({
      fields: [nameField],
      create: async () => ({ id: "c1" }),
      onCreated,
    });
    await openWithName(user);
    await user.keyboard("{Enter}");
    await waitFor(() => expect(window.location.hash).toBe("#/contacts/c1"));
    expect(onCreated).toHaveBeenCalledWith({ id: "c1" }, { another: false });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("leaves Enter the primary's after a refused second verb", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    const create = vi
      .fn<() => Promise<{ id: string }>>()
      .mockImplementationOnce(() =>
        throwProblem({ status: 500, title: "Internal Server Error" }),
      )
      .mockResolvedValue({ id: "c1" });
    mount({ fields: [nameField], create, onCreated });
    await openWithName(user);
    await user.click(saveAnother());
    expect(await screen.findByText(en["create.failedKept"])).toBeTruthy();
    await user.click(nameBox());
    await user.keyboard("{Enter}");
    await waitFor(() => expect(onCreated).toHaveBeenCalledTimes(1));
    expect(onCreated).toHaveBeenCalledWith({ id: "c1" }, { another: false });
    await waitFor(() => expect(window.location.hash).toBe("#/contacts/c1"));
  });

  it("keeps rows added while the save was out, and clears the rows it sent", async () => {
    let finish: (created: { id: string }) => void = () => undefined;
    const user = userEvent.setup();
    mount({
      fields: [...fields, phoneRows],
      create: () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    });
    await openWithName(user);
    await user.click(screen.getByText(en["field.addPhone"]));
    await user.type(screen.getByRole("textbox", { name: /^Phone/ }), "111");
    await user.click(saveAnother());
    await user.click(screen.getByText(en["field.addPhone"]));
    const [, next] = screen.getAllByRole("textbox", { name: /^Phone/ });
    if (!next) throw new Error("the second phone row is missing");
    fireEvent.change(next, { target: { value: "222" } });
    await act(async () => finish({ id: "c1" }));
    await waitFor(() => expect(nameBox()).toHaveProperty("value", ""));
    const kept = screen.getAllByRole("textbox", { name: /^Phone/ });
    expect(kept).toHaveLength(1);
    expect(kept[0]).toHaveValue("222");
  });

  it("leaves a form opened since the save alone, though the record was made", async () => {
    let finish: (created: { id: string }) => void = () => undefined;
    const onCreated = vi.fn();
    mount({
      onCreated,
      create: () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    });
    fireEvent.click(screen.getByText("New contact"));
    fireEvent.change(nameBox(), { target: { value: "Ada" } });
    fireEvent.click(saveAnother());
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    fireEvent.click(screen.getByText("New contact"));
    fireEvent.change(await screen.findByRole("textbox", { name: /^Name/ }), {
      target: { value: "Ada" },
    });
    await act(async () => finish({ id: "c1" }));
    expect(onCreated).toHaveBeenCalledWith({ id: "c1" }, { another: true });
    expect(nameBox()).toHaveProperty("value", "Ada");
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    expect(await screen.findByText(en["unsaved.title"])).toBeTruthy();
  });

  it("saves, stays open and empties the form for the next record", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    mount({ create: async () => ({ id: "c1" }), onCreated });
    await openWithName(user);
    await user.click(saveAnother());
    await waitFor(() => expect(onCreated).toHaveBeenCalledTimes(1));
    expect(onCreated).toHaveBeenCalledWith({ id: "c1" }, { another: true });
    await waitFor(() => expect(nameBox()).toHaveProperty("value", ""));
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(window.location.hash).not.toBe("#/contacts/c1");
  });

  it("starts the emptied form unrefused and closes it without asking", async () => {
    const user = userEvent.setup();
    mount({ create: async () => ({ id: "c1" }) });
    await openWithName(user);
    await user.click(saveAnother());
    await waitFor(() => expect(nameBox()).toHaveProperty("value", ""));
    expect(nameBox().getAttribute("aria-invalid")).toBeNull();
    expect(screen.queryByText("Name is required.")).toBeNull();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.queryByText(en["unsaved.title"])).toBeNull();
  });

  it("asks before closing when words were typed while the save was out", async () => {
    let finish: (created: { id: string }) => void = () => undefined;
    const user = userEvent.setup();
    mount({
      create: () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    });
    await openWithName(user);
    await user.click(saveAnother());
    fireEvent.change(nameBox(), { target: { value: "Bea" } });
    await act(async () => finish({ id: "c1" }));
    await waitFor(() => expect(saveAnother()).not.toHaveAttribute("aria-busy"));
    expect(nameBox()).toHaveProperty("value", "Bea");
    await user.keyboard("{Escape}");
    expect(await screen.findByText(en["unsaved.title"])).toBeTruthy();
  });

  it("shows only the pressed verb busy", async () => {
    const user = userEvent.setup();
    mount({ create: () => new Promise(() => undefined) });
    await openWithName(user);
    await user.click(saveAnother());
    await waitFor(() =>
      expect(saveAnother()).toHaveAttribute("aria-busy", "true"),
    );
    expect(save().getAttribute("aria-busy")).toBeNull();
    expect(save()).toHaveAttribute("aria-disabled", "true");
  });

  it("opens the record after the primary verb's save", async () => {
    const user = userEvent.setup();
    const onCreated = vi.fn();
    mount({ create: async () => ({ id: "c1" }), onCreated });
    await openWithName(user);
    await user.click(save());
    await waitFor(() => expect(window.location.hash).toBe("#/contacts/c1"));
    expect(onCreated).toHaveBeenCalledWith({ id: "c1" }, { another: false });
  });
});

describe("a create the server failed without words for the reader", () => {
  it("says the typing is kept for a server error, with its reference", async () => {
    const user = userEvent.setup();
    mount({
      create: () =>
        throwProblem({
          status: 500,
          title: "Internal Server Error",
          request_id: "req-9",
        }),
    });
    await openWithName(user);
    await user.click(save());
    expect(
      await screen.findByText(`${en["create.failedKept"]} Reference: req-9`),
    ).toBeTruthy();
    expect(screen.queryByText(/Internal Server Error/)).toBeNull();
    expect(nameBox()).toHaveProperty("value", "Ada");
  });

  it("keeps the catalog's words for a server error it names", async () => {
    const user = userEvent.setup();
    mount({
      create: () =>
        throwProblem({
          status: 504,
          code: "request_timed_out",
          title: "Gateway Timeout",
        }),
    });
    await openWithName(user);
    await user.click(save());
    expect(
      await screen.findByText(en["common.requestTimedOut"], { exact: false }),
    ).toBeTruthy();
    expect(screen.queryByText(en["create.failedKept"])).toBeNull();
  });

  it("says the same for a failure that is no problem at all", async () => {
    const user = userEvent.setup();
    mount({ create: () => Promise.reject(new TypeError("x is undefined")) });
    await openWithName(user);
    await user.click(save());
    expect(await screen.findByText(en["create.failedKept"])).toBeTruthy();
  });

  it("keeps the words of a refusal the server wrote for the reader", async () => {
    const user = userEvent.setup();
    mount({
      create: () =>
        throwProblem({ status: 422, detail: "The pipeline is closed." }),
    });
    await openWithName(user);
    await user.click(save());
    expect(await screen.findByText(/The pipeline is closed\./)).toBeTruthy();
    expect(screen.queryByText(en["create.failedKept"])).toBeNull();
  });
});

describe("a refused create's title", () => {
  it("names the record the grant's object stands for", async () => {
    const user = userEvent.setup();
    mount({
      fields: [nameField],
      create: () =>
        throwProblem({ status: 500, title: "Internal Server Error" }),
    });
    await openWithName(user);
    await user.click(save());
    expect(await screen.findByText("Contact not saved")).toBeTruthy();
  });
});

describe("a conflict placed on its field", () => {
  const conflicts: CreateConflict[] = [
    { field: "name", sentence: "A contact already has this name." },
    {
      field: "email",
      code: "contact_email_collision",
      sentence: (error) => problemMessageOf(error, (key) => en[key]),
    },
  ];

  it("stands under the field its code names, without the request reference", async () => {
    const user = userEvent.setup();
    mount({
      conflict: conflicts,
      existingLink: (existing) => <span>Open {existing.id}</span>,
      create: () =>
        throwProblem({
          status: 409,
          code: "contact_email_collision",
          detail: "Someone already has this email.",
          request_id: "req-7",
          details: { existing_id: "c9" },
        }),
    });
    await openWithName(user);
    await user.click(save());
    const emailBox = await screen.findByRole("textbox", { name: /^Email/ });
    await waitFor(() =>
      expect(emailBox).toHaveAttribute("aria-invalid", "true"),
    );
    expect(screen.getByText("Someone already has this email.")).toBeTruthy();
    expect(screen.queryByText(/req-7/)).toBeNull();
    const link = screen.getByText("Open c9");
    expect(
      emailBox.compareDocumentPosition(link) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["dedupe.viewExisting"] }),
    ).toBeNull();
  });

  it("keeps the foot's verb for a screen that draws no link of its own", async () => {
    const user = userEvent.setup();
    mount({
      conflict: conflicts,
      create: () =>
        throwProblem({
          status: 409,
          code: "conflict",
          detail: "name: conflict",
          details: { existing_id: "c9" },
        }),
    });
    await openWithName(user);
    await user.click(save());
    expect(
      await screen.findByText("A contact already has this name."),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", { name: en["dedupe.viewExisting"] }),
    ).toBeTruthy();
  });

  it("draws a repeatable row's link under that row's refusal, above its Add button", async () => {
    const user = userEvent.setup();
    mount({
      fields: [
        nameField,
        {
          key: "emails",
          labelText: "More emails",
          type: "repeatable",
          addLabel: "field.addEmail",
          rowFields: [{ key: "email", label: "create.email", type: "email" }],
        },
      ],
      conflict: {
        field: "emails",
        code: "duplicate_email",
        sentence: "Dana Holder has this address.",
      },
      existingLink: (existing) => <span>Open {existing.id}</span>,
      create: () =>
        throwProblem({
          status: 409,
          code: "duplicate_email",
          detail: "email: duplicate",
          details: { existing_id: "c9" },
        }),
    });
    await openWithName(user);
    await user.click(
      screen.getByRole("button", { name: en["field.addEmail"] }),
    );
    await user.type(
      screen.getByRole("textbox", { name: /^Email/ }),
      "d@x.test",
    );
    await user.click(save());
    const refusal = await screen.findByText("Dana Holder has this address.");
    const link = screen.getByText("Open c9");
    const add = screen.getByRole("button", { name: en["field.addEmail"] });
    expect(refusal.nextElementSibling).toBe(link);
    expect(link.nextElementSibling).toBe(add);
  });
});
