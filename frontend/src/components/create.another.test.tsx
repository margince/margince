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

const fields: CreateField[] = [
  { key: "name", labelText: "Name", type: "text", required: true },
  { key: "email", labelText: "Email", type: "email" },
];

function mount(
  props: Readonly<{
    create: () => Promise<{ id: string }>;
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
          fields={fields}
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
});
