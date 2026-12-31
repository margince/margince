// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { ActionGlyph } from "./actionicons";
import { Button, Modal, OverflowMenu } from "./atoms";
import { Heading } from "./heading";
import { Bell, ChevronDown } from "./icons";
import { ListPopover } from "./listpopover";
import { MenuGroup, useCloseOverflowMenu } from "./overflowmenu";

// The panel hangs off the trigger's end, so the trigger sits at the right edge
// with the height it drops into reserved.
const meta: Meta<typeof OverflowMenu> = {
  title: "Components/Overlays and layering/Overflow menu",
  component: OverflowMenu,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div
        style={{
          display: "flex",
          justifyContent: "flex-end",
          alignItems: "flex-start",
          minHeight: "18rem",
        }}
      >
        <Story />
      </div>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof OverflowMenu>;

// The items mount on the first press, into a panel portalled to the body, so
// they are found through `screen` rather than the canvas.
const openPanel: Story["play"] = async ({ canvasElement }) => {
  // state: the items mount on the first press of the trigger, no arg opens it
  const trigger = await within(canvasElement).findByRole("button", {
    name: englishCopy["record.moreActions"],
  });
  await userEvent.click(trigger);
  await screen.findByRole("button", { name: "Merge with…" });
};

export const Closed: Story = {
  render: () => (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <Button action="merge">Merge with…</Button>
      <Button action="archive" variant="danger">
        Archive
      </Button>
    </OverflowMenu>
  ),
};

// Every item shape one menu holds: a label that wraps, a refused row and the
// destructive verb. A SET row, a switch the reader may flip with others, keeps
// the menu open.
export const Open: Story = {
  render: () => (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <Button action="writeEmail">Email everyone on this account</Button>
      <Button action="merge">Merge with…</Button>
      <Button action="visibility" aria-pressed="true">
        Show archived items
      </Button>
      <Button action="partnerSetup">
        Set up the partner programme for this account and its subsidiaries
      </Button>
      <Button action="share" reason="An archived account takes no writes.">
        Share
      </Button>
      <Button action="archive" variant="danger">
        Archive
      </Button>
    </OverflowMenu>
  ),
  play: openPanel,
};

// A `button` face: a worded dropdown beside other buttons, its chevron last.
// Its rows are places, so they lead with no glyph.
export const ButtonFace: Story = {
  render: () => (
    <OverflowMenu
      label="Setup"
      text="Setup"
      face="button"
      glyphs="none"
      icon={<ChevronDown aria-hidden="true" />}
    >
      <Button>Targets</Button>
      <Button>Metric definitions</Button>
      <Button>Sales goals</Button>
    </OverflowMenu>
  ),
  play: async ({ canvasElement }) => {
    // state: the items mount on the first press of the trigger, no arg opens it
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Setup" }),
    );
    await screen.findByRole("button", {
      name: englishCopy["reporting.definitions"],
    });
  },
};

// A bare trigger in a list's row, with words elsewhere in the row that open the
// same menu.
export const BareWithALabel: Story = {
  render: () => (
    <>
      <label htmlFor="bare-trigger">Set date</label>
      <OverflowMenu
        label="Set date for Find a second contact"
        icon={<ActionGlyph action="snooze" />}
        glyphs="none"
        bare
        triggerId="bare-trigger"
      >
        <Button>Tomorrow</Button>
        <Button>Pick a date</Button>
      </OverflowMenu>
    </>
  ),
  play: async ({ canvasElement }) => {
    // state: a press on the label opens the menu, and a second one closes it
    const canvas = within(canvasElement);
    const words = canvas.getByText("Set date");
    const trigger = canvas.getByRole("button", { name: /^Set date for/ });
    await userEvent.click(words);
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    await userEvent.click(words);
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
    await userEvent.click(words);
  },
};

// A `chip` face: a menu in a line of facts, drawn as one of its chips. Its
// rows are times to pick, so they lead with no glyph.
export const ChipFace: Story = {
  render: () => (
    <OverflowMenu
      label="Remind me"
      text="Remind me"
      face="chip"
      glyphs="none"
      icon={<Bell size={12} aria-hidden="true" />}
    >
      <Button>In 1 hour</Button>
      <Button>Tomorrow morning</Button>
      <Button>Pick a time…</Button>
    </OverflowMenu>
  ),
  play: async ({ canvasElement }) => {
    // state: the items mount on the first press of the trigger, no arg opens it
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Remind me" }),
    );
    await screen.findByRole("button", {
      name: englishCopy["compose.scheduleTomorrow"],
    });
  },
};

// A pending item leads with its busy mark, and every other label keeps the
// same left edge beside it.
export const WithAnItemInFlight: Story = {
  render: () => (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <Button action="pause" pending>
        Pause the room
      </Button>
      <Button action="merge">Merge with…</Button>
      <Button action="archive" variant="danger">
        Archive
      </Button>
    </OverflowMenu>
  ),
  play: openPanel,
};

// A phone on its side caps the panel, which scrolls. A `busyLabel` or `reason`
// puts its button in a wrapper, and every row still keeps the 24px WCAG target.
export const CappedByAShortWindow: Story = {
  render: () => (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <Button action="edit">Edit</Button>
      <Button action="merge">Merge with…</Button>
      <Button action="share">Share</Button>
      <Button action="fullHistory">Full history</Button>
      <Button action="changeCloseDate" busyLabel="Saving…">
        Change close date
      </Button>
      <Button action="changeOwner" busyLabel="Saving…">
        Change owner
      </Button>
      <Button
        action="addToShortlist"
        reason="An archived deal takes no writes."
      >
        Add to Shortlist
      </Button>
      <Button action="moveStage">Move to stage</Button>
      <Button action="markWon">Mark won</Button>
      <Button action="markLost">Mark lost</Button>
      <Button action="requestLegalReview">Request legal review</Button>
      <Button action="archive" variant="danger">
        Archive
      </Button>
    </OverflowMenu>
  ),
  globals: { viewport: { value: "phoneOnItsSide" } },
  tags: ["uat-phone-on-its-side"],
  play: async (context) => {
    // browser: layout, a short window scrolls the panel and keeps every row tall enough to press
    await openPanel?.(context);
    const panel = screen
      .getByRole("button", { name: "Edit" })
      .closest(".overflow-menu-items");
    await expect(panel?.scrollHeight).toBeGreaterThan(panel?.clientHeight ?? 0);
    for (const name of [
      "Change close date",
      "Change owner",
      "Add to Shortlist",
    ]) {
      const row = screen.getByRole("button", { name });
      await expect(row.getBoundingClientRect().height).toBeGreaterThanOrEqual(
        24,
      );
    }
  },
};

// Inside a drawer the panel opens over the drawer, where a pointer reaches it.
export const InsideADrawer: Story = {
  render: () => (
    <Modal open onClose={() => {}} labelledBy="menu-drawer" intent="drawer">
      <Heading size="large" id="menu-drawer" className="t-h2 modal-title">
        Senders
      </Heading>
      <OverflowMenu label="Actions for news@example.com" glyphs="action">
        <Button action="markBusiness">Mark as business</Button>
        <Button action="exclude" variant="danger">
          Exclude
        </Button>
      </OverflowMenu>
    </Modal>
  ),
  play: async () => {
    // browser: layout, the item can be hit through the drawer's stacking
    await userEvent.click(
      await screen.findByRole("button", {
        name: "Actions for news@example.com",
      }),
    );
    const item = await screen.findByRole("button", {
      name: englishCopy["senders.markBusiness"],
    });
    const box = item.getBoundingClientRect();
    await expect(
      document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2),
    ).toBe(item);
  },
};

export const InsideADrawerPhone: Story = {
  ...InsideADrawer,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A pick in a list an item opened closes the menu too (`useCloseOverflowMenu`).
function MoveToStage() {
  const closeMenu = useCloseOverflowMenu();
  return (
    <ListPopover
      label={
        <>
          <ActionGlyph action="moveStage" />
          Move to stage
        </>
      }
      title="Move to stage"
      searchLabel="Pick a stage"
      options={[
        { id: "qualified", name: "Qualified" },
        { id: "proposal", name: "Proposal" },
        { id: "won", name: "Won" },
      ]}
      selected="qualified"
      onPick={(_stage, done) => {
        done();
        closeMenu();
      }}
    />
  );
}

export const WithAPickInANestedList: Story = {
  render: () => (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <MoveToStage />
      <Button action="merge">Merge with…</Button>
      <Button action="archive" variant="danger">
        Archive
      </Button>
    </OverflowMenu>
  ),
};

// The rows a role is granted. A row hides itself by its own grant, as an
// item's component does, and the menu never learns it was there.
function Granted({
  yes,
  children,
}: Readonly<{ yes: boolean; children: ReactNode }>) {
  return yes ? children : null;
}

// A record's menu in its five groups, Act, Organise, Inspect, Admin, Remove.
function RecordMenu({ writer }: Readonly<{ writer: boolean }>) {
  return (
    <OverflowMenu label={englishCopy["record.moreActions"]} glyphs="action">
      <MenuGroup>
        <Granted yes={writer}>
          <Button action="addTask">Add task</Button>
          <Button action="importActivities">Import activities</Button>
        </Granted>
      </MenuGroup>
      <MenuGroup>
        <Granted yes={writer}>
          <Button action="share">Share</Button>
        </Granted>
        <Button action="copyLink">Copy link</Button>
        <Button action="addToShortlist">Add to Shortlist</Button>
      </MenuGroup>
      <MenuGroup>
        <Button action="fullHistory">Full history</Button>
        <Button action="research">Research</Button>
      </MenuGroup>
      <MenuGroup>
        <Granted yes={writer}>
          <Button action="merge">Merge contact</Button>
        </Granted>
      </MenuGroup>
      <MenuGroup>
        <Granted yes={writer}>
          <Button action="archive" variant="danger">
            Archive
          </Button>
        </Granted>
      </MenuGroup>
    </OverflowMenu>
  );
}

// What the open panel draws, top to bottom: "row" per row, "|" per separator.
async function drawnLines(canvasElement: HTMLElement): Promise<string[]> {
  const trigger = await within(canvasElement).findByRole("button", {
    name: englishCopy["record.moreActions"],
  });
  await userEvent.click(trigger);
  await screen.findByRole("button", { name: "Copy link" });
  const panel = document.getElementById(
    trigger.getAttribute("aria-controls") ?? "",
  );
  return [...(panel?.querySelectorAll(".btn, .overflow-menu-sep") ?? [])]
    .filter((line) => line.checkVisibility())
    .map((line) => (line.matches(".overflow-menu-sep") ? "|" : "row"));
}

// A separator stands only between two runs of rows.
async function separatesRunsOnly(lines: readonly string[]) {
  await expect(lines[0]).toBe("row");
  await expect(lines.at(-1)).toBe("row");
  await expect(lines.join(" ")).not.toContain("| |");
}

export const Grouped: Story = {
  render: () => <RecordMenu writer />,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, a separator shows only below a group that holds a row
    const lines = await drawnLines(canvasElement);
    await separatesRunsOnly(lines);
    await expect(lines.filter((line) => line === "|")).toHaveLength(4);
  },
};

// A reader who may not write sees two groups. Act leads with no row, Admin and
// Remove close with none, and each takes its separator with it.
export const ARoleThatHidesWholeGroups: Story = {
  render: () => <RecordMenu writer={false} />,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    const lines = await drawnLines(canvasElement);
    await separatesRunsOnly(lines);
    await expect(lines).toEqual(["row", "row", "|", "row", "row"]);
  },
};

// One key, two faces. A worded verb beside the menu keeps its face. The same
// key as a row of the menu leads with its glyph.
export const AGlyphOnlyInAMenuOfGlyphs: Story = {
  render: () => (
    <div style={{ display: "flex", gap: "var(--gapActions)" }}>
      <Button action="copyLink">Copy this link</Button>
      <RecordMenu writer />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: the items mount on the first press of the trigger, no arg opens it
    const inline = within(canvasElement).getByRole("button", {
      name: "Copy this link",
    });
    await expect(inline.querySelector(".action-glyph")).toBeNull();
    await drawnLines(canvasElement);
    const row = screen.getByRole("button", { name: "Copy link" });
    await expect(row.querySelector(".action-glyph")).not.toBeNull();
  },
};

// The destructive row keeps the danger ink in its glyph and its word; every
// other row's glyph is quieter than its word.
export const ADestructiveRow: Story = {
  render: () => <RecordMenu writer />,
  play: async ({ canvasElement }) => {
    // browser: resolved-value, the glyph takes the row's ink or the quiet one
    await drawnLines(canvasElement);
    const inkOf = (name: string) => {
      const row = screen.getByRole("button", { name });
      const glyph = row.querySelector(".action-glyph");
      return {
        word: getComputedStyle(row).color,
        glyph: glyph ? getComputedStyle(glyph).color : "",
      };
    };
    const archive = inkOf("Archive");
    await expect(archive.glyph).toBe(archive.word);
    const share = inkOf("Share");
    await expect(share.glyph).not.toBe(share.word);
  },
};
