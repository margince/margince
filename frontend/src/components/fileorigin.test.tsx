// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { FileOrigin } from "./fileorigin";

type AttachmentOrigin = components["schemas"]["AttachmentOrigin"];

const chat: AttachmentOrigin = {
  activity_id: "01900000-0000-7000-8000-000000000001",
  kind: "message",
  occurred_at: "2026-12-12T03:52:26Z",
  occurred_precision: "instant",
};

function show(origin: AttachmentOrigin, onOpenEmail?: (id: string) => void) {
  render(
    <LocaleProvider initial="en">
      <FileOrigin origin={origin} onOpenEmail={onOpenEmail} />
    </LocaleProvider>,
  );
}

describe("FileOrigin", () => {
  it("names the sender capture recorded", () => {
    show({
      ...chat,
      direction: "inbound",
      sender: { address: "", display_name: "Lan Pham" },
    });
    expect(screen.getByText("From Lan Pham")).toBeTruthy();
  });

  it("names the team for a file it sent from an account that names no member", () => {
    show({ ...chat, direction: "outbound" });
    expect(screen.getByText("From your team")).toBeTruthy();
  });

  it("names the member who sent a reply from Margince, not the team", () => {
    show({
      ...chat,
      direction: "outbound",
      sender: {
        address: "rep@example.test",
        display_name: "Rita Rep",
        user_id: "01900000-0000-7000-8000-000000000002",
      },
    });
    expect(screen.getByText("From Rita Rep")).toBeTruthy();
    expect(screen.queryByText("From your team")).toBeNull();
  });

  it("says the sender is unknown when nothing names one", () => {
    show({ ...chat, direction: "inbound" });
    expect(screen.getByText("From an unknown sender")).toBeTruthy();
  });

  it("opens an email in the drawer, and leaves a chat as text", async () => {
    const user = userEvent.setup();
    const open = vi.fn();
    show(
      {
        ...chat,
        kind: "email",
        subject: "Offer",
        direction: "outbound",
      },
      open,
    );
    await user.click(
      screen.getByRole("button", { name: "From your team · Offer" }),
    );
    expect(open).toHaveBeenCalledWith(chat.activity_id);
  });
});
