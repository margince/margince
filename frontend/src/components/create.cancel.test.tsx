/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { seedWriter } from "../testing/mefixture";
import { CreateAction, type CreateField } from "./create";

afterEach(cleanup);

const fields: CreateField[] = [
  { key: "full_name", label: "create.fullName", required: true },
  { key: "email", label: "create.email", type: "email" },
  { key: "title", label: "create.contactTitle" },
  {
    key: "owner_id",
    label: "lead.ownerLabel",
    type: "select",
    required: true,
    options: [
      { value: "u1", label: "Ada" },
      { value: "u2", label: "Bo" },
    ],
  },
  { key: "segment", labelText: "Segment", type: "text", required: true },
];

async function openForm() {
  const create = vi.fn(async () => ({ id: "x" }));
  render(
    <QueryClientProvider client={seedWriter(new QueryClient())}>
      <LocaleProvider initial="en">
        <CreateAction
          requires={{ object: "lead", action: "create" }}
          label="New lead"
          fields={fields}
          create={create}
          invalidate="leads"
          screen="leads"
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "New lead" }));
  await screen.findByRole("dialog");
  return { user, create };
}

const cancel = () => screen.getByRole("button", { name: "Cancel" });

describe("an edited create form", () => {
  async function edited() {
    const opened = await openForm();
    await opened.user.type(
      screen.getByRole("textbox", { name: /Full name/ }),
      "Ada",
    );
    return opened;
  }

  it("is discarded by Cancel without a question and without a create", async () => {
    const { user, create } = await edited();
    await user.click(cancel());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.queryByText(en["unsaved.title"])).toBeNull();
    expect(create).not.toHaveBeenCalled();
  });

  it("is asked about by Escape, and kept on Keep editing", async () => {
    const { user } = await edited();
    await user.keyboard("{Escape}");
    await user.click(
      await screen.findByRole("button", { name: en["unsaved.keepEditing"] }),
    );
    expect(screen.getByRole("textbox", { name: /Full name/ })).toHaveValue(
      "Ada",
    );
  });
});
