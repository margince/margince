/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { Reply } from "./icons";
import {
  WORK_GROUP_FOLD,
  WorkGroup,
  WorkRow,
  type WorkRowProps,
} from "./workrow";

afterEach(cleanup);

const group = (count: number, open?: boolean) => (
  <LocaleProvider>
    <WorkGroup heading="Tasks" open={open}>
      {Array.from({ length: count }, (_, at) => `Task ${at + 1}`).map(
        (title) => (
          <WorkRow key={title} title={title} onPress={() => undefined} />
        ),
      )}
    </WorkGroup>
  </LocaleProvider>
);
const rows = () => screen.getAllByRole("listitem");

describe("a row that is one button", () => {
  it("is named by who, what and the time in full", async () => {
    const press = vi.fn();
    render(
      <WorkRow
        mark={{ kind: "company", name: "Arvato", identity: "c1" }}
        title="Phase 2"
        detail="Call procurement"
        time={{ text: "4 d late", spoken: "4 days late", late: true }}
        current
        onPress={press}
      />,
    );
    const row = screen.getByRole("button", {
      name: "Phase 2 Call procurement 4 days late",
    });
    expect(row.getAttribute("aria-current")).toBe("true");
    await userEvent.click(row);
    expect(press).toHaveBeenCalledOnce();
  });
});

describe("a row with controls of its own", () => {
  it("opens from its title, and its actions stand beside it", async () => {
    const open = vi.fn();
    render(
      <WorkRow
        title="Phase 2"
        onOpen={open}
        pick={<input type="checkbox" aria-label="Select Phase 2" />}
        actions={<button type="button">Done</button>}
      >
        The whole proposal
      </WorkRow>,
    );
    await userEvent.click(screen.getByRole("button", { name: "Done" }));
    await userEvent.click(screen.getByRole("checkbox"));
    expect(open).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Phase 2" }));
    expect(open).toHaveBeenCalledOnce();
    expect(screen.queryByText("The whole proposal")).not.toBeNull();
  });

  it("links its title to an address, and is plain text without one", () => {
    const { rerender } = render(<WorkRow title="Phase 2" href="#/deals/d1" />);
    expect(
      screen.getByRole("link", { name: "Phase 2" }).getAttribute("href"),
    ).toContain("#/deals/d1");
    rerender(<WorkRow title="Phase 2" />);
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.queryByRole("button")).toBeNull();
  });
});

describe("a row marked by its kind", () => {
  const mark = { icon: Reply, tone: "danger", label: "Reply" } as const;
  const time = {
    text: "16 days late",
    spoken: "16 days late, due 14 December",
    tone: "danger",
  } as const;

  it("draws the icon in its tone, and says the kind in words", () => {
    const { container } = render(
      <WorkRow mark={mark} title="Send the case study" time={time} />,
    );
    const tile = container.querySelector(".work-row-tile");
    expect(tile?.getAttribute("data-tone")).toBe("danger");
    expect(tile?.getAttribute("aria-hidden")).toBe("true");
    expect(tile?.querySelector("[data-icon='reply']")).not.toBeNull();
    expect(screen.queryByText("Reply")).not.toBeNull();
    const shown = screen.getByText("16 days late").parentElement;
    expect(shown?.getAttribute("data-tone")).toBe("danger");
    expect(shown?.hasAttribute("data-late")).toBe(false);
  });

  it("names a row that is one button by the kind first", () => {
    render(
      <WorkRow
        mark={mark}
        title="Send the case study"
        time={time}
        onPress={() => undefined}
      />,
    );
    expect(
      screen.queryByRole("button", {
        name: "Reply Send the case study 16 days late, due 14 December",
      }),
    ).not.toBeNull();
  });
});

describe("a row without a part", () => {
  const row = (
    props: Partial<
      Extract<WorkRowProps, { onPress?: undefined; onOpen?: undefined }>
    >,
  ) =>
    render(
      <LocaleProvider>
        <WorkRow title="Find a second contact" {...props} />
      </LocaleProvider>,
    );

  it("draws what stands for a missing time, and the time where there is one", () => {
    row({ untimed: "Set date" });
    expect(screen.queryByText("Set date")).not.toBeNull();
    cleanup();
    row({ untimed: "Set date", time: { text: "3 Jan", spoken: "3 January" } });
    expect(screen.queryByText("Set date")).toBeNull();
    expect(screen.queryByText("3 Jan")).not.toBeNull();
  });

  it("draws no title where its content holds everything", () => {
    const { container } = row({ title: null, children: "A deal it found" });
    expect(screen.queryByText("A deal it found")).not.toBeNull();
    expect(container.querySelector(".work-row-title")).toBeNull();
  });
});

describe("words that something else draws", () => {
  it("name the row, and stand whole in the tip when cut", async () => {
    render(
      <LocaleProvider>
        <WorkRow
          title={
            <>
              <span>Call procurement</span> today
            </>
          }
          onOpen={() => undefined}
        />
      </LocaleProvider>,
    );
    const open = screen.getByRole("button", { name: "Call procurement today" });
    const title = open.parentElement as HTMLElement;
    Object.defineProperty(title, "scrollWidth", { value: 200 });
    Object.defineProperty(title, "clientWidth", { value: 100 });
    await userEvent.tab();
    expect(screen.getByRole("tooltip", { hidden: true }).textContent).toBe(
      "Call procurement today",
    );
  });
});

describe("a group", () => {
  it("draws no heading and no count where it is given none", () => {
    render(
      <LocaleProvider>
        <WorkGroup>
          <WorkRow title="Task 1" />
        </WorkGroup>
      </LocaleProvider>,
    );
    expect(rows()).toHaveLength(1);
    expect(screen.queryByRole("heading")).toBeNull();
    expect(screen.queryByText("1")).toBeNull();
  });

  it("draws every row up to the limit under its heading and count", () => {
    render(group(WORK_GROUP_FOLD.limit));
    const region = screen.getByRole("region", { name: "Tasks" });
    expect(within(region).queryByText("7")).not.toBeNull();
    expect(rows()).toHaveLength(7);
    expect(screen.queryByRole("button", { name: /^Show/ })).toBeNull();
  });

  it("folds a longer list, and moves focus to the first row it reveals", async () => {
    render(group(12));
    expect(rows()).toHaveLength(WORK_GROUP_FOLD.shown);
    await userEvent.click(screen.getByRole("button", { name: "Show 7 more" }));
    expect(rows()).toHaveLength(12);
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Task 6" }),
    );
  });

  it("stays open once the caller opened it", () => {
    const { rerender } = render(group(12, true));
    expect(rows()).toHaveLength(12);
    rerender(group(12, false));
    expect(rows()).toHaveLength(12);
  });
});
