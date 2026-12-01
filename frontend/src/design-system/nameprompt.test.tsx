/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { NamePrompt } from "./nameprompt";

afterEach(cleanup);

function Prompt(props: Partial<React.ComponentProps<typeof NamePrompt>>) {
  return (
    <LocaleProvider initial="en">
      <NamePrompt
        trigger="Save as list"
        title="Save this filter as a dynamic list"
        label="List name"
        confirmLabel="Create list"
        onSave={() => undefined}
        {...props}
      />
    </LocaleProvider>
  );
}

describe("NamePrompt", () => {
  it("shows only its trigger until it is pressed", async () => {
    const user = userEvent.setup({ delay: null });
    render(<Prompt />);
    expect(screen.queryByRole("dialog")).toBeNull();

    await user.click(screen.getByRole("button", { name: "Save as list" }));

    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("refuses an empty name instead of writing it", async () => {
    const onSave = vi.fn();
    const user = userEvent.setup({ delay: null });
    render(<Prompt onSave={onSave} />);
    await user.click(screen.getByRole("button", { name: "Save as list" }));

    await user.click(screen.getByRole("button", { name: "Create list" }));

    expect(screen.getByText("List name is required.")).toBeVisible();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("hands the typed name to the caller with a way to close", async () => {
    const onSave = vi.fn();
    const user = userEvent.setup({ delay: null });
    render(<Prompt onSave={onSave} />);
    await user.click(screen.getByRole("button", { name: "Save as list" }));

    await user.type(screen.getByLabelText("List name"), "Anns{Enter}");

    expect(onSave).toHaveBeenCalledExactlyOnceWith(
      "Anns",
      expect.any(Function),
    );
  });

  it("keeps the name in the box beside the server's reason", async () => {
    const user = userEvent.setup({ delay: null });
    render(<Prompt problem="A list called Anns already exists." />);
    await user.click(screen.getByRole("button", { name: "Save as list" }));

    await user.type(screen.getByLabelText("List name"), "Anns");

    expect(screen.getByRole("alert")).toHaveTextContent(
      "A list called Anns already exists.",
    );
    expect(screen.getByLabelText("List name")).toHaveValue("Anns");
  });

  it("states the character limit and describes the field by a refused name", async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <Prompt
        maxLength={120}
        nameProblem="A list with this name already exists."
      />,
    );
    await user.click(screen.getByRole("button", { name: "Save as list" }));
    const field = screen.getByLabelText("List name");
    expect(field).toHaveAttribute("data-character-limit", "120");

    await user.type(field, "Anns{Enter}");

    expect(field).toHaveAccessibleDescription(
      "A list with this name already exists.",
    );
  });

  it("draws Confirm busy while the write is in flight", async () => {
    const user = userEvent.setup({ delay: null });
    render(<Prompt pending />);
    await user.click(screen.getByRole("button", { name: "Save as list" }));

    expect(screen.getByRole("button", { name: "Create list" })).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });
});
