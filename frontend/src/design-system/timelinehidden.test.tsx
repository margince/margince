/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { browserZone } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { withEmailOpener } from "../lib/openemail";
import {
  hiddenNewsletters,
  hiddenThread,
  mail,
  restored,
} from "../testing/hiddenmail.testkit";
import { activityTimeline } from "./activitytimeline";
import { Button } from "./atoms";
import { GroupedTimelineList, TimelineList } from "./timeline";
import { groupChronology } from "./timelinegroups";

type Activity = components["schemas"]["Activity"];

afterEach(cleanup);

const HIDDEN = en["hiddenMail.badge"];
const NEEDS_REPLY = en["email.move.needsReply"];

// The rows as a record page builds them, with an opener on every email.
function rowsOf(activities: readonly Activity[], onOpen = vi.fn()) {
  return withEmailOpener(
    activityTimeline([...activities], undefined, (activity) => (
      <Button>{`Verb ${activity.id}`}</Button>
    )),
    onOpen,
  );
}

const listOf = (activities: readonly Activity[]) => (
  <LocaleProvider initial="en">
    <GroupedTimelineList
      zone={browserZone()}
      groups={groupChronology(rowsOf(activities))}
    />
  </LocaleProvider>
);

const draw = (activities: readonly Activity[]) => rtlRender(listOf(activities));

const verbs = () =>
  screen.queryAllByRole("button", { name: /^Verb/ }).map((b) => b.textContent);

it("marks a hidden thread once, in place of its reply status", async () => {
  const { container } = draw(hiddenThread);
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: /earlier message/ }));

  expect(container.querySelectorAll("[data-entry]")).toHaveLength(2);
  expect(screen.getAllByText(HIDDEN)).toHaveLength(1);
  expect(screen.queryByText(NEEDS_REPLY)).toBeNull();
  expect(verbs()).toEqual(["Verb m2"]);
});

it("opens no hidden message, and leaves it out of the tab order", () => {
  draw(hiddenThread);
  expect(document.querySelector("[aria-haspopup=dialog]")).toBeNull();
  expect(document.querySelector(".tl-msg-open")).toBeNull();
});

it.each(["first", "last"])(
  "keeps a visible mail's own row whole when its hidden copy sorts %s",
  (place) => {
    const at = "2026-08-13T16:40:00Z";
    const visible = restored(mail("seen", at));
    const copy = mail("copy", at);
    draw(place === "first" ? [copy, visible] : [visible, copy]);

    const rowOf = (id: string) => {
      const row = document.querySelector<HTMLElement>(`[data-holds~="${id}"]`);
      if (!row) throw new Error(`no row holds ${id}`);
      return within(row);
    };
    const seen = rowOf("seen");
    expect(seen.getByText("1 message")).toBeInTheDocument();
    expect(seen.getByText(NEEDS_REPLY)).toBeInTheDocument();
    expect(seen.queryByText(HIDDEN)).toBeNull();
    expect(seen.getByRole("button", { name: "Verb seen" })).toBeInTheDocument();
    const hidden = rowOf("copy");
    expect(hidden.getByText(HIDDEN)).toBeInTheDocument();
    expect(hidden.queryByText(NEEDS_REPLY)).toBeNull();
    expect(verbs()).toHaveLength(2);
  },
);

it("marks a lone hidden invitation in place of its invitation badge", () => {
  const invite = mail("i1", "2026-08-13T16:40:00Z");
  rtlRender(
    <LocaleProvider initial="en">
      <TimelineList
        zone={browserZone()}
        entries={rowsOf([
          {
            ...invite,
            email_summary: invite.email_summary && {
              ...invite.email_summary,
              calendar_invitation: { response: "needs_action" },
            },
          },
        ])}
      />
    </LocaleProvider>,
  );
  expect(screen.getByText(HIDDEN)).toBeInTheDocument();
  expect(screen.queryByText(en["email.invitation.badge"])).toBeNull();
  expect(screen.queryByText(NEEDS_REPLY)).toBeNull();
  expect(document.querySelector("[aria-haspopup=dialog]")).toBeNull();
  expect(verbs()).toEqual(["Verb i1"]);
});

it("offers no verb on a folded hidden run, and one on each opened member", async () => {
  draw(hiddenNewsletters);
  expect(screen.getAllByText(HIDDEN)).toHaveLength(1);
  expect(verbs()).toEqual([]);

  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: en["timeline.group.expand"] }));
  expect(screen.getAllByText(HIDDEN)).toHaveLength(3);
  expect(verbs()).toEqual(["Verb n3", "Verb n2", "Verb n1"]);
});

it("offers the verb of a run holding one hidden mail, open or closed", async () => {
  draw(hiddenNewsletters.slice(0, 1));
  expect(verbs()).toEqual(["Verb n3"]);
  await userEvent
    .setup()
    .click(screen.getByRole("button", { name: en["timeline.group.expand"] }));
  expect(verbs()).toEqual(["Verb n3"]);
});

it("counts no commitment to review on hidden mail, which the drawer cannot open", () => {
  const admission: Partial<Activity> = {
    commitment_admissions: [
      {
        locator: "body:1",
        summary: "Send the renewal terms",
        source_quote: "The price stays as agreed.",
        outcome: "withheld",
        current_work: false,
        rule_version: "1",
        evidence_ids: [],
        evaluated_at: "2026-08-13T16:41:00Z",
      },
    ],
  };
  const [hidden, shown] = rowsOf([
    mail("c1", "2026-08-13T16:40:00Z", admission),
    restored(mail("c2", "2026-08-13T16:40:00Z", admission)),
  ]);
  expect(hidden?.commitmentReviewCount).toBe(0);
  expect(shown?.commitmentReviewCount).toBe(1);
});

it("leaves visible mail as it was: its status, its opener, its verbs on hover", async () => {
  const onOpen = vi.fn();
  rtlRender(
    <LocaleProvider initial="en">
      <GroupedTimelineList
        zone={browserZone()}
        groups={groupChronology(rowsOf(hiddenThread.map(restored), onOpen))}
      />
    </LocaleProvider>,
  );
  expect(screen.getByText(NEEDS_REPLY)).toBeInTheDocument();
  expect(screen.queryByText(HIDDEN)).toBeNull();
  expect(document.querySelector(".tl-actions-inview")).toBeNull();
  const opener = document.querySelector<HTMLElement>("[aria-haspopup=dialog]");
  if (!opener) throw new Error("a visible message has no opener");
  await userEvent.setup().click(opener);
  expect(onOpen).toHaveBeenCalledWith("m2");
});

it("holds an opened run open for the older mail a later page adds to it", async () => {
  const [top, middle, last] = hiddenNewsletters;
  const user = userEvent.setup();
  const { rerender } = draw([top]);
  await user.click(
    screen.getByRole("button", { name: en["timeline.group.expand"] }),
  );
  rerender(listOf([top, middle, last]));
  expect(verbs()).toEqual(["Verb n3", "Verb n2", "Verb n1"]);
  rerender(listOf([restored(top), middle, last]));

  const rest = document.querySelector<HTMLElement>('[data-holds~="n2"]');
  if (!rest) throw new Error("the rest of the run has no row");
  const inRest = within(rest);
  await user.click(
    inRest.getByRole("button", { name: en["timeline.group.collapse"] }),
  );
  // Closed by hand, it stays closed when its newest mail leaves it.
  rerender(listOf([restored(top), restored(middle), last]));
  const oldest = document.querySelector<HTMLElement>('[data-holds~="n1"]');
  expect(
    oldest &&
      within(oldest).getByRole("button", { name: en["timeline.group.expand"] }),
  ).toBeInTheDocument();
});
