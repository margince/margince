// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useEffect } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { EvidenceMark } from "./evidencemark";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";
import { Popover } from "./popover";
import { type Toast, ToastProvider, ToastRegion, useToast } from "./toast";

// A PORTALLED PANEL BEHAVES, FOR FOCUS, AS THOUGH IT SAT BY ITS TRIGGER.
//
// Both components that portal a panel are asked the same three questions here,
// because the rule they share is one rule: two copies of it drifted into having
// the same two holes, which is what put this suite in front of the hook rather
// than in front of either caller.
//
// Each case is written against what a reader would DO — press, tab, walk the
// pointer away — rather than against the hook's own shape, so a third component
// adopting the rule joins by being added to the table below.
//
// The one case NOT here is a panel opened inside a dialog, where this rule
// stands down and the dialog's trap owns Tab. That belongs to the trap and is
// held from its side, in modal.test.tsx — "holds Tab in the open panel the
// reader is in" fails the moment this rule stops standing down.

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

// THE PAGE AROUND THE TRIGGER, which is the whole subject: Tab out of the panel
// has to reach "after", the control that follows the trigger on screen, and not
// whatever the body happens to render next.
function page(trigger: ReactNode) {
  return (
    <LocaleProvider initial="en">
      <ToastProvider>
        <button type="button">before</button>
        {trigger}
        <button type="button">after</button>
        <HoldToast />
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>
  );
}

let toast: Toast | null = null;
function HoldToast() {
  const controls = useToast();
  useEffect(() => {
    toast = controls;
  }, [controls]);
  return null;
}

function showUndo() {
  act(() => {
    toast?.show("Hidden", {
      sticky: true,
      action: { kind: "undo", label: "Undo", onAct: () => undefined },
    });
  });
  const shown = within(screen.getByRole("status"));
  return {
    undo: shown.getByRole("button", { name: "Undo" }),
    putDown: shown.getByRole("button", { name: "Close" }),
  };
}

function showRefusal() {
  act(() => {
    toast?.show("Not sent.", { tone: "danger", sticky: true });
  });
  return within(screen.getByRole("status")).getByRole("button", {
    name: "Close",
  });
}

// Longer than any window the hover hook measures — its settle ceiling, its
// close grace, its poll. Advancing by it settles whatever the pointer is doing
// without this file holding a second copy of numbers that belong to that hook.
const PAST_EVERY_THRESHOLD = 1000;

function settle(move: () => void) {
  act(() => {
    move();
  });
  act(() => {
    vi.advanceTimersByTime(PAST_EVERY_THRESHOLD);
  });
}

const PANELS = [
  {
    name: "Popover",
    render: () =>
      render(
        page(
          <Popover label="How it stands" onHover>
            <button type="button">Full history</button>
          </Popover>,
        ),
      ),
    triggerName: "How it stands",
    keepsPressed: false,
  },
  {
    name: "EvidenceMark",
    render: () =>
      render(
        page(
          <EvidenceMark
            value="Google"
            source={{ provenance: { kind: "agent", agent: "capture" } }}
            onOpenHistory={() => {}}
            historyLabel="Full history"
          />,
        ),
      ),
    triggerName: /Google/,
    keepsPressed: true,
  },
];

describe.each(PANELS)(
  "$name's portalled panel",
  ({ render: mount, triggerName, keepsPressed }) => {
    // A press is the reader asking for the panel, so focus follows them into it.
    // Everything below stands on this: a panel nobody's focus ever reaches has no
    // focus to lose or to hand back.
    it("takes focus into its own control when a press opens it", async () => {
      mount();

      await userEvent.click(screen.getByRole("button", { name: triggerName }));

      await waitFor(() =>
        expect(document.activeElement?.textContent).toBe("Full history"),
      );
    });

    // Tab off the last stop in the panel goes where it would have gone if the
    // panel were the trigger's next sibling — which is what the portal took away.
    // Before this it walked into whatever the body rendered next: a toast region,
    // the next portal, the top of the document.
    it("tabs forward to the control after the trigger, not after the body", async () => {
      const user = userEvent.setup();
      mount();
      await user.click(screen.getByRole("button", { name: triggerName }));
      await waitFor(() =>
        expect(document.activeElement?.textContent).toBe("Full history"),
      );

      await user.tab();

      expect(document.activeElement?.textContent).toBe("after");
    });

    // A toast is timed and last in the DOM, so it comes before the rest of the page.
    it("tabs through a toast's controls on the way, and back into the panel", async () => {
      const user = userEvent.setup();
      mount();
      await user.click(screen.getByRole("button", { name: triggerName }));
      const inPanel = screen.getByRole("button", {
        name: en["record.fullHistory"],
      });
      await waitFor(() => expect(document.activeElement).toBe(inPanel));
      const { undo, putDown } = showUndo();

      await user.tab();
      expect(document.activeElement).toBe(undo);
      await user.tab({ shift: true });
      expect(document.activeElement).toBe(inPanel);

      await user.tab();
      await user.tab();
      expect(document.activeElement).toBe(putDown);
      await user.tab();
      expect(document.activeElement?.textContent).toBe("after");
      expect(inPanel.isConnected).toBe(true);
    });

    it("stops on a toast's one control, both on the way out and on the way back", async () => {
      const user = userEvent.setup();
      mount();
      await user.click(screen.getByRole("button", { name: triggerName }));
      const inPanel = screen.getByRole("button", {
        name: en["record.fullHistory"],
      });
      await waitFor(() => expect(document.activeElement).toBe(inPanel));
      const putDown = showRefusal();

      await user.tab();
      expect(document.activeElement).toBe(putDown);
      await user.tab({ shift: true });
      expect(document.activeElement).toBe(inPanel);

      await user.tab();
      await user.tab();
      expect(document.activeElement?.textContent).toBe("after");
    });

    // And backward off the first stop returns to the trigger, so a reader who
    // over-shot can step back into the value the panel is about.
    it("tabs backward to the trigger", async () => {
      const user = userEvent.setup();
      mount();
      await user.click(screen.getByRole("button", { name: triggerName }));
      await waitFor(() =>
        expect(document.activeElement?.textContent).toBe("Full history"),
      );

      await user.tab({ shift: true });

      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: triggerName }),
      );
    });

    // THE CLOSE THAT DROPPED FOCUS ON THE FLOOR. A pointer leaving the trigger
    // schedules a close through the hover grace period, and the panel then
    // unmounts with one of its controls still focused — so focus fell to <body>
    // and the reader's next Tab started the page again from the top.
    //
    // ON A CLOCK THIS TEST OWNS, `performance` included, for the reason
    // hoverintent.ts states in its own header: the hook reasons in real
    // milliseconds, so a case that renders one and then asserts is racing a timer
    // and loses on whichever machine is busiest. `PAST_EVERY_THRESHOLD` is
    // deliberately a round number well beyond the hook's ceiling and grace rather
    // than a copy of either — the claim here is about what happens after they
    // elapse, not about what they are.
    it("closes a hovered panel when the pointer leaves, and hands focus back", () => {
      takeHoverClock();
      armHoverIntent();
      mount();
      const trigger = screen.getByRole("button", { name: triggerName });
      settle(() => fireEvent.pointerEnter(trigger));
      const control = screen.getByRole("button", {
        name: en["record.fullHistory"],
      });
      act(() => control.focus());

      settle(() => fireEvent.pointerLeave(trigger));

      expect(control.isConnected).toBe(false);
      expect(document.activeElement).toBe(trigger);
    });

    it(`${keepsPressed ? "keeps" : "closes"} a pressed panel when the pointer leaves`, () => {
      takeHoverClock();
      armHoverIntent();
      mount();
      const trigger = screen.getByRole("button", { name: triggerName });
      act(() => {
        fireEvent.click(trigger);
      });
      const control = screen.getByRole("button", {
        name: en["record.fullHistory"],
      });
      expect(document.activeElement).toBe(control);

      // The hook schedules a close only for a pointer it saw arrive.
      settle(() => fireEvent.pointerEnter(trigger));
      settle(() => fireEvent.pointerLeave(trigger));

      expect(control.isConnected).toBe(keepsPressed);
      expect(document.activeElement).toBe(keepsPressed ? control : trigger);
    });
  },
);

// AND THE RETURN DOES NOT OVER-FIRE.
//
// A control inside the panel may close it and send the reader somewhere on
// purpose — the receipt's "Full history" opens a drawer and focuses it. A
// return firing there would drag them straight back out of what they just
// opened, so the rule answers only the case where the unmount left focus on
// `<body>` with nobody claiming it.
//
// Asked of the evidence mark alone, because it is the one of the two whose
// panel carries a control that closes the panel itself.
it("leaves focus where a closing control put it", async () => {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <button type="button" id="drawer">
        the drawer this opened
      </button>
      <EvidenceMark
        value="Google"
        source={{ provenance: { kind: "agent", agent: "capture" } }}
        onOpenHistory={() => {
          document.getElementById("drawer")?.focus();
        }}
        historyLabel="Full history"
      />
    </LocaleProvider>,
  );
  const trigger = screen.getByRole("button", { name: /Google/ });
  await user.click(trigger);
  await waitFor(() =>
    expect(document.activeElement?.textContent).toBe("Full history"),
  );

  await user.click(
    screen.getByRole("button", { name: en["record.fullHistory"] }),
  );

  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: en["record.fullHistory"] }),
    ).toBeNull(),
  );
  expect(document.activeElement?.textContent).toBe("the drawer this opened");
});

// With nothing after the trigger, Tab off the panel's last stop is the
// browser's own, run from the trigger, so one press leaves the page.
it("hands Tab to the browser from the trigger when no stop follows it", async () => {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <Popover label="How it stands">
        <button type="button">Full history</button>
      </Popover>
    </LocaleProvider>,
  );
  const trigger = screen.getByRole("button", { name: "How it stands" });
  await user.click(trigger);
  const last = screen.getByRole("button", { name: en["record.fullHistory"] });
  await waitFor(() => expect(document.activeElement).toBe(last));

  expect(fireEvent.keyDown(last, { key: "Tab" })).toBe(true);
  expect(document.activeElement).toBe(trigger);
});

// A refused control cannot take focus, so a panel that opens on one must land
// on the first control that can, or the reader stays outside a panel of controls.
it("takes focus past a refused control to the first one that answers", async () => {
  const user = userEvent.setup();
  render(
    page(
      <Popover label="Who can see this">
        <button type="button" disabled>
          Only the owner
        </button>
        <button type="button">Everyone</button>
      </Popover>,
    ),
  );
  await user.click(screen.getByRole("button", { name: "Who can see this" }));
  await waitFor(() =>
    expect(document.activeElement?.textContent).toBe("Everyone"),
  );
});

// The toast is last in the DOM, so the browser's own Tab from it leaves the page.
it("leaves Tab off the toast to the browser when no stop follows the trigger", async () => {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <ToastProvider>
        <HoldToast />
        <Popover label="How it stands">
          <button type="button">Full history</button>
        </Popover>
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>,
  );
  await user.click(screen.getByRole("button", { name: "How it stands" }));
  await waitFor(() =>
    expect(document.activeElement?.textContent).toBe("Full history"),
  );
  const { putDown } = showUndo();
  await user.tab();
  await user.tab();
  expect(document.activeElement).toBe(putDown);

  expect(fireEvent.keyDown(putDown, { key: "Tab" })).toBe(true);
  expect(document.activeElement).toBe(putDown);
});

// The panel can close while the reader is on the toast, and so can the part its
// trigger stands in. Neither is then there to go back to.
it("goes back from the toast to the control that opens the trigger's closed part", async () => {
  const user = userEvent.setup();
  const pageWith = (folded: boolean) => (
    <LocaleProvider initial="en">
      <ToastProvider>
        <HoldToast />
        <button type="button" aria-expanded={!folded} aria-controls="part">
          All details
        </button>
        <div id="part" hidden={folded}>
          <Popover label="Stage" open={!folded}>
            <button type="button">Move</button>
          </Popover>
        </div>
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>
  );
  const { rerender } = render(pageWith(false));
  const { undo } = showUndo();
  const move = screen.getByRole("button", { name: "Move" });
  move.focus();
  await user.tab();
  expect(document.activeElement).toBe(undo);
  rerender(pageWith(true));

  await user.tab({ shift: true });
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "All details" }),
  );
});
