// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { House, UserRound } from "lucide-react";
import { useRef } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { StoryProviders } from "../testing/story-utils";
import { type NavSection, railTrail } from "./nav";
import { NavLevelView } from "./navlevel";
import { useNavTip } from "./navtip";

// One level of the sidebar as the rail draws it: the rows, their groups, the
// badge a row carries, and the way back up when the reader has drilled.
//
// The levels come from `railTrail` rather than from a hand-built fixture. A
// story that invented its own rows would be reviewing a rail nobody ships —
// and the interesting property of this component is that it does NOT know its
// own depth, which only holds if the level it is handed is a real one.
//
// A row's badge is an attention count, and it rides the LEVEL rather than
// being read from module scope inside a row, so the counts below are handed in
// the way the shell hands them.

const RESTING = { collapsed: false, tip: null, onTip: () => {} };
// The `.app` grid gives the rail its width, as it does in the product.
const frame = (collapsed: boolean) => (collapsed ? "app" : "app railexpanded");
const COLLAPSED = { collapsed: true, tip: null, onTip: () => {} };

// The one section the app publishes is settings, and it is assembled from live
// grants — so the drilled level below is a fixture of the same SHAPE: a group
// carrying the level's own name with the Overview row in it, then a subject
// group. Handed to `railTrail`, because a route with no section answers with the
// primary level alone and the drilled story would be a second picture of it.
const SETTINGS: NavSection = {
  screen: "settings",
  titleKey: "nav.settings",
  activeId: "account",
  groups: [
    {
      headingKey: "nav.settings",
      items: [
        { id: "home", labelKey: "settings.home", icon: House, level: true },
      ],
    },
    {
      headingKey: "settings.group.me",
      items: [
        { id: "account", labelKey: "settings.tab.account", icon: UserRound },
      ],
    },
  ],
};

const [primary] = railTrail({ screen: "home" });
const settings = railTrail({ screen: "settings", id: "account" }, SETTINGS);
const [settingsTop, settingsDrilled] = settings;
if (!primary || !settingsTop || !settingsDrilled) {
  throw new Error(
    "railTrail no longer answers with the levels these stories draw",
  );
}

function level(
  which: (typeof settings)[number],
  state: typeof RESTING,
  counts?: Record<string, number>,
  parent?: (typeof settings)[number],
) {
  return () => (
    <StoryProviders>
      <div className={frame(state.collapsed)}>
        <nav className={state.collapsed ? "rail collapsed" : "rail expanded"}>
          <NavLevelView
            level={which}
            parent={parent}
            counts={counts}
            state={state}
            onSelect={() => {}}
            onWalkUp={() => {}}
          />
        </nav>
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof NavLevelView> = {
  title: "Shell/Nav level",
  component: NavLevelView,
};
export default meta;
type Story = StoryObj<typeof NavLevelView>;

/** The primary level: every destination, grouped, with nothing waiting. */
export const Primary: Story = { render: level(primary, RESTING) };

/**
 * Rows carrying counts. The badge is what a reader scans for, so the figure is
 * written in their own notation — at four digits that is the only thing telling
 * a German rail from an English one, and a rail is exactly where a bare `1204`
 * would sit beside a formatted figure elsewhere on the page.
 */
export const WithCounts: Story = {
  render: level(primary, RESTING, { tasks: 1204, inbox: 12 }),
};

/** The same counts in German. */
export const WithCountsGerman: Story = {
  render: () => (
    <StoryProviders locale="de">
      <div className={frame(false)}>
        <nav className="rail expanded">
          <NavLevelView
            level={primary}
            counts={{ tasks: 1204, inbox: 12 }}
            state={RESTING}
            onSelect={() => {}}
            onWalkUp={() => {}}
          />
        </nav>
      </div>
    </StoryProviders>
  ),
};

/**
 * The collapsed rail: the labels go and the rows keep their targets, so the
 * badge has to survive without the word it was counting. The accessible name
 * carries what the label no longer shows.
 */
export const Collapsed: Story = {
  render: level(primary, COLLAPSED, { tasks: 1204, inbox: 12 }),
};

function LiveRail({
  which,
  collapsed = true,
}: Readonly<{ which: (typeof settings)[number]; collapsed?: boolean }>) {
  const nav = useRef<HTMLElement | null>(null);
  const state = useNavTip(collapsed, nav);
  return (
    <StoryProviders>
      <div className={frame(collapsed)}>
        <nav
          ref={nav}
          className={collapsed ? "rail collapsed" : "rail expanded"}
        >
          <NavLevelView
            level={which}
            state={state}
            onSelect={() => {}}
            onWalkUp={() => {}}
          />
        </nav>
      </div>
    </StoryProviders>
  );
}

export const CollapsedTipEscape: Story = {
  render: () => <LiveRail which={primary} />,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, a hovered tip is drawn and Escape takes it away
    const canvas = within(canvasElement);
    const [row] = canvas.getAllByRole("link");
    if (row === undefined) {
      throw new Error("the collapsed rail drew no rows");
    }
    await userEvent.hover(row);
    await waitFor(() => expect(canvas.getByRole("tooltip")).toBeVisible());

    await userEvent.keyboard("{Escape}");

    await waitFor(() => expect(canvas.queryByRole("tooltip")).toBeNull());
  },
};

/** An expanded row's tip says only its go-to keys: the label is already there. */
export const GoToTip: Story = {
  render: () => <LiveRail which={primary} collapsed={false} />,
  play: async ({ canvasElement }) => {
    // state: a tip is raised only by focus or hover on a row
    const canvas = within(canvasElement);
    canvas.getByRole("link", { name: "Contacts" }).focus();
    await canvas.findByRole("tooltip");
  },
};

/** Collapsed, the tip carries the label and the keys. */
export const CollapsedGoToTip: Story = {
  render: () => <LiveRail which={primary} />,
  play: async ({ canvasElement }) => {
    // state: a tip is raised only by focus or hover on a row
    const canvas = within(canvasElement);
    canvas.getByRole("link", { name: "Contacts" }).focus();
    await canvas.findByRole("tooltip");
  },
};

/**
 * A drilled level, which is the case the component exists for: the same rows in
 * the same groups, named by the label over the first of them, with the way out
 * of the section above them.
 */
export const Drilled: Story = {
  render: level(settingsDrilled, RESTING, undefined, settingsTop),
};

/** At 390px the rail is the phone's own bar rather than a column, so the rows
 *  are judged at the width they are actually pressed at. */
export const Phone: Story = {
  tags: ["uat-phone"],
  render: level(primary, RESTING, { tasks: 1204 }),
};
