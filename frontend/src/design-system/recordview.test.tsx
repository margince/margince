// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { en } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import { PHONE_MAX_WIDTH, widthMedia } from "../lib/viewport";
import { Button } from "./atoms";
import { RecordView } from "./recordview";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const record = {
  name: "Brandt Automotive GmbH",
  identity: "o-1",
  zone: UTC_ZONE,
  pulse: <span>Customer</span>,
  aside: <p>Details</p>,
  tabs: <span>Tabs</span>,
  overviewOpen: true,
  children: <p>Feed</p>,
} as const;

describe("the split record", () => {
  it("reads the name, then the details, then the tabs and the feed", () => {
    render(<RecordView {...record} />);
    const [name, details, tabs, feed] = [
      "Brandt Automotive GmbH",
      "Details",
      "Tabs",
      "Feed",
    ].map((text) => screen.getByText(text));
    const follows = (first?: Node, second?: Node) =>
      first && second
        ? Boolean(
            first.compareDocumentPosition(second) &
              Node.DOCUMENT_POSITION_FOLLOWING,
          )
        : false;
    expect(follows(name, details)).toBe(true);
    expect(follows(details, tabs)).toBe(true);
    expect(follows(tabs, feed)).toBe(true);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Brandt Automotive GmbH",
    );
  });

  it("keeps the head when the record has no details", () => {
    render(<RecordView {...record} aside={undefined} />);
    expect(screen.queryByText("Details")).toBeNull();
    expect(screen.getByText("Customer")).toBeInTheDocument();
  });
});

describe("the record's feed", () => {
  const follows = (first: Element | null, second: Element | null) =>
    Boolean(
      first &&
        second &&
        first.compareDocumentPosition(second) &
          Node.DOCUMENT_POSITION_FOLLOWING,
    );

  it("draws the tab strip above the band, and the band above the tab's body", () => {
    render(
      <RecordView
        identity="r-1"
        name="Fleet retrofit"
        zone={UTC_ZONE}
        tabs={<span>Overview</span>}
        overviewOpen
        band={<p>Kick-off pending</p>}
      >
        <p>Body</p>
      </RecordView>,
    );
    const tabs = screen.getByTestId("record-tabs");
    const band = screen.getByText("Kick-off pending");
    const body = screen.getByText("Body");
    expect(follows(tabs, band), "the band is drawn above the strip").toBe(true);
    expect(follows(band, body), "the band is drawn below the body").toBe(true);
  });

  it("draws the tab strip on a record that carries no band", () => {
    const { container } = render(
      <RecordView
        identity="r-1"
        name="Fleet retrofit"
        zone={UTC_ZONE}
        tabs={<span>Overview</span>}
        overviewOpen
      >
        <p>Body</p>
      </RecordView>,
    );
    expect(container.querySelector(".record-band")).toBeNull();
    expect(
      follows(screen.getByTestId("record-tabs"), screen.getByText("Body")),
    ).toBe(true);
  });
});

describe("the head on a phone", () => {
  const onPhone = () =>
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === widthMedia(PHONE_MAX_WIDTH),
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
    }));
  const chevron = () =>
    screen.queryByRole("button", { name: en["record.head.details"] });
  const phoneRecord = {
    ...record,
    nameBadge: <span>Automotive</span>,
    meta: <span>Best route</span>,
    badges: <span>Facts</span>,
    latest: <button type="button">New email</button>,
    actions: <Button onClick={() => undefined}>Write email</Button>,
  } as const;
  const folding = ["Customer", "Best route", "Facts", "Details"];
  const staying = ["Automotive", "New email", "Write email", "Tabs", "Feed"];

  it("folds past Overview to the name, its line, the verbs and the newest mail", () => {
    onPhone();
    render(<RecordView {...phoneRecord} overviewOpen={false} />);
    for (const text of folding) {
      expect(screen.getByText(text), text).not.toBeVisible();
    }
    for (const text of staying) {
      expect(screen.getByText(text), text).toBeVisible();
    }
    expect(
      screen.getByRole("heading", { level: 1, name: record.name }),
    ).toBeVisible();
    expect(chevron()).toHaveAttribute("aria-expanded", "false");
  });

  it("reads the newest mail after the verbs while folded, before them once open, as one element", async () => {
    onPhone();
    const user = userEvent.setup();
    render(<RecordView {...phoneRecord} overviewOpen={false} />);
    const mail = screen.getByRole("button", { name: "New email" });
    const verb = screen.getByRole("button", { name: "Write email" });
    expect(verb.compareDocumentPosition(mail)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    await user.click(
      screen.getByRole("button", { name: en["record.head.details"] }),
    );
    expect(mail).toBeInTheDocument();
    expect(verb.compareDocumentPosition(mail)).toBe(
      Node.DOCUMENT_POSITION_PRECEDING,
    );
  });

  it("opens and closes on the chevron, which keeps focus and names what it opens", async () => {
    onPhone();
    const user = userEvent.setup();
    const { container } = render(
      <RecordView {...phoneRecord} overviewOpen={false} />,
    );
    const opener = screen.getByRole("button", {
      name: en["record.head.details"],
    });
    const controlled = opener.getAttribute("aria-controls")?.split(" ") ?? [];
    expect(
      controlled.map((id) => container.ownerDocument.getElementById(id)),
    ).toEqual(
      folding.map((text) =>
        screen.getByText(text).closest("aside, header > div"),
      ),
    );
    await user.click(opener);
    expect(opener).toHaveAttribute("aria-expanded", "true");
    expect(opener).toHaveFocus();
    for (const text of folding) {
      expect(screen.getByText(text), text).toBeVisible();
    }
    await user.click(opener);
    expect(opener).toHaveFocus();
    expect(screen.getByText("Details")).not.toBeVisible();
  });

  it("stays whole on Overview, with no chevron", () => {
    onPhone();
    render(<RecordView {...phoneRecord} />);
    for (const text of folding) {
      expect(screen.getByText(text), text).toBeVisible();
    }
    expect(chevron()).toBeNull();
  });

  it("stays whole on a page with no tabs", () => {
    onPhone();
    render(
      <RecordView {...phoneRecord} tabs={undefined} overviewOpen={undefined} />,
    );
    expect(screen.getByText("Details")).toBeVisible();
    expect(chevron()).toBeNull();
  });

  it("stays whole on every tab where the window is wider than a phone", () => {
    render(<RecordView {...phoneRecord} overviewOpen={false} />);
    for (const text of folding) {
      expect(screen.getByText(text), text).toBeVisible();
    }
    expect(chevron()).toBeNull();
  });

  it("keeps an opened head open across tabs, and folds the next record's", async () => {
    onPhone();
    const user = userEvent.setup();
    const { rerender } = render(
      <RecordView {...phoneRecord} overviewOpen={false} />,
    );
    await user.click(
      screen.getByRole("button", { name: en["record.head.details"] }),
    );
    rerender(<RecordView {...phoneRecord} />);
    rerender(<RecordView {...phoneRecord} overviewOpen={false} />);
    expect(screen.getByText("Details")).toBeVisible();

    rerender(
      <RecordView {...phoneRecord} overviewOpen={false} identity="o-2" />,
    );
    expect(screen.getByText("Details")).not.toBeVisible();
    // Back on the first record: leaving it ended what the reader opened there.
    rerender(<RecordView {...phoneRecord} overviewOpen={false} />);
    expect(screen.getByText("Details")).not.toBeVisible();
  });

  it("keeps a refused verb's reason while the pill that states it is folded", () => {
    onPhone();
    render(
      <RecordView
        {...phoneRecord}
        overviewOpen={false}
        pulse={<span id="why">Only the owner can change this.</span>}
        actions={<Button reasonId="why">Archive</Button>}
      />,
    );
    expect(
      screen.getByText("Only the owner can change this."),
    ).not.toBeVisible();
    expect(
      screen.getByRole("button", { name: "Archive" }),
    ).toHaveAccessibleDescription("Only the owner can change this.");
  });

  it("hands focus to the chevron when a tab change folds what held it", () => {
    onPhone();
    const aside = <button type="button">Edit reach</button>;
    const { rerender } = render(<RecordView {...phoneRecord} aside={aside} />);
    screen.getByRole("button", { name: "Edit reach" }).focus();
    rerender(
      <RecordView {...phoneRecord} aside={aside} overviewOpen={false} />,
    );
    expect(chevron()).toHaveFocus();
  });
});

describe("renaming the record", () => {
  const rename = (onSave = vi.fn(async (_next: string) => {})) => ({
    label: "Full name",
    value: "Brandt Automotive GmbH",
    canEdit: true,
    onSave,
  });

  it("opens the name from the heading in a dialog and saves it on Save", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async (_next: string) => {});
    render(<RecordView {...record} rename={rename(onSave)} />);
    const heading = screen.getByRole("heading", {
      level: 1,
      name: "Brandt Automotive GmbH",
    });
    await user.click(
      within(heading).getByRole("button", { name: /^Change Full name/ }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Full name" });
    const field = within(dialog).getByRole("textbox", { name: "Full name" });
    expect(field).toHaveValue("Brandt Automotive GmbH");
    await user.clear(field);
    await user.type(field, "Brandt Mobility GmbH");
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    expect(onSave).toHaveBeenCalledWith("Brandt Mobility GmbH");
  });

  it("cannot save a blank name, and keeps the dialog open", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async (_next: string) => {});
    render(<RecordView {...record} rename={rename(onSave)} />);
    await user.click(screen.getByRole("button", { name: /^Change Full name/ }));
    const field = screen.getByRole("textbox", { name: "Full name" });
    await user.clear(field);
    await user.type(field, "   {Enter}");
    expect(screen.getByText("Full name is required.")).toBeVisible();
    expect(field).toHaveFocus();
    expect(screen.getByRole("dialog", { name: "Full name" })).toBeVisible();
    expect(onSave).not.toHaveBeenCalled();
  });

  it("shows a refused rename in the dialog and keeps what was typed", async () => {
    const user = userEvent.setup();
    const onSave = vi.fn(async (_next: string) => {
      throw new ProblemError({ detail: "Somebody else changed this record." });
    });
    const onEditingChange = vi.fn();
    render(
      <RecordView
        {...record}
        rename={{ ...rename(onSave), onEditingChange }}
      />,
    );
    await user.click(screen.getByRole("button", { name: /^Change Full name/ }));
    expect(onEditingChange).toHaveBeenLastCalledWith(true);
    const field = screen.getByRole("textbox", { name: "Full name" });
    await user.type(field, " AG{Enter}");
    expect(
      await screen.findByText("Somebody else changed this record."),
    ).toBeVisible();
    expect(field).toHaveValue("Brandt Automotive GmbH AG");
    expect(onSave).toHaveBeenCalledTimes(1);
    expect(onEditingChange).toHaveBeenLastCalledWith(true);
  });

  it("keeps the name as text for a reader who cannot change it", () => {
    render(<RecordView {...record} rename={{ ...rename(), canEdit: false }} />);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Brandt Automotive GmbH",
    );
    expect(screen.queryByRole("button")).toBeNull();
  });
});
