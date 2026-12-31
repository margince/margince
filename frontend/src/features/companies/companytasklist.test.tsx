// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import {
  installFetchStub,
  StoryProviders,
  storyQueryClient,
} from "../../testing/story-utils";
import {
  EVERY_GROUP,
  LATE,
  LATER,
  TaskTab,
  TODAY,
  tabRoutes,
  UNDATED,
  viewOf,
  WEEK,
} from "./companytask.testkit";

beforeEach(() => pretendReaderZone("Europe/Berlin"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function show(
  props: ComponentProps<typeof TaskTab>,
  { seat }: { seat?: "full" | "read" } = {},
) {
  installFetchStub(tabRoutes(props.view, seat));
  const client = storyQueryClient();
  const tab = (shown: ComponentProps<typeof TaskTab>) => (
    <StoryProviders client={client}>
      <TaskTab {...shown} />
    </StoryProviders>
  );
  const { rerender } = render(tab(props));
  return {
    client,
    again: (next: ComponentProps<typeof TaskTab>) => rerender(tab(next)),
  };
}

const headings = () =>
  screen.getAllByRole("heading", { level: 3 }).map((each) => each.textContent);

const SUGGESTED: Pick<Company360, "suggestions"> = {
  suggestions: [
    {
      kind: "gone_dormant",
      title: "Get back in touch with Brandt Automotive",
      reason: "Nothing has happened with this company for 199 days.",
      fingerprint: "fp-2",
      evidence: [],
    },
  ],
};

describe("the order of the tab", () => {
  it("lists what is due now, then the suggestions, then what can wait, then the changes", async () => {
    show({ view: { ...viewOf(EVERY_GROUP), ...SUGGESTED } });

    await screen.findByText("Get back in touch with Brandt Automotive");
    await screen.findByText(en["co.changes.empty"]);
    expect(headings()).toEqual([
      en["tasks.group.late"],
      en["tasks.group.today"],
      en["co.tasks.suggested"],
      en["worklist.dueGroup.this_week"],
      en["worklist.dueGroup.later"],
      en["worklist.dueGroup.none"],
      en["co.changes.title"],
    ]);
  });

  it("draws no heading for a group with no task", async () => {
    show({ view: viewOf([WEEK]) });

    await screen.findByText(en["co.changes.empty"]);
    expect(headings()).toEqual([
      en["worklist.dueGroup.this_week"],
      en["co.changes.title"],
    ]);
  });

  it("says when the next task is due where nothing is due today", () => {
    show({ view: viewOf([LATER, WEEK, UNDATED]) });

    expect(screen.getByText("Nothing due today. Next: Sun 3 Jan")).toBeTruthy();
  });

  it("names no next day where no task has a date", () => {
    show({ view: viewOf([UNDATED]) });

    expect(screen.getByText(en["tasks.noneToday"])).toBeTruthy();
  });
});

describe("what the tab says when it has no list", () => {
  it("offers Add task once where the company has no open task", async () => {
    show({ view: { ...viewOf([]), ...SUGGESTED } });

    expect(screen.getByText(en["tasks.noneOpen"])).toBeTruthy();
    expect(
      await screen.findByText("Get back in touch with Brandt Automotive"),
    ).toBeTruthy();
    expect(await screen.findByText(en["co.changes.empty"])).toBeTruthy();
    const panel = screen.getByText(en["tasks.noneOpen"]).closest(".empty");
    expect(
      within(panel as HTMLElement).getByRole("button", {
        name: en["log.addTask"],
      }),
    ).toBeTruthy();
    expect(
      screen.getAllByRole("button", { name: en["log.addTask"] }),
    ).toHaveLength(1);
  });

  it("reads the tasks again when Retry is pressed", async () => {
    const user = userEvent.setup();
    const { client } = show({ view: undefined, failed: true });
    const refetch = vi.spyOn(client, "refetchQueries");

    expect(screen.getByText(en["tasks.loadFailed"])).toBeTruthy();
    await user.click(screen.getByRole("button", { name: en["common.retry"] }));

    expect(refetch).toHaveBeenCalledWith({
      queryKey: ["company360", expect.any(String)],
    });
    expect(await screen.findByText(en["co.changes.empty"])).toBeTruthy();
  });

  it("holds the rows' place while the tasks load", () => {
    show({ view: undefined });

    expect(screen.getAllByRole("status")[0].textContent).toContain(
      en["state.loading"],
    );
    expect(screen.queryByText(en["tasks.noneOpen"])).toBeNull();
  });

  it("says the tasks are withheld and still draws the rest", async () => {
    show({
      view: {
        ...viewOf([]),
        ...SUGGESTED,
        next_steps: undefined,
        sections_omitted: ["next_steps"],
      },
    });

    expect(screen.getByText(en["co.section.restricted"])).toBeTruthy();
    expect(screen.queryByText(en["tasks.noneOpen"])).toBeNull();
    expect(
      await screen.findByText("Get back in touch with Brandt Automotive"),
    ).toBeTruthy();
    expect(await screen.findByText(en["co.changes.empty"])).toBeTruthy();
  });
});

describe("whose tasks and how many", () => {
  it("narrows the list to the reader's own tasks", async () => {
    const user = userEvent.setup();
    show({ view: viewOf(EVERY_GROUP) });

    await user.click(
      await screen.findByRole("button", { name: en["list.viewMine"] }),
    );

    expect(screen.queryByText(LATER.subject)).toBeNull();
    expect(screen.getByText(WEEK.subject)).toBeTruthy();
  });

  it("offers no filter where one colleague holds every task", async () => {
    show({ view: viewOf([LATE, WEEK]) });

    await screen.findByRole("checkbox", { name: /Send Dana/ });
    expect(screen.queryByRole("group", { name: en["tasks.whose"] })).toBeNull();
  });

  it("says how many tasks it draws of how many exist", () => {
    show({ view: viewOf(EVERY_GROUP, { has_more: true, total: 140 }) });

    expect(screen.getByText("Showing 5 of 140 open tasks")).toBeTruthy();
  });

  it("says under Mine which tasks the reader's own were picked from", async () => {
    const user = userEvent.setup();
    show({ view: viewOf(EVERY_GROUP, { has_more: true, total: 140 }) });

    await user.click(
      await screen.findByRole("button", { name: en["list.viewMine"] }),
    );

    expect(screen.queryByText(LATER.subject)).toBeNull();
    const count = { shown: "5", total: "140" };
    expect(
      screen.getByText(translate("en", "tasks.mineOfTotal", count)),
    ).toBeTruthy();
    expect(
      screen.queryByText(translate("en", "tasks.shownOfTotal", count)),
    ).toBeNull();
  });

  it("counts nothing where every task is drawn", () => {
    show({ view: viewOf(EVERY_GROUP) });

    expect(screen.queryByText(/open tasks/)).toBeNull();
  });
});

describe("the keyboard's place", () => {
  const titleOf = (name: string) => screen.getByRole("button", { name });

  it("goes to the row that takes the place of one that leaves", async () => {
    const { again } = show({ view: viewOf([LATE, TODAY, WEEK]) });
    titleOf(TODAY.subject).focus();

    again({ view: viewOf([LATE, WEEK]) });

    await waitFor(() =>
      expect(document.activeElement).toBe(titleOf(WEEK.subject)),
    );
  });

  it("goes to the last row left when the last one leaves", async () => {
    const { again } = show({ view: viewOf([LATE, TODAY]) });
    titleOf(TODAY.subject).focus();

    again({ view: viewOf([LATE]) });

    await waitFor(() =>
      expect(document.activeElement).toBe(titleOf(LATE.subject)),
    );
  });

  it("stays where the reader moved it", () => {
    const { again } = show({ view: viewOf([LATE, TODAY]) });
    titleOf(TODAY.subject).focus();
    titleOf(LATE.subject).focus();

    again({ view: viewOf([LATE]) });

    expect(document.activeElement).toBe(titleOf(LATE.subject));
  });
});
