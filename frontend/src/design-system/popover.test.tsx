/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { Heading } from "./heading";
import { armHoverIntent, takeHoverClock } from "./hoverintent-testing";
import { Modal } from "./modal";
import { Popover, PopoverSheet } from "./popover";
import { Select } from "./select";

afterEach(() => {
  cleanup();
  // A no-op unless a case below took the clock. One case does, and a fake
  // clock left standing would hand the next test a `setTimeout` nobody runs.
  vi.useRealTimers();
});

// The whole reason this is not a Disclosure: the aside is not on the page
// until it is asked for, and asking for it does not move what is around it.
it("keeps the aside off the page until the trigger is pressed", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="How it stands">Two of three invoices are late.</Popover>,
  );

  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  expect(screen.getByRole("button").getAttribute("aria-expanded")).toBe(
    "false",
  );

  await user.click(screen.getByRole("button", { name: "How it stands" }));

  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
  expect(screen.getByRole("button").getAttribute("aria-expanded")).toBe("true");
});

// An id the page does not hold is an invalid reference (axe
// aria-valid-attr-value), and the panel is drawn only while open.
it("points the trigger at its panel only while the panel is drawn", async () => {
  const user = userEvent.setup();
  render(<Popover label="How it stands">Two of three are late.</Popover>);
  const trigger = screen.getByRole("button", { name: "How it stands" });
  expect(trigger.hasAttribute("aria-controls")).toBe(false);

  await user.click(trigger);
  const panelId = trigger.getAttribute("aria-controls");
  expect(document.getElementById(panelId ?? "")?.textContent).toBe(
    "Two of three are late.",
  );

  await user.click(trigger);
  expect(screen.queryByText("Two of three are late.")).toBeNull();
  expect(trigger.hasAttribute("aria-controls")).toBe(false);
});

// The panel is portalled to the body, so it is nowhere near its trigger in the
// tree. It has to say what it is an aside TO, or a screen reader meets a
// paragraph belonging to nothing.
it("names the panel by the trigger that opened it", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="What makes up this score">
      Payment, replies, spread.
    </Popover>,
  );
  await user.click(screen.getByRole("button"));

  const panel = screen.getByRole("region", {
    name: "What makes up this score",
  });
  expect(panel.textContent).toBe("Payment, replies, spread.");
});

// Escape puts the reader back on the button rather than at the top of the
// document, which is where focus lands when the node holding it disappears.
it("closes on Escape and hands focus back to the trigger", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="How it stands">Two of three invoices are late.</Popover>,
  );
  const trigger = screen.getByRole("button");
  await user.click(trigger);

  await user.keyboard("{Escape}");

  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

// A dialog raised over an open aside owns Escape: the aside answering too
// closed the layer the reader cannot see and left the one they can.
it("leaves Escape to a dialog raised over it", async () => {
  const onDialogClose = vi.fn();
  const page = (dialogOpen: boolean) => (
    <>
      <Popover label="How it stands">Two of three invoices are late.</Popover>
      <Modal
        open={dialogOpen}
        onClose={onDialogClose}
        labelledBy="edit"
        intent="form"
      >
        <Heading size="large" id="edit">
          Edit deal
        </Heading>
      </Modal>
    </>
  );
  const user = userEvent.setup();
  const { rerender } = render(page(false));
  await user.click(screen.getByRole("button", { name: "How it stands" }));
  rerender(page(true));

  await user.keyboard("{Escape}");

  expect(onDialogClose).toHaveBeenCalledOnce();
  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
});

it("closes when the reader clicks away from it", async () => {
  const user = userEvent.setup();
  render(
    <>
      <p>Elsewhere on the card</p>
      <Popover label="How it stands">Two of three invoices are late.</Popover>
    </>,
  );
  await user.click(screen.getByRole("button"));

  await user.click(screen.getByText("Elsewhere on the card"));

  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
});

// A click INSIDE the panel is a click outside the trigger's own box, because
// the panel is portalled — the panel has to be part of "inside" or its own
// content dismisses it.
it("stays open when the reader clicks inside the panel", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="How it stands">
      <a href="#invoices">The three invoices</a>
    </Popover>,
  );
  await user.click(screen.getByRole("button", { name: "How it stands" }));

  await user.click(screen.getByRole("link", { name: "The three invoices" }));

  expect(screen.getByRole("link", { name: "The three invoices" })).toBeTruthy();
});

function SelectInPopover({ long = false }: { long?: boolean }) {
  const [colleague, setColleague] = useState("");
  return (
    <Popover label="Access">
      <Select
        aria-label="Hand over to"
        placeholder="Choose a colleague"
        options={[
          { value: "rep-one", label: "Rep One" },
          { value: "rep-two", label: "Rep Two" },
          ...(long
            ? Array.from({ length: 12 }, (_, i) => ({
                value: `rep-${i}`,
                label: `Colleague ${i}`,
              }))
            : []),
        ]}
        value={colleague}
        onChange={setColleague}
      />
    </Popover>
  );
}

// A select's list is portalled to the body, outside the panel. A mouse press
// on its option must not count as a press away from the panel.
it("keeps the panel and the pick when an option of a select inside it is clicked", async () => {
  const user = userEvent.setup();
  render(<SelectInPopover />);
  await user.click(screen.getByRole("button", { name: "Access" }));
  await user.click(screen.getByRole("combobox", { name: "Hand over to" }));

  await user.click(screen.getByRole("option", { name: "Rep Two" }));

  expect(
    screen.getByRole("combobox", { name: "Hand over to" }).textContent,
  ).toContain("Rep Two");
});

it("keeps the parent panel open when the long select filter is clicked", async () => {
  const user = userEvent.setup();
  render(<SelectInPopover long />);
  await user.click(screen.getByRole("button", { name: "Access" }));
  await user.click(screen.getByRole("combobox", { name: "Hand over to" }));
  const filter = screen.getByRole("combobox", {
    name: englishCopy["select.filter"],
  });
  await user.click(filter);
  await user.type(filter, "Rep Two");
  await user.click(screen.getByRole("option", { name: "Rep Two" }));
  expect(
    screen.getByRole("combobox", { name: "Hand over to" }).textContent,
  ).toContain("Rep Two");
});

it("closes an open select list on Escape before the panel around it", async () => {
  const user = userEvent.setup();
  render(<SelectInPopover />);
  await user.click(screen.getByRole("button", { name: "Access" }));
  await user.click(screen.getByRole("combobox", { name: "Hand over to" }));

  await user.keyboard("{Escape}");
  expect(screen.queryByRole("option", { name: "Rep Two" })).toBeNull();
  expect(screen.getByRole("combobox", { name: "Hand over to" })).toBeTruthy();

  await user.keyboard("{Escape}");
  expect(screen.queryByRole("combobox", { name: "Hand over to" })).toBeNull();
});

// A panel with controls in it is a panel a keyboard reader has to be able to
// reach. Prose takes no focus, so the reader stays on the trigger.
it("puts focus on the panel's first control, and leaves prose alone", async () => {
  const user = userEvent.setup();
  const { unmount } = render(
    <Popover label="Send options">
      <button type="button">Schedule send</button>
    </Popover>,
  );
  await user.click(screen.getByRole("button", { name: "Send options" }));
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: englishCopy["compose.schedule"] }),
  );
  unmount();

  render(
    <Popover label="How it stands">Two of three invoices are late.</Popover>,
  );
  const trigger = screen.getByRole("button", { name: "How it stands" });
  await user.click(trigger);
  expect(document.activeElement).toBe(trigger);
});

// A receipt under a reading is read on the way past. It opens when the pointer
// settles and closes when it leaves — and it still answers a click, because a
// touch screen and a keyboard have no hover to give it.
it("opens on a settled pointer only when the caller asks for it", () => {
  // On a clock this case owns, so the absence below is asked past the hook's
  // ceiling rather than before it could have fired.
  takeHoverClock();
  armHoverIntent();
  const restOn = (trigger: HTMLElement) => {
    fireEvent.pointerEnter(trigger);
    act(() => {
      vi.advanceTimersByTime(10_000);
    });
  };
  const { unmount } = render(
    <Popover label="How it stands">Two of three invoices are late.</Popover>,
  );
  restOn(screen.getByRole("button"));
  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  unmount();

  render(
    <Popover label="How it stands" onHover>
      Two of three invoices are late.
    </Popover>,
  );
  restOn(screen.getByRole("button"));
  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
});

it("still opens on a click when it opens on hover", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="How it stands" onHover>
      Two of three invoices are late.
    </Popover>,
  );

  await user.click(screen.getByRole("button"));

  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
});

// The text-trigger shape, so the refusal is held on the bare `<button>` branch
// as well as on the `Button` one below — a prop honoured for one of a
// component's two shapes is a prop that works until someone drops the variant.
it("does not open when the trigger is refused", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="How it stands" disabled>
      Two of three invoices are late.
    </Popover>,
  );
  const trigger = screen.getByRole("button");
  expect(trigger.hasAttribute("disabled")).toBe(true);

  await user.click(trigger);

  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
});

// `disabled` blocks the OPENING and only that.
//
// A panel already open can hold the control that started the write — busy, and
// holding the reader's focus — so closing it under them is the one thing this
// state must not do. And the trigger stays focusable for as long as the panel
// is up, because both close paths hand focus back to it and `.focus()` on a
// natively disabled button is a silent no-op.
it("keeps an open panel, and a focusable trigger, when the caller refuses it", async () => {
  // One instance for the whole test: it carries the input-device state, so a
  // second one would forget which buttons and keys the first left held.
  const user = userEvent.setup();
  const { rerender } = render(
    <Popover label="How it stands" variant="ghost">
      Two of three invoices are late.
    </Popover>,
  );
  const trigger = screen.getByRole("button");
  await user.click(trigger);

  rerender(
    <Popover label="How it stands" variant="ghost" disabled>
      Two of three invoices are late.
    </Popover>,
  );

  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
  expect(trigger.hasAttribute("disabled")).toBe(false);
  trigger.focus();
  expect(document.activeElement).toBe(trigger);

  await user.keyboard("{Escape}");

  // Closed by the reader, and only now refused — so the panel a write has
  // emptied cannot be opened a second time while that write is out.
  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  expect(trigger.hasAttribute("disabled")).toBe(true);
});

// The settled pointer is the SECOND way in, and `disabled` has to refuse it
// too. The hover pair is spread on the same element as the press, so the native
// attribute looks like the guard — it is not: some browsers deliver pointer
// events to a disabled control, and the panel spreads the same pair on itself.
it("does not open on a settled pointer when the trigger is refused", async () => {
  // The hook reasons in `performance.now()`, so that clock is faked alongside
  // the timers. Left running, the poll measures a real elapsed time against a
  // simulated one, the settle never fires, and this case would pass without
  // the guard it exists to hold (hoverintent.ts says so in its own header).
  takeHoverClock();
  armHoverIntent();
  render(
    <Popover label="How it stands" onHover disabled>
      Two of three invoices are late.
    </Popover>,
  );
  const trigger = screen.getByRole("button");

  // The pointer arrives by a raw dispatch rather than through `userEvent`,
  // which is how hoverintent.test.tsx drives this hook as well: `userEvent`
  // waits on the clock between events, and that clock is the one this case has
  // taken, so its first interaction never returns.
  fireEvent.pointerEnter(trigger);
  // Past the hook's CEILING, which settles whatever the pointer is doing — so
  // the settle callback really did run, and the guard is the only thing left
  // between it and an open panel.
  act(() => {
    vi.advanceTimersByTime(500);
  });

  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
});

// The two holds `Button` owns: refused like `disabled`, with focus kept.
const HOLDS = [
  ["pending", { pending: true }],
  ["waiting", { waiting: true }],
] as const;

it.each(HOLDS)(
  "refuses a press on a %s trigger without taking focus off it",
  async (_, hold) => {
    const user = userEvent.setup();
    render(
      <Popover label="How it stands" variant="ghost" {...hold}>
        Two of three are late.
      </Popover>,
    );
    const trigger = screen.getByRole("button");
    expect(trigger.getAttribute("aria-disabled")).toBe("true");
    expect(trigger.hasAttribute("disabled")).toBe(false);

    await user.click(trigger);
    await user.keyboard("{Enter}");

    expect(screen.queryByText("Two of three are late.")).toBeNull();
    expect(document.activeElement).toBe(trigger);
  },
);

it.each(HOLDS)(
  "does not open on a settled pointer when the trigger is %s",
  (_, hold) => {
    takeHoverClock();
    armHoverIntent();
    render(
      <Popover label="How it stands" variant="ghost" onHover {...hold}>
        Two of three are late.
      </Popover>,
    );
    fireEvent.pointerEnter(screen.getByRole("button"));
    act(() => {
      vi.advanceTimersByTime(500);
    });
    expect(screen.queryByText("Two of three are late.")).toBeNull();
  },
);

it.each(HOLDS)(
  "lets a press close an open panel once its trigger is %s, then refuses",
  async (_, hold) => {
    const user = userEvent.setup();
    const { rerender } = render(
      <Popover label="How it stands" variant="ghost">
        Two of three are late.
      </Popover>,
    );
    const trigger = screen.getByRole("button");
    await user.click(trigger);
    rerender(
      <Popover label="How it stands" variant="ghost" {...hold}>
        Two of three are late.
      </Popover>,
    );
    expect(screen.getByText("Two of three are late.")).toBeTruthy();
    expect(trigger.hasAttribute("aria-disabled")).toBe(false);

    await user.click(trigger);

    expect(screen.queryByText("Two of three are late.")).toBeNull();
    expect(trigger.getAttribute("aria-disabled")).toBe("true");
  },
);

// A caller holding the panel open over a write in flight keeps the reader
// where they are: focus follows a close, not a refused one.
it("leaves focus in the panel when its caller refuses the close Escape asks for", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="Assign owner" open onOpenChange={() => {}} dialog>
      <button type="button">Anna Weber</button>
    </Popover>,
  );
  const inside = screen.getByRole("button", { name: "Anna Weber" });
  inside.focus();

  await user.keyboard("{Escape}");

  expect(screen.getByRole("dialog")).toBeTruthy();
  expect(document.activeElement).toBe(inside);
});

it("hands focus back to the trigger when Escape closes a panel focus was in", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="Assign owner" dialog>
      <button type="button">Anna Weber</button>
    </Popover>,
  );
  const trigger = screen.getByRole("button", { name: "Assign owner" });
  await user.click(trigger);
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "Anna Weber" }),
  );

  await user.keyboard("{Escape}");

  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("follows a caller that holds the open state, and tells it of every change", async () => {
  const user = userEvent.setup();
  const onOpenChange = vi.fn();
  const page = (open: boolean) => (
    <Popover label="How it stands" open={open} onOpenChange={onOpenChange}>
      Two of three invoices are late.
    </Popover>
  );
  const { rerender } = render(page(false));

  await user.click(screen.getByRole("button", { name: "How it stands" }));
  expect(onOpenChange).toHaveBeenLastCalledWith(true);
  expect(screen.queryByText("Two of three invoices are late.")).toBeNull();

  rerender(page(true));
  expect(screen.getByText("Two of three invoices are late.")).toBeTruthy();
  await user.keyboard("{Escape}");
  expect(onOpenChange).toHaveBeenLastCalledWith(false);
});

it("refuses to open while a reason stands against it, and names the reason", async () => {
  const user = userEvent.setup();
  render(
    <>
      <p id="why">Only an admin assigns owners.</p>
      <Popover label="Assign owner" variant="ghost" reasonId="why">
        Colleagues
      </Popover>
    </>,
  );
  const trigger = screen.getByRole("button", { name: "Assign owner" });

  await user.click(trigger);

  expect(screen.queryByText("Colleagues")).toBeNull();
  expect(trigger.getAttribute("aria-describedby")).toContain("why");
});

it("announces a panel of controls as a non-modal dialog", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="Add tag" variant="ghost" dialog>
      <button type="button">Renewal</button>
    </Popover>,
  );
  const trigger = screen.getByRole("button", { name: "Add tag" });
  expect(trigger.getAttribute("aria-haspopup")).toBe("dialog");

  await user.click(trigger);

  const panel = screen.getByRole("dialog", { name: "Add tag" });
  expect(panel.getAttribute("aria-modal")).toBeNull();
});

it("leaves a pinned panel to the stylesheet, with no inline position of its own", async () => {
  const user = userEvent.setup();
  render(
    <Popover label="Evidence" variant="ghost" pinned>
      <p>Three emails reference the renewal.</p>
    </Popover>,
  );

  await user.click(screen.getByRole("button", { name: "Evidence" }));

  const panel = screen
    .getByText("Three emails reference the renewal.")
    .closest(".popover-panel");
  expect(panel).not.toBeNull();
  expect(panel?.hasAttribute("style")).toBe(false);
});

it("hands focus back to the control that opened a sheet the caller holds, on Escape", async () => {
  const user = userEvent.setup();
  function CallerOpenedSheet() {
    const [open, setOpen] = useState(false);
    return (
      <>
        <button type="button" onClick={() => setOpen(true)}>
          Edit
        </button>
        <PopoverSheet
          opener="caller"
          open={open}
          onClose={() => setOpen(false)}
          title="Pick a product"
        >
          <p>Pick the product this lead is about.</p>
        </PopoverSheet>
      </>
    );
  }
  render(<CallerOpenedSheet />);
  const edit = screen.getByRole("button", { name: "Edit" });

  await user.click(edit);
  expect(
    await screen.findByRole("dialog", { name: "Pick a product" }),
  ).toBeTruthy();
  await user.keyboard("{Escape}");

  expect(screen.queryByRole("dialog")).toBeNull();
  expect(document.activeElement).toBe(edit);
});

// A page part that closes under the popover opened from it, as a record's head
// does when Back changes the tab.
function TriggerInFoldingPart() {
  const [folded, setFolded] = useState(false);
  return (
    <>
      <button type="button" aria-expanded={!folded} aria-controls="part">
        All details
      </button>
      <div id="part" hidden={folded}>
        <Popover label="Stage" dialog>
          <button type="button" onClick={() => setFolded(true)}>
            Fold the page
          </button>
        </Popover>
        <button type="button">In the part</button>
      </div>
      <button type="button">After the part</button>
    </>
  );
}

it.each([
  ["Escape", "{Escape}", "All details"],
  ["Shift+Tab", "{Shift>}{Tab}{/Shift}", "All details"],
  ["Tab", "{Tab}", "After the part"],
])(
  "leaves a panel whose trigger's part closed on %s for a control on screen",
  async (_key, keys, name) => {
    const user = userEvent.setup();
    render(<TriggerInFoldingPart />);
    await user.click(screen.getByRole("button", { name: "Stage" }));
    await user.click(screen.getByRole("button", { name: "Fold the page" }));

    await user.keyboard(keys);

    expect(document.activeElement).toBe(screen.getByRole("button", { name }));
  },
);
