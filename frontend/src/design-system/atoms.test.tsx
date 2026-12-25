/** @vitest-environment happy-dom */

import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { stable } from "../format/collate";
import { verticalPlacement } from "./anchored";
import {
  Card,
  Checkbox,
  Field,
  Modal,
  OverflowMenu,
  PendingBody,
  Radio,
  SegmentedControl,
  Skeleton,
  StatCard,
  Textarea,
  TextInput,
} from "./atoms";
import { ConfirmModal } from "./confirmmodal";
import { Heading } from "./heading";
import { Select } from "./select";

// The dropdown these cases pair with a Field is the Select from select.tsx — a
// button and a portalled listbox, not a native `<select>`. Its own behaviour is
// specified in select.test.tsx; here it stands in for "a control a Field wires
// up", which is the only thing these cases are about.
const STAGES = [
  { value: "won", label: "Won" },
  { value: "lost", label: "Lost" },
];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The items are components with their own reads — the company's edit form
// fetches the user roster and the custom-field catalogue — so rendering them
// before the menu is ever opened made every reader of every record page pay
// for actions they did not take.
it("does not mount its items until the menu is first opened", async () => {
  let mounted = 0;
  function CostlyAction() {
    mounted += 1;
    return <button type="button">Merge</button>;
  }
  render(
    <OverflowMenu label="More actions">
      <CostlyAction />
    </OverflowMenu>,
  );
  expect(mounted).toBe(0);

  await userEvent.click(screen.getByRole("button", { name: "More actions" }));
  expect(mounted).toBeGreaterThan(0);

  // And they stay mounted once opened: an item's dialog restores focus to the
  // element that opened it, which must survive the panel being hidden again.
  await userEvent.click(screen.getByRole("button", { name: "More actions" }));
  // hidden: true — the closed panel is `hidden`, and the point is that the
  // item is still in the tree rather than visible.
  expect(
    screen.getByRole("button", { name: "Merge", hidden: true }),
  ).toBeTruthy();
});

// A card that hides its own overflow — every Panel does, so full-bleed rows
// respect its radius — used to clip this panel to the card's edge, and a menu
// on the last row lost the actions it exists to offer. The panel is drawn at
// the body and positioned against the trigger, so no ancestor can crop it.
it("draws its panel outside the container that would clip it", async () => {
  const user = userEvent.setup();
  const { container } = render(
    <OverflowMenu label="More actions">
      <button type="button">Archive</button>
    </OverflowMenu>,
  );

  await user.click(screen.getByRole("button", { name: "More actions" }));

  const items = screen.getByRole("button", { name: "Archive" }).parentElement;
  expect(items?.className).toContain("overflow-menu-items");
  expect(container.contains(items)).toBe(false);
  expect(document.body.contains(items)).toBe(true);
  // Positioned, not statically placed: a panel at the document's top-left is a
  // panel that has lost its trigger.
  expect(items?.getAttribute("style")).toContain("top:");
});

// An item that DID something is finished, and a menu still standing over the
// page after it reads as a control that never took the press. Focus goes back
// to the trigger rather than being dropped on <body> with the panel that held
// it: the reader's place is the button they opened.
it("closes and returns focus to the trigger when an item is chosen", async () => {
  const user = userEvent.setup();
  render(
    <OverflowMenu label="More actions">
      <button type="button">Archive</button>
    </OverflowMenu>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });
  await user.click(trigger);

  await user.click(screen.getByRole("button", { name: "Archive" }));

  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(document.activeElement).toBe(trigger);
});

// The panel is a sibling of the trigger in the DOM, so "click outside" has to
// mean outside BOTH — otherwise pressing anything in the panel reads as
// clicking away. The caller's own prose lives in here too (the one sentence
// saying why an archived record refuses these verbs), and a click landing on a
// paragraph has chosen nothing.
it("stays open when the click inside the panel chose nothing", async () => {
  const user = userEvent.setup();
  render(
    <OverflowMenu label="More actions">
      <p>Archived accounts take no writes.</p>
      <button type="button">Archive</button>
    </OverflowMenu>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });
  await user.click(trigger);

  await user.click(screen.getByText("Archived accounts take no writes."));

  expect(trigger.getAttribute("aria-expanded")).toBe("true");
});

// A toggle is not a verb. The reader opened this menu to set two switches, and
// the control that drew a region open is also the only one that closes it — so
// an item that SAYS it is a setting (aria-pressed, aria-expanded) leaves the
// panel standing while the verbs beside it do not.
it("stays open when the item chosen sets something rather than doing it", async () => {
  const user = userEvent.setup();
  function InspectorToggle() {
    const [open, setOpen] = useState(false);
    return (
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((was) => !was)}
      >
        Runs
      </button>
    );
  }
  render(
    <OverflowMenu label="More actions">
      <InspectorToggle />
    </OverflowMenu>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });
  await user.click(trigger);

  await user.click(screen.getByRole("button", { name: "Runs" }));

  expect(trigger.getAttribute("aria-expanded")).toBe("true");
});

function DialogAction() {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        Merge with…
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy="merge"
        intent="form"
      >
        <Heading size="large" id="merge">
          Merge with…
        </Heading>
      </Modal>
    </>
  );
}

// A dialog put up from the menu owns the screen, so the menu does not stand
// behind it. Focus waits on the trigger, so closing the dialog lands there.
it("closes when an item opens a dialog, and the dialog hands focus back to the trigger", async () => {
  const user = userEvent.setup();
  render(
    <OverflowMenu label="More actions">
      <DialogAction />
    </OverflowMenu>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });
  await user.click(trigger);

  await user.click(screen.getByRole("button", { name: "Merge with…" }));

  expect(
    await screen.findByRole("dialog", { name: "Merge with…" }),
  ).toBeTruthy();
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(
    document.querySelector(".overflow-menu-items")?.hasAttribute("hidden"),
  ).toBe(true);
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(document.activeElement).toBe(trigger);
});

// The item's dialog is its child in React, so a press inside that dialog bubbles
// to the panel. It chose nothing in the menu, and focus stays in the dialog.
it("leaves focus in a dialog an item opened when a button inside it is pressed", async () => {
  const user = userEvent.setup();
  function GrowingDialogAction() {
    const [open, setOpen] = useState(false);
    const [rows, setRows] = useState(0);
    return (
      <>
        <button type="button" onClick={() => setOpen(true)}>
          Merge with…
        </button>
        <Modal
          open={open}
          onClose={() => setOpen(false)}
          labelledBy="merge-rows"
          intent="form"
        >
          <Heading size="large" id="merge-rows">
            Merge with…
          </Heading>
          <button type="button" onClick={() => setRows(rows + 1)}>
            Add row {rows}
          </button>
        </Modal>
      </>
    );
  }
  render(
    <OverflowMenu label="More actions">
      <GrowingDialogAction />
    </OverflowMenu>,
  );
  await user.click(screen.getByRole("button", { name: "More actions" }));
  await user.click(screen.getByRole("button", { name: "Merge with…" }));
  await user.click(await screen.findByRole("button", { name: "Add row 0" }));

  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "Add row 1" }),
  );
});

// A menu drawn INSIDE a dialog is not under it: the dialog is the page it sits
// on, so Escape and a chosen verb still close the menu, and only the menu.
it("closes on Escape and on a chosen verb when it sits inside a dialog", async () => {
  const onDialogClose = vi.fn();
  const user = userEvent.setup();
  render(
    <Modal open onClose={onDialogClose} labelledBy="deal" intent="form">
      <Heading size="large" id="deal">
        Deal
      </Heading>
      <OverflowMenu label="More actions">
        <button type="button">Archive</button>
      </OverflowMenu>
    </Modal>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });

  await user.click(trigger);
  await user.keyboard("{Escape}");
  expect(trigger.getAttribute("aria-expanded")).toBe("false");

  await user.click(trigger);
  await user.click(screen.getByRole("button", { name: "Archive" }));
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(onDialogClose).not.toHaveBeenCalled();
});

// At the body the panel sits under the dialog's overlay, where no press reaches it.
it("hangs its panel in the dialog it sits inside, and closes on a press elsewhere in it", async () => {
  const user = userEvent.setup();
  render(
    <Modal open onClose={() => {}} labelledBy="deal" intent="drawer">
      <Heading size="large" id="deal">
        Deal
      </Heading>
      <OverflowMenu label="More actions">
        <button type="button">Archive</button>
      </OverflowMenu>
    </Modal>,
  );
  const trigger = screen.getByRole("button", { name: "More actions" });

  await user.click(trigger);
  const item = screen.getByRole("button", { name: "Archive" });
  expect(item.closest(".overlay")).toBe(trigger.closest(".overlay"));

  await user.click(screen.getByRole("heading", { name: "Deal" }));
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
});

it("mounts kept items once when the menu sits in a drawer", () => {
  let mounts = 0;
  function KeptAction() {
    useEffect(() => {
      mounts += 1;
    }, []);
    return <button type="button">Export</button>;
  }
  render(
    <Modal open onClose={() => {}} labelledBy="list" intent="drawer">
      <Heading size="large" id="list">
        List
      </Heading>
      <OverflowMenu label="More actions" keepMounted>
        <KeptAction />
      </OverflowMenu>
    </Modal>,
  );

  expect(mounts).toBe(1);
});

it("stacks a confirm opened from a menu in a drawer after that drawer", async () => {
  const user = userEvent.setup();
  function ArchiveItem() {
    const [asking, setAsking] = useState(false);
    return (
      <>
        <button type="button" onClick={() => setAsking(true)}>
          Archive
        </button>
        <ConfirmModal
          open={asking}
          onClose={() => setAsking(false)}
          title="Archive this deal?"
          confirmLabel="Archive"
          onConfirm={() => setAsking(false)}
        >
          <p>It leaves the pipeline.</p>
        </ConfirmModal>
      </>
    );
  }
  render(
    <Modal open onClose={() => {}} labelledBy="deal" intent="drawer">
      <Heading size="large" id="deal">
        Deal
      </Heading>
      <OverflowMenu label="More actions">
        <ArchiveItem />
      </OverflowMenu>
    </Modal>,
  );

  await user.click(screen.getByRole("button", { name: "More actions" }));
  await user.click(screen.getByRole("button", { name: "Archive" }));

  const overlays = [...document.body.children].filter((node) =>
    node.classList.contains("overlay"),
  );
  const confirm = screen.getByRole("dialog", { name: "Archive this deal?" });
  expect(overlays).toHaveLength(2);
  expect(confirm.closest(".overlay")).toBe(overlays[1]);
  expect(
    document.querySelector(".overflow-menu-items")?.closest(".overlay"),
  ).toBe(overlays[0]);
});

// The trigger's own geometry, asserted here because this is the design system's
// own primitive: it draws the ellipsis on every record header in the product, so
// a rectangle here is a rectangle everywhere at once. `btn-icon` is what makes a
// button square and drops the width floor a WORD needs, and the trigger has no
// word — it was a bare `.btn` with a padding rule of its own, which is how a
// square came to be drawn 30px or 36px wide depending on which of two
// equal-specificity rules the sheet order happened to put last.
it("draws its trigger as the square the icon-only button defines", () => {
  render(
    <OverflowMenu label="More actions">
      <button type="button">Merge</button>
    </OverflowMenu>,
  );

  const trigger = screen.getByRole("button", { name: "More actions" });
  expect(trigger.classList.contains("btn-icon")).toBe(true);
});

// The panel is FIXED, so the viewport is all the room there is: a menu placed
// below a trigger near the bottom edge puts its actions where no page scrolling
// reaches them. Stated over the measurements themselves, because jsdom gives
// every element a zero-sized rectangle and the rule is arithmetic.
it("opens the panel toward whichever side of the trigger has room", () => {
  const viewport = 800;
  vi.stubGlobal("innerHeight", viewport);
  // A real DOMRect, not a two-field literal cast into the shape: a box whose
  // `top` was supplied and whose height was not is a box no element has, and
  // `verticalPlacement` is free to read a field the literal never spelled.
  const near = (top: number) => new DOMRect(0, top, 0, 30);

  // Room below: the panel hangs from the trigger.
  const down = verticalPlacement(near(100), 200);
  expect(down.top).toBeGreaterThan(130);
  expect(down.maxHeight).toBeGreaterThan(200);

  // A trigger on the last row of a long page: below is 30px, so the panel
  // opens UPWARD and ends above the trigger rather than off the bottom edge.
  const up = verticalPlacement(near(viewport - 40), 200);
  expect(up.top + 200).toBeLessThanOrEqual(viewport - 40);

  // Taller than either side: it takes the roomier one and is capped to it, so
  // it scrolls inside itself instead of running past an edge.
  const squeezed = verticalPlacement(near(500), 2000);
  expect(squeezed.maxHeight).toBeLessThan(viewport);
  expect(squeezed.maxHeight).toBeGreaterThan(0);
});

// The label is half the control. Every hand-rolled site this atom replaces got
// its accessible name from a <label> wrapping the input, and a reader ticks the
// box by clicking the words — so both are asserted through the label text, not
// through the input node.
it("names a Checkbox by its label, and the label text toggles it", async () => {
  const seen: boolean[] = [];
  render(
    <Checkbox
      label="Include archived records"
      onChange={(event) => seen.push(event.target.checked)}
    />,
  );

  const box = screen.getByRole("checkbox", {
    name: "Include archived records",
  });
  await userEvent.click(screen.getByText("Include archived records"));

  expect(seen).toEqual([true]);
  expect((box as HTMLInputElement).checked).toBe(true);
});

it("keeps an inline Checkbox named when its label is visually hidden", () => {
  render(<Checkbox label="Select this row" labelHidden />);
  expect(
    screen.getByRole("checkbox", { name: "Select this row" }),
  ).toBeDefined();
  expect(
    screen.getByText("Select this row").classList.contains("sr-only"),
  ).toBe(true);
});

// Radios group by `name`, which the atom must forward untouched — drop it and
// every option becomes independently selectable, which looks like working UI
// until two are on at once.
it("keeps Radios sharing a name mutually exclusive", async () => {
  render(
    <>
      <Radio name="side" label="Owner" defaultChecked />
      <Radio name="side" label="Team" />
    </>,
  );

  const owner = screen.getByRole("radio", {
    name: "Owner",
  }) as HTMLInputElement;
  const team = screen.getByRole("radio", { name: "Team" }) as HTMLInputElement;
  expect(owner.checked).toBe(true);

  await userEvent.click(screen.getByText("Team"));

  expect(team.checked).toBe(true);
  expect(owner.checked).toBe(false);
});

// Screens layer their own layout on top of the atom (`.compose-body`,
// `.share-reason`). Dropping either class silently unstyles the control, so the
// merge is asserted rather than assumed.
it("merges a caller's className with the atom's own", () => {
  render(<Textarea aria-label="Body" className="compose-body" />);

  expect([...screen.getByLabelText("Body").classList].sort(stable)).toEqual([
    "compose-body",
    "textarea",
  ]);
});

// The label/control pairing is the whole reason Field exists, and the failure
// it prevents is silent: a mistyped id in either half leaves a control that
// looks labelled and is not. Asserting through getByLabelText proves the
// association rather than the markup.
it("pairs a Field's label with its control, and two Fields never collide", () => {
  render(
    <>
      <Field label="Deal name">
        {(control) => <TextInput {...control} defaultValue="Globex" />}
      </Field>
      <Field label="Stage">
        {(control) => (
          <Select
            {...control}
            options={STAGES}
            value="won"
            onChange={() => {}}
          />
        )}
      </Field>
    </>,
  );

  expect((screen.getByLabelText("Deal name") as HTMLInputElement).value).toBe(
    "Globex",
  );
  // Two instances of the same component must not share an id — the second
  // label would then point at the first control, and typing into one would
  // read as the other.
  expect(screen.getByLabelText("Deal name").id).not.toBe(
    screen.getByLabelText("Stage").id,
  );
});

// A hint has to describe the control without becoming part of its name: read
// as a name, the whole help text is announced on every focus.
it("describes a Field's control by its hint without naming it that", () => {
  render(
    <Field label="Reason" hint="Shown to the contact you are sharing with">
      {(control) => <Textarea {...control} />}
    </Field>,
  );

  const control = screen.getByLabelText("Reason");
  const describedBy = control.getAttribute("aria-describedby");
  expect(describedBy).toBeTruthy();
  expect(document.getElementById(describedBy ?? "")?.textContent).toBe(
    "Shown to the contact you are sharing with",
  );
});

// `required` is one prop, spent in two places — the visible marker and the
// control's own state. The marker is aria-hidden so the requirement is
// announced once, by the control, not twice.
it("marks a required Field once for the eye and once for the control", () => {
  render(
    <Field label="Role" required>
      {(control) => (
        <Select
          {...control}
          options={[{ value: "admin", label: "Admin" }]}
          value="admin"
          onChange={() => {}}
        />
      )}
    </Field>,
  );

  // getByRole resolves the accessible name the way an assistive technology
  // does, so the aria-hidden asterisk is excluded and the name is still "Role".
  // Queried by label TEXT it would read "Role *" — which is the visible string,
  // not the announced one.
  const control = screen.getByRole("combobox", { name: "Role" });
  // aria-required, not `required`: the trigger is a button, and a button carries
  // no constraint validation for the attribute to drive.
  expect(control.getAttribute("aria-required")).toBe("true");
  expect(screen.getByText("*").getAttribute("aria-hidden")).toBe("true");
});

// A segmented option can carry a dot saying something waits behind it. The dot
// is decorative by contract: it draws the eye, and the surface it points at
// states the fact in words. A mark that carried the meaning alone would be
// invisible to a screen reader and to a reader who cannot see the colour.
const TABS = ["overview", "research"] as const;
const TAB_LABELS = { overview: "Overview", research: "Data and tools" };

it("marks only the options told to carry one", () => {
  const { container } = render(
    <SegmentedControl
      options={TABS}
      value="overview"
      onChange={() => undefined}
      labels={TAB_LABELS}
      marks={{ research: true }}
    />,
  );
  const marks = container.querySelectorAll(".segmented-mark");
  expect(marks.length).toBe(1);
  expect(
    screen
      .getByRole("button", { name: "Data and tools" })
      .querySelector(".segmented-mark"),
  ).not.toBeNull();
});

it("hides the mark from the accessibility tree", () => {
  render(
    <SegmentedControl
      options={TABS}
      value="overview"
      onChange={() => undefined}
      labels={TAB_LABELS}
      marks={{ research: true }}
    />,
  );
  // The attribute itself, not the accessible name it protects: the mark is an
  // empty span, so a name assertion passes whether or not it is hidden and
  // proves nothing about the contract this test is named for.
  const mark = screen
    .getByRole("button", { name: "Data and tools" })
    .querySelector(".segmented-mark");
  expect(mark?.getAttribute("aria-hidden")).toBe("true");
  expect(screen.getByRole("button", { name: "Data and tools" })).toBeDefined();
});

it("draws no mark when no option carries one", () => {
  const { container } = render(
    <SegmentedControl
      options={TABS}
      value="overview"
      onChange={() => undefined}
      labels={TAB_LABELS}
    />,
  );
  expect(container.querySelectorAll(".segmented-mark").length).toBe(0);
});

// A refused option stays in view and points at the one sentence saying why.
it("refuses only the options told to, each described by the shared reason", () => {
  render(
    <>
      <SegmentedControl
        options={TABS}
        value="overview"
        onChange={() => undefined}
        labels={TAB_LABELS}
        refused={{ research: true }}
        reasonId="why"
      />
      <p id="why">Not yet</p>
    </>,
  );
  const refused = screen.getByRole("button", { name: "Data and tools" });
  const open = screen.getByRole("button", { name: "Overview" });
  expect(refused).toHaveProperty("disabled", true);
  expect(refused.getAttribute("aria-describedby")).toBe("why");
  expect(refused.hasAttribute("data-refused")).toBe(true);
  expect(open).toHaveProperty("disabled", false);
  expect(open.hasAttribute("aria-describedby")).toBe(false);
  expect(open.hasAttribute("data-refused")).toBe(false);
});

// A busy strip waits as a whole: only the options told to are refused.
it("keeps the refusal to the refused options on a busy strip", () => {
  render(
    <SegmentedControl
      options={TABS}
      value="overview"
      onChange={() => undefined}
      labels={TAB_LABELS}
      busy="overview"
      refused={{ research: true }}
      reasonId="why"
    />,
  );
  const waiting = screen.getByRole("button", { name: "Overview" });
  const refused = screen.getByRole("button", { name: "Data and tools" });
  expect(waiting.hasAttribute("data-refused")).toBe(false);
  expect(waiting.hasAttribute("aria-describedby")).toBe(false);
  expect(refused.hasAttribute("data-refused")).toBe(true);
  expect(refused.getAttribute("aria-describedby")).toBe("why");
});

// The mark lets a wrapped strip's segments fill each row; a strip on one row
// keeps its segments at their own widths.
it.each([
  [30, true],
  [0, false],
])(
  "marks the strip as wrapped when its last option sits %ipx lower",
  (lastTop, wrapped) => {
    const tops = vi
      .spyOn(HTMLElement.prototype, "offsetTop", "get")
      .mockImplementation(function (this: HTMLElement) {
        return this.textContent === "Data and tools" ? lastTop : 0;
      });
    try {
      const { container } = render(
        <SegmentedControl
          options={TABS}
          value="overview"
          onChange={() => undefined}
          labels={TAB_LABELS}
        />,
      );
      expect(
        container.querySelector(".segmented")?.hasAttribute("data-wrapped"),
      ).toBe(wrapped);
    } finally {
      tops.mockRestore();
    }
  },
);

// `delayMs` is for a surface that re-reads as a reader types. Without it a
// placeholder flashes on every keystroke, reporting work that was already done
// — and it flashes in the accessibility tree too, which is why the spoken line
// is held back with the bars rather than announced early.
//
// Fake timers throughout: a real 300ms wait in a unit test is a test whose
// verdict depends on how busy the machine is.
it("holds a delayed pending body back until the wait is real", async () => {
  vi.useFakeTimers();
  try {
    const { container } = render(
      <PendingBody label="Searching…" lines={1} delayMs={300} />,
    );
    expect(container.querySelector(".pending")).toBeNull();
    expect(screen.queryByText("Searching…")).toBeNull();

    await act(async () => {
      vi.advanceTimersByTime(299);
    });
    expect(container.querySelector(".pending")).toBeNull();

    await act(async () => {
      vi.advanceTimersByTime(1);
    });
    expect(container.querySelector(".pending")).not.toBeNull();
    expect(screen.getByText("Searching…")).toBeTruthy();
  } finally {
    vi.useRealTimers();
  }
});

// Unset, the pending state is immediate — right for a surface a reader opened
// rather than one they are typing into. The default must not become "delayed by
// zero", which renders a frame late and makes every existing caller flicker.
it("shows an undelayed pending body on the first render", () => {
  const { container } = render(<PendingBody label="Loading…" lines={2} />);
  expect(container.querySelector(".pending")).not.toBeNull();
  expect(container.querySelectorAll(".pending-line").length).toBe(2);
});

it("sets a labelled bar in a line of text, busy, with its label spoken", () => {
  const { container } = render(
    <Skeleton inline width="3em" height={10} label="Loading" />,
  );
  const busy = container.querySelector("span[aria-busy='true']");
  expect(busy?.querySelector("span.skeleton")).not.toBeNull();
  expect(screen.getByText("Loading").classList.contains("sr-only")).toBe(true);
  expect(container.querySelector("div")).toBeNull();
});

it("draws a bar with no label as the bar alone", () => {
  const { container } = render(<Skeleton width={40} />);
  expect(container.innerHTML).toBe(
    '<div class="skeleton" style="width: 40px; height: 14px;"></div>',
  );
});

// A caller that drops the delay wants the pending state now. The effect used to
// return early on `undefined` without releasing `waited`, so a body that had
// been delayed stayed hidden for the rest of its life — no timer left to fire
// and nothing else to set it.
it("shows a delayed pending body at once when the delay is dropped", async () => {
  vi.useFakeTimers();
  try {
    const { container, rerender } = render(
      <PendingBody label="Searching…" lines={1} delayMs={300} />,
    );
    expect(container.querySelector(".pending")).toBeNull();

    await act(async () => {
      rerender(<PendingBody label="Searching…" lines={1} />);
    });
    expect(container.querySelector(".pending")).not.toBeNull();
  } finally {
    vi.useRealTimers();
  }
});

// The clock is per mount and per delay, not per read: a pending body that stays
// mounted while one query replaces another keeps the time it has already
// served. Re-arming there is what makes a bar blink out on every keystroke of a
// slow search, which is the flicker the delay exists to prevent.
it("keeps a delayed pending body up while it stays mounted", async () => {
  vi.useFakeTimers();
  try {
    const { container, rerender } = render(
      <PendingBody label="Searching…" lines={1} delayMs={300} />,
    );
    await act(async () => {
      vi.advanceTimersByTime(300);
    });
    expect(container.querySelector(".pending")).not.toBeNull();

    // A new read under the same bar — same delay, same mount. The label moves
    // with it, and that is asserted rather than assumed: a body that ignored
    // the rerender would keep the bar up too, and this case would pass while
    // proving nothing about it.
    await act(async () => {
      rerender(
        <PendingBody label="Still searching…" lines={1} delayMs={300} />,
      );
    });
    expect(container.querySelector(".pending")).not.toBeNull();
    expect(screen.getByText("Still searching…")).toBeTruthy();
    expect(screen.queryByText("Searching…")).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});

// A reading whose door leads somewhere: the whole tile takes the press, and the
// receipt chip on the label line keeps its own.
function Reading({ onOpen }: Readonly<{ onOpen: () => void }>) {
  return (
    <StatCard
      label="The contacts"
      value="1 of 3 engaged"
      detail="a champion is named"
      onOpen={onOpen}
      basis={<p>Carol Wagner replied twice this month.</p>}
    />
  );
}

it("opens the tab from the door's own words", async () => {
  const user = userEvent.setup();
  const onOpen = vi.fn();
  render(<Reading onOpen={onOpen} />);

  // The word is the COMPONENT's — every door in the product says the same
  // thing, so a caller has no string to spell a second way — and the arrow
  // beside it is a glyph, hidden from a reader who is being read to. The
  // reading's name is the DESCRIPTION, so a label that itself begins with
  // "Open" is not announced twice.
  const door = screen.getByRole("button", {
    name: "Open",
    description: "The contacts",
  });
  const arrow = door.querySelector(".stat-card-arrow");
  expect(door.textContent).toBe(`Open${"\u2192"}`);
  expect(arrow?.textContent).toBe("\u2192");
  expect(arrow?.getAttribute("aria-hidden")).toBe("true");

  await user.click(door);

  expect(onOpen).toHaveBeenCalledTimes(1);
});

// Five readings on one page are five doors reading "Open", and a screen reader
// announcing the list gives back five identical rows. What tells them apart is
// the description, taken from the name already ON the card — including when the
// label starts with the door's own word, which as a name read "Open Open deals".
it("describes each door by the reading it belongs to", () => {
  render(
    <>
      <StatCard label="Open deals" value="4" onOpen={() => {}} />
      <StatCard label="The money" value="€185,000" onOpen={() => {}} />
    </>,
  );

  expect(screen.getAllByRole("button", { name: "Open" })).toHaveLength(2);
  // Asked by description: each door is reachable by the reading it belongs to,
  // and neither answers to the other's.
  expect(
    screen.getByRole("button", { name: "Open", description: "Open deals" }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: "Open", description: "The money" }),
  ).toBeTruthy();
});

// The one press the stretched target must not swallow. A reader asking what a
// figure rests on has not asked to leave the page, and a chip that answered
// with a navigation would make the receipt unusable on exactly the readings
// that carry one.
it("answers the receipt chip with the working, never with the door", async () => {
  const user = userEvent.setup();
  const onOpen = vi.fn();
  render(<Reading onOpen={onOpen} />);

  await user.click(screen.getByRole("button", { name: "Evidence" }));

  expect(
    screen.getByText("Carol Wagner replied twice this month."),
  ).toBeTruthy();
  expect(onOpen).not.toHaveBeenCalled();
});

// The rest of the door's contract is HIT TESTING, and jsdom lays nothing out:
// a click is dispatched at the element the case names, so no overlay can
// intercept one and a rendered assertion could not tell a stretched target from
// a foot-only door. Read from the sheet instead, the way statstrip.test.tsx
// reads its own. What a real pointer answers is checked by hand on the Brief's
// readings row.
const here = dirname(fileURLToPath(import.meta.url));

// Resolve the rule first and fail on its absence: a selector that no longer
// exists would otherwise hand every assertion below an empty body to not-match.
function declarations(css: string, selector: string): string {
  const at = css.indexOf(`${selector} {`);
  if (at < 0) {
    throw new Error(`atoms.css declares no rule for ${selector}`);
  }
  return css.slice(at, css.indexOf("}", at));
}

it("keeps a badge in a form stack as wide as its words", () => {
  const css = readFileSync(join(here, "atoms.css"), "utf8");
  expect(declarations(css, ".form-stack > .badge")).toMatch(
    /align-self:\s*flex-start/,
  );
});

it("stretches the door over the card and rings the card it opens", () => {
  const css = readFileSync(join(here, "atoms.css"), "utf8");

  // The card is the overlay's containing block. Without it the door stretches
  // over the nearest positioned ancestor instead, which is the page.
  expect(declarations(css, ".stat-card")).toMatch(/position:\s*relative/);
  // Every edge of the card, so no part of the tile misses the pointer.
  expect(declarations(css, ".stat-card-open::after")).toMatch(/inset:\s*0/);
  // Above that overlay, or the receipt is a control nothing can reach.
  expect(
    declarations(css, ".popover-trigger.stat-card-basis:not(.btn)"),
  ).toMatch(/z-index:\s*1/);
  // The ring belongs to the card, because the card is what the press opens.
  expect(
    declarations(css, ".stat-card:has(.stat-card-open:focus-visible)"),
  ).toMatch(/outline:\s*var\(--focus-ring\)/);
  // And the words draw no second ring beside it — only the transparent one that
  // keeps the platform's own outline off them and still leaves forced-colors
  // mode something to repaint on the element that holds focus.
  const door = declarations(css, ".stat-card-open:focus-visible");
  expect(door).toMatch(/outline:\s*var\(--focus-ring-forced\)/);
  expect(door).not.toMatch(/outline:\s*var\(--focus-ring\)/);
});

it("sizes a textarea to its text, three lines to fifteen", () => {
  const css = readFileSync(join(here, "atoms.css"), "utf8");
  const sized =
    css.split("@supports (field-sizing: content) {")[1]?.split("}")[0] ?? "";

  expect(declarations(css, ".textarea")).toMatch(
    /max-block-size:\s*calc\(15lh/,
  );
  expect(sized).toContain(".textarea {");
  expect(sized).toMatch(/field-sizing:\s*content/);
  expect(sized).toMatch(/min-block-size:\s*calc\(3lh/);
  expect(sized).toMatch(/resize:\s*none/);
  // The fallback first: a later base rule would win over the sized one.
  expect(css.indexOf(".textarea {")).toBeLessThan(
    css.indexOf("@supports (field-sizing: content) {"),
  );
});

it("names a card by its visible heading, so a renamed heading renames the card", () => {
  render(
    <Card ariaLabelledBy="moved-title">
      <Heading size="medium" id="moved-title">
        What you moved forward
      </Heading>
    </Card>,
  );
  expect(
    screen.getByRole("region", { name: "What you moved forward" }),
  ).toBeTruthy();
});
