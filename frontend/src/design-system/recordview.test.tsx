// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  cloneElement,
  Fragment,
  StrictMode,
  useLayoutEffect,
  useRef,
} from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { en } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import { announceAddressChanged } from "../lib/router";
import { ScreenAddress } from "../lib/screenaddress";
import { forgetScrollMemory } from "../lib/scrollmemory";
import { PHONE_MAX_WIDTH, widthMedia } from "../lib/viewport";
import { Button } from "./atoms";
import { RecordView } from "./recordview";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  forgetScrollMemory();
  window.history.replaceState(null, "", "#/");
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

  it("keeps an opened head open across tabs", async () => {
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
  });

  describe("on each history entry", () => {
    type Page = Readonly<{ id: string; tab: string }>;
    const timeline = { id: "o-1", tab: "timeline" };
    const meetings = { id: "o-1", tab: "meetings" };
    const overview = { id: "o-1", tab: "overview" };
    const other = { id: "o-2", tab: "timeline" };
    const hashOf = ({ id, tab }: Page) => `#/companies/${id}/${tab}`;
    const viewOf = ({ id, tab }: Page) => (
      <RecordView
        {...phoneRecord}
        identity={id}
        overviewOpen={tab === "overview"}
      />
    );
    const details = () => screen.getByText("Details");
    const pressChevron = (user: ReturnType<typeof userEvent.setup>) =>
      user.click(
        screen.getByRole("button", { name: en["record.head.details"] }),
      );

    // A browser's history, over the one entry happy-dom keeps: it holds each
    // entry's state, and `show` draws the page of the entry moved to.
    function startOn(first: Page, show: (page: Page) => void) {
      const entries: { page: Page; state: unknown }[] = [
        { page: first, state: null },
      ];
      let at = 0;
      const arrive = (index: number) =>
        act(async () => {
          const left = entries[at];
          const entry = entries[index];
          if (!left || !entry) throw new Error("no such history entry");
          left.state = window.history.state;
          at = index;
          window.history.replaceState(entry.state, "", hashOf(entry.page));
          announceAddressChanged();
          show(entry.page);
        });
      window.history.replaceState(null, "", hashOf(first));
      return {
        follow: (page: Page) => {
          entries.splice(at + 1, entries.length, { page, state: null });
          return arrive(at + 1);
        },
        back: () => arrive(at - 1),
        forward: () => arrive(at + 1),
      };
    }

    function reused(first: Page) {
      const history = startOn(first, (page) => view.rerender(viewOf(page)));
      const view = render(viewOf(first));
      return history;
    }

    function remounted(first: Page) {
      const history = startOn(first, (page) => {
        view.unmount();
        view = render(viewOf(page));
      });
      let view = render(viewOf(first));
      return history;
    }

    for (const [name, open] of [
      ["the page is reused for the next record", reused],
      ["the page mounts again", remounted],
    ] as const) {
      it(`opens again on Back where it was left open, and folds on a new link, when ${name}`, async () => {
        onPhone();
        const user = userEvent.setup();
        const history = open(timeline);
        await pressChevron(user);

        await history.follow(other);
        expect(details()).not.toBeVisible();
        await history.back();
        expect(details()).toBeVisible();
        await history.forward();
        expect(details()).not.toBeVisible();

        await history.follow(timeline);
        expect(details()).not.toBeVisible();
      });
    }

    it("gives each tab's entry the head it was left with", async () => {
      onPhone();
      const user = userEvent.setup();
      const history = reused(timeline);
      await pressChevron(user);
      await history.follow(meetings);
      expect(details()).toBeVisible();
      await pressChevron(user);

      await history.back();
      expect(details()).toBeVisible();
      await history.forward();
      expect(details()).not.toBeVisible();
    });

    it("folds again on Back to a tab that was never opened", async () => {
      onPhone();
      const user = userEvent.setup();
      const history = reused(timeline);
      await history.follow(meetings);
      await pressChevron(user);

      await history.back();
      expect(details()).not.toBeVisible();
    });

    it("comes back through Overview, which folds nothing", async () => {
      onPhone();
      const user = userEvent.setup();
      const history = reused(overview);
      await history.follow(timeline);
      await pressChevron(user);
      await history.back();
      expect(details()).toBeVisible();
      expect(chevron()).toBeNull();

      await history.forward();
      expect(details()).toBeVisible();
      expect(chevron()).toHaveAttribute("aria-expanded", "true");
    });

    it("draws the head open in the first commit that shows the tab again", async () => {
      onPhone();
      const user = userEvent.setup();
      const hiddenAtCommit: (boolean | undefined)[] = [];
      function Probe() {
        const mark = useRef<HTMLSpanElement>(null);
        useLayoutEffect(() => {
          const details = mark.current?.closest("aside");
          hiddenAtCommit.push(details?.hasAttribute("hidden"));
        });
        return <span ref={mark}>Details</span>;
      }
      const probed = (page: Page) =>
        cloneElement(viewOf(page), { aside: <Probe /> });
      const history = startOn(timeline, (page) => view.rerender(probed(page)));
      const view = render(probed(timeline));
      await pressChevron(user);
      await history.follow(meetings);
      await pressChevron(user);
      hiddenAtCommit.length = 0;

      await history.back();
      expect(hiddenAtCommit[0]).toBe(false);
    });

    it("folds the next record when the last one is still drawn as its entry arrives", async () => {
      onPhone();
      const user = userEvent.setup();
      const history = startOn(timeline, () => undefined);
      const view = render(viewOf(timeline));
      await pressChevron(user);

      await history.follow(other);
      view.rerender(viewOf(other));
      expect(details()).not.toBeVisible();
    });

    it("opens a new tab as the last tab was left, past a visit to Overview", async () => {
      onPhone();
      const user = userEvent.setup();
      const history = reused(overview);
      await history.follow(timeline);
      await pressChevron(user);
      await history.back();

      await history.follow(meetings);
      expect(details()).toBeVisible();
    });

    it("starts folded after a reload, which drops what was remembered", async () => {
      onPhone();
      const user = userEvent.setup();
      const view = render(viewOf(timeline));
      await pressChevron(user);
      view.unmount();
      forgetScrollMemory();

      render(viewOf(timeline));
      expect(details()).not.toBeVisible();
    });

    it("leaves the next entry alone while a page is held past a move", async () => {
      onPhone();
      const user = userEvent.setup();
      const held = (page: Page) => (
        <ScreenAddress.Provider value={hashOf(page)}>
          {viewOf(page)}
        </ScreenAddress.Provider>
      );
      const history = startOn(timeline, () => view.rerender(held(timeline)));
      const view = render(held(timeline));
      await history.follow(meetings);
      await pressChevron(user);
      expect(details()).toBeVisible();

      view.unmount();
      render(held(meetings));
      expect(details()).not.toBeVisible();
    });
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

  it.each([
    ["once", Fragment],
    // StrictMode takes the chevron down and up again right after it mounts.
    ["twice, as StrictMode does", StrictMode],
  ])(
    "hands focus to the chevron when a tab change folds what held it, mounted %s",
    (_how, wrapper) => {
      onPhone();
      const aside = <button type="button">Edit reach</button>;
      const { rerender } = render(
        <RecordView {...phoneRecord} aside={aside} />,
        {
          wrapper,
        },
      );
      screen.getByRole("button", { name: "Edit reach" }).focus();
      rerender(
        <RecordView {...phoneRecord} aside={aside} overviewOpen={false} />,
      );
      expect(chevron()).toHaveFocus();
    },
  );

  it("hands focus to the record's name when Overview takes the chevron away", () => {
    onPhone();
    const { rerender } = render(
      <RecordView {...phoneRecord} overviewOpen={false} />,
    );
    chevron()?.focus();
    const name = screen.getByRole("heading", { level: 1 });
    const focused = vi.spyOn(name, "focus");
    rerender(<RecordView {...phoneRecord} />);
    expect(name).toHaveFocus();
    expect(focused).toHaveBeenCalledWith({ preventScroll: true });
  });

  it("takes no focus to the name when the page leaves with the chevron", () => {
    onPhone();
    const { rerender } = render(
      <RecordView {...phoneRecord} overviewOpen={false} />,
    );
    chevron()?.focus();
    const focused = vi.spyOn(
      screen.getByRole("heading", { level: 1 }),
      "focus",
    );
    rerender(<p>Another page</p>);
    expect(focused).not.toHaveBeenCalled();
    expect(document.body).toHaveFocus();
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
