// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RecordDetails } from "./recorddetails";

afterEach(cleanup);

const domain = { key: "domain", term: "Domain", value: "brandt.example" };

describe("Record details", () => {
  it("draws no row that has no value", () => {
    render(
      <RecordDetails
        sections={[
          {
            key: "about",
            label: "About",
            rows: [
              domain,
              { key: "size", term: "Size", value: "Add…", empty: true },
            ],
          },
        ]}
      />,
    );
    expect(screen.getByText("brandt.example")).toBeInTheDocument();
    expect(screen.queryByText("Size")).toBeNull();
  });

  it("draws no panel for a section with nothing left to show, unless it names its empty line", () => {
    render(
      <RecordDetails
        sections={[
          { key: "about", label: "About", rows: [domain] },
          {
            key: "registration",
            label: "Registration",
            rows: [{ key: "vat", term: "VAT ID", value: "Add…", empty: true }],
          },
          {
            key: "address",
            label: "Address",
            rows: [
              { key: "street", term: "Street", value: "Add…", empty: true },
            ],
            empty: "No address recorded.",
          },
        ]}
      />,
    );
    expect(screen.queryByText("Registration")).toBeNull();
    expect(screen.getByText("No address recorded.")).toBeInTheDocument();
  });

  it("draws an Edit link only on a section that can be edited, named for it", async () => {
    const user = userEvent.setup();
    const onEdit = vi.fn();
    render(
      <RecordDetails
        sections={[
          { key: "about", label: "About", rows: [domain], edit: { onEdit } },
          { key: "lists", label: "Lists", children: "Key accounts" },
        ]}
      />,
    );
    const link = screen.getByRole("button", { name: "Edit About" });
    expect(link).toHaveTextContent("Edit");
    expect(screen.queryByRole("button", { name: "Edit Lists" })).toBeNull();
    await user.click(link);
    expect(onEdit).toHaveBeenCalledTimes(1);
  });
});
