/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { declaredValues, rulesOf } from "../../scripts/lib/css-rules";
import { stable } from "../format/collate";
import { steppedClock } from "../testing/steppedclock";
import { Field } from "./atoms";
import type { SelectOption, SelectProps } from "./select";
import { Select } from "./select";
import { pickOption } from "./select-testing";

// The specs for the control that replaced the native <select>. They are grouped
// by the promise each group keeps, because those promises are what the ~30 screen
// call sites and their suites depend on: the trigger is findable as a combobox,
// the popup is a real listbox, the keyboard drives all of it, and nothing commits
// a value the reader did not choose.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const STAGES: readonly SelectOption[] = [
  { value: "qualify", label: "Qualify" },
  { value: "proposal", label: "Proposal" },
  { value: "won", label: "Won" },
];

// A list with a hole in the middle: the disabled entry sits between two enabled
// ones, so a keyboard walk that fails to skip it stops on it rather than landing
// on the next real option.
const WITH_DISABLED: readonly SelectOption[] = [
  { value: "qualify", label: "Qualify" },
  { value: "blocked", label: "Blocked", disabled: true },
  { value: "won", label: "Won" },
];

function renderSelect(props: Partial<SelectProps> = {}) {
  const changes: string[] = [];
  const merged: SelectProps = {
    "aria-label": "Stage",
    options: STAGES,
    value: "",
    onChange: (next: string) => {
      changes.push(next);
    },
    ...props,
  };
  render(<Select {...merged} />);
  return {
    changes,
    trigger: screen.getByRole("combobox", { name: "Stage" }),
  };
}

// What a real <form> would post for this control. FormData reads a form, and the
// trigger is a button that carries no value, so submitting one is the only way to
// ask what the select actually contributes.
function submittedStage(
  props: Partial<SelectProps> = {},
): FormDataEntryValue | null {
  render(
    <form aria-label="Deal">
      <Select
        aria-label="Stage"
        name="stage"
        options={STAGES}
        value="won"
        onChange={() => {}}
        {...props}
      />
    </form>,
  );
  return new FormData(
    screen.getByRole<HTMLFormElement>("form", { name: "Deal" }),
  ).get("stage");
}

// jsdom lays nothing out, so every box it reports is zeros. A test that needs the
// geometry decisions — flip above, close when gone — states the box the browser
// would have measured.
function rectAt(left: number, top: number, width: number, height: number) {
  return {
    x: left,
    y: top,
    left,
    top,
    width,
    height,
    right: left + width,
    bottom: top + height,
    toJSON: () => ({}),
  } satisfies DOMRect;
}

// A controlled harness for the cases that need the trigger face to follow the
// commit — the component is controlled, so a test that never feeds the value back
// can only ever prove the callback fired.
function ControlledSelect({ start = "" }: Readonly<{ start?: string }>) {
  const [value, setValue] = useState(start);
  return (
    <Select
      aria-label="Stage"
      options={STAGES}
      value={value}
      onChange={setValue}
      placeholder="Pick a stage"
    />
  );
}

describe("the trigger", () => {
  it("is a combobox naming the selected option, and shows the placeholder when nothing is selected", () => {
    const { trigger } = renderSelect({ placeholder: "Pick a stage" });

    expect(trigger.tagName).toBe("BUTTON");
    expect(trigger.getAttribute("type")).toBe("button");
    expect(trigger.getAttribute("aria-haspopup")).toBe("listbox");
    expect(trigger.getAttribute("aria-expanded")).toBe("false");
    expect(trigger.textContent).toContain("Pick a stage");

    cleanup();
    renderSelect({ value: "won" });
    expect(
      screen.getByRole("combobox", { name: "Stage" }).textContent,
    ).toContain("Won");
  });

  // A value the option list no longer offers (a stage removed from the pipeline,
  // a stale query param) must not render as an empty control that looks chosen.
  it("falls back to the placeholder when the value matches no option", () => {
    const { trigger } = renderSelect({
      value: "retired",
      placeholder: "Pick a stage",
    });
    expect(trigger.textContent).toContain("Pick a stage");
  });

  // Both halves of the face can be missing at once: the value matches no option
  // AND the call site holds no placeholder, which is what a stale query param or
  // a roster still in flight looks like. The control has to go on reading as an
  // empty field rather than a bare chevron, so the face keeps a line of its own.
  it("keeps a face when the value matches no option and there is no placeholder", () => {
    const { trigger } = renderSelect({ value: "retired" });
    expect(trigger.textContent).toBe("\u00a0");
  });

  // The Field atom hands its control an id, the required flag and the hint to be
  // described by — every screen spreads that object whole, so all three have to
  // land on the trigger, and the <label> has to name it.
  it("takes the id, required state and description a Field hands it", () => {
    render(
      <Field label="Stage" hint="Only closed stages freeze the rate" required>
        {(control) => (
          <Select
            {...control}
            options={STAGES}
            value="won"
            onChange={() => {}}
          />
        )}
      </Field>,
    );

    const trigger = screen.getByRole("combobox", { name: "Stage" });
    expect(trigger.getAttribute("aria-required")).toBe("true");
    const describedBy = trigger.getAttribute("aria-describedby") ?? "";
    expect(document.getElementById(describedBy)?.textContent).toBe(
      "Only closed stages freeze the rate",
    );
  });

  it("merges a caller's className with its own, and carries aria-invalid through", () => {
    const { trigger } = renderSelect({
      className: "stage-picker",
      "aria-invalid": true,
    });
    expect([...trigger.classList].sort(stable)).toEqual([
      "input",
      "select-control",
      "stage-picker",
    ]);
    expect(trigger.getAttribute("aria-invalid")).toBe("true");
  });

  // A real <form> reads values off form controls, and a button is not one. The
  // hidden input is how a screen that posts a form still submits this choice.
  it("mirrors the value onto a hidden input when a name is given", () => {
    expect(submittedStage()).toBe("won");
  });

  it("renders no hidden input when no name is given", () => {
    renderSelect();
    expect(document.querySelector("input[type=hidden]")).toBeNull();
  });

  // A native disabled <select> is left out of the form's entry list, and the
  // mirror has to say the same thing: a form that posts the value of a control
  // the reader was not allowed to touch is submitting a choice nobody made.
  it("submits nothing from a disabled control", () => {
    expect(submittedStage({ disabled: true })).toBeNull();
  });
});

describe("the button appearance", () => {
  // The face changes and nothing else does: a caller reaching for the button
  // shape must not lose the combobox contract every Select keeps.
  it("wears the button's box instead of the field's, and stays a combobox", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect({
      appearance: "button",
      value: "qualify",
    });
    expect(trigger.classList.contains("btn")).toBe(true);
    expect(trigger.classList.contains("btn-primary")).toBe(true);
    expect(trigger.classList.contains("input")).toBe(false);
    expect(trigger.classList.contains("select-control")).toBe(false);
    expect(trigger.textContent).toContain("Qualify");
    await pickOption(user, trigger, "Won");
    expect(changes).toEqual(["won"]);
  });

  it("is the field box when no appearance is asked for", () => {
    const { trigger } = renderSelect();
    expect(trigger.classList.contains("select-control")).toBe(true);
    expect(trigger.classList.contains("btn")).toBe(false);
  });

  // The busy claim was accepted at the call site and dropped before the
  // trigger, so a write in flight drew as a refusal. It reaches the button now.
  it("carries aria-busy and the test id onto the trigger", () => {
    const { trigger } = renderSelect({
      "aria-busy": true,
      testId: "stage-control",
    });
    expect(trigger.getAttribute("aria-busy")).toBe("true");
    expect(trigger.getAttribute("data-testid")).toBe("stage-control");
  });

  // The button face hands busy to Button's `pending`: refused, but focusable,
  // so the reader who just picked is not dropped to the page body.
  it("stays focusable while busy in the button face", () => {
    const { trigger } = renderSelect({
      appearance: "button",
      "aria-busy": true,
    });
    expect(trigger.getAttribute("aria-busy")).toBe("true");
    expect(trigger.getAttribute("aria-disabled")).toBe("true");
    expect(trigger.hasAttribute("disabled")).toBe(false);
  });

  // Busy refuses the keyboard as it refuses the pointer: a list opened
  // mid-write would offer a pick the write in flight then drops.
  it("opens no list from the keyboard while busy", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect({
      appearance: "button",
      "aria-busy": true,
    });
    trigger.focus();
    await user.keyboard("{Enter}");
    await user.keyboard(" ");
    await user.keyboard("{ArrowDown}");
    expect(screen.queryByRole("listbox")).toBeNull();
  });
});

describe("the compact appearance", () => {
  it("wears the field's box on the button height, and stays a combobox", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect({
      appearance: "compact",
      value: "qualify",
    });
    expect(trigger.classList.contains("select-control")).toBe(true);
    expect(trigger.classList.contains("select-compact")).toBe(true);
    expect(trigger.classList.contains("btn")).toBe(false);
    await pickOption(user, trigger, "Won");
    expect(changes).toEqual(["won"]);
  });

  // `.select-control` sets the field height with one class, so the compact
  // rule wins only by coming after it in the same sheet.
  it("takes --controlHeight in the sheet that holds the field height, after it", () => {
    const rules = rulesOf([join(__dirname, "atoms.css")]);
    const field = rules.findIndex(
      (rule) => rule.selector === ".select-control",
    );
    const compact = rules.findIndex(
      (rule) => rule.selector === ".select-compact",
    );
    expect(field).toBeGreaterThanOrEqual(0);
    expect(compact).toBeGreaterThan(field);
    expect(
      declaredValues(rules[compact]?.body ?? "", "min-block-size"),
    ).toEqual(["var(--controlHeight)"]);
  });
});

describe("the popup", () => {
  it("is not in the document at all while closed", () => {
    renderSelect();
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(screen.queryAllByRole("option")).toEqual([]);
  });

  it("opens as a listbox the trigger controls, marking the selected option", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect({ value: "proposal" });

    await user.click(trigger);

    const listbox = screen.getByRole("listbox");
    expect(trigger.getAttribute("aria-expanded")).toBe("true");
    expect(trigger.getAttribute("aria-controls")).toBe(listbox.id);
    expect(screen.getAllByRole("option").map((o) => o.textContent)).toEqual([
      "Qualify",
      "Proposal",
      "Won",
    ]);
    expect(
      screen
        .getByRole("option", { name: "Proposal" })
        .getAttribute("aria-selected"),
    ).toBe("true");
    expect(
      screen.getByRole("option", { name: "Won" }).getAttribute("aria-selected"),
    ).toBe("false");
  });

  // aria-controls may only point at an element that is in the document; a
  // dangling reference is an axe violation and a screen reader cannot follow it.
  it("advertises no aria-controls while there is no listbox to control", () => {
    const { trigger } = renderSelect();
    expect(trigger.hasAttribute("aria-controls")).toBe(false);
  });

  it("is portalled out of its own subtree so an ancestor scroller cannot clip it", async () => {
    const user = userEvent.setup();
    render(
      <div className="scroll" style={{ overflowY: "auto", height: "40px" }}>
        <Select
          aria-label="Stage"
          options={STAGES}
          value=""
          onChange={() => {}}
        />
      </div>,
    );

    await user.click(screen.getByRole("combobox", { name: "Stage" }));

    const listbox = screen.getByRole("listbox");
    expect(listbox.closest(".scroll")).toBeNull();
    expect(listbox.parentElement).toBe(document.body);
    // The geometry arrives as inline coordinates measured against the viewport
    // (`.select-popup` declares `position: fixed`, which jsdom applies no
    // stylesheet to assert) — an absolutely positioned popup would instead be
    // laid out against `.scroll` and scroll away from its own trigger.
    expect(listbox.className).toBe("select-popup");
    expect(listbox.style.top).not.toBe("");
    expect(listbox.style.left).not.toBe("");
    expect(listbox.style.maxHeight).not.toBe("");
  });

  it("closes when the trigger scrolls out of view", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    await user.click(trigger);
    expect(screen.getByRole("listbox")).toBeTruthy();

    // A toolbar scrolled past the top of the window reports exactly this box.
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(0, -80, 200, 34),
    );
    act(() => {
      globalThis.dispatchEvent(new Event("scroll"));
    });

    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("flips above the trigger when there is no room below it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    // A trigger near the bottom of the window: measured room below is a few
    // pixels, so the popup has to open upwards to be readable at all.
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, globalThis.innerHeight - 40, 200, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box?.dataset.above).toBe("true");
    expect(box?.style.bottom).not.toBe("");
    expect(box?.style.top).toBe("");
    // The trigger's width is the list's least width; select.css widens it to
    // the menu floor only under a narrower trigger.
    expect(box?.style.minWidth).toBe("200px");
    expect(box?.style.width).toBe("");
  });

  // A trigger inside the viewport's margin keeps its list under it: a list
  // nudged inward would part from its trigger's edges.
  it("starts the list at the trigger's left edge, even beside the viewport's edge", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    const left = globalThis.innerWidth - 200 - 2;
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(left, 40, 200, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box.style.left).toBe(`${left}px`);
    expect(box.style.minWidth).toBe("200px");
  });

  // A trigger cut by the viewport's left edge, as in a table scrolled sideways.
  // The list gives way to the viewport rather than hang off it.
  it("keeps the list inside the viewport for a trigger partly outside it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(-60, 40, 200, 34),
    );

    await user.click(trigger);

    expect(screen.getByRole("listbox").style.left).toBe("0px");
  });

  describe("under a trigger narrower than the menu floor", () => {
    // The floor as tokens.css declares it, which the suite does not load.
    const floor = document.createElement("style");
    floor.textContent = ":root { --menuMinInlineSize: 250px; }";
    beforeEach(() => {
      document.head.append(floor);
    });
    afterEach(() => {
      floor.remove();
    });

    it("grows leftward from the trigger's right edge when the room to the right runs out", async () => {
      const user = userEvent.setup();
      const { trigger } = renderSelect();
      const right = 20;
      const left = globalThis.innerWidth - right - 80;
      vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
        rectAt(left, 40, 80, 34),
      );

      await user.click(trigger);

      const box = screen.getByRole("listbox");
      expect(box.style.left).toBe("");
      expect(box.style.right).toBe(`${right}px`);
      expect(box.style.getPropertyValue("--popupRoom")).toBe(
        `${globalThis.innerWidth - right - 8}px`,
      );
    });

    it("keeps the trigger's left edge where the floor fits to the right", async () => {
      const user = userEvent.setup();
      const { trigger } = renderSelect();
      vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
        rectAt(40, 40, 80, 34),
      );

      await user.click(trigger);

      const box = screen.getByRole("listbox");
      expect(box.style.left).toBe("40px");
      expect(box.style.right).toBe("");
    });
  });

  // The room a list may widen into past a narrow trigger, from its left edge
  // to the viewport's margin. A control at a header's trailing end stays on screen.
  it("hands the stylesheet the room left beside the popup", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    // Near the trailing edge, which is where the room actually runs out.
    const width = 120;
    const left = globalThis.innerWidth - width - 8;
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(left, 40, width, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    // The popup opens at the trigger, so the room is the trigger's own width
    // plus nothing: everything past it is off the screen.
    expect(box?.style.getPropertyValue("--popupRoom")).toBe(`${width}px`);
  });

  // And the same measurement is generous where there IS room, so the property
  // is a reading of the page rather than a constant that happens to fit one
  // case. A control at the leading edge may grow across the whole viewport.
  it("leaves the room open for a popup with the page in front of it", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    vi.spyOn(trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(8, 40, 120, 34),
    );

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box?.style.getPropertyValue("--popupRoom")).toBe(
      `${globalThis.innerWidth - 16}px`,
    );
  });

  // A viewport with less than the 96px flip threshold on EITHER side of the
  // trigger — a short window, or any window at 200% zoom, which is measured in
  // CSS pixels. Flipping cannot buy room that is not there, so the popup takes
  // the room it has and scrolls inside it; a floor here would hang the last
  // options off the screen where nothing can reach them.
  it("never claims more height than the side it opened into has", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("innerHeight", 140);

    const near = renderSelect();
    vi.spyOn(near.trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, 50, 200, 34),
    );
    await user.click(near.trigger);

    // Down, because 44px below beats 38px above — and clamped to that 44: the
    // trigger's bottom (84) plus the 4px gap plus 44 lands on the 8px margin.
    const below = screen.getByRole("listbox");
    expect(below?.dataset.above).toBeUndefined();
    expect(below?.style.top).toBe("88px");
    expect(below?.style.maxHeight).toBe("44px");

    cleanup();
    const low = renderSelect();
    vi.spyOn(low.trigger, "getBoundingClientRect").mockReturnValue(
      rectAt(40, 90, 200, 34),
    );
    await user.click(low.trigger);

    // Flipped, with 4px below and 78px above, and clamped to that 78 — a popup
    // anchored 54px off the bottom and taller than 78 starts above the window.
    const above = screen.getByRole("listbox");
    expect(above?.dataset.above).toBe("true");
    expect(above?.style.bottom).toBe("54px");
    expect(above?.style.maxHeight).toBe("78px");
  });

  it("re-anchors on a page scroll, but not when its own list is scrolled", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    const box = vi
      .spyOn(trigger, "getBoundingClientRect")
      .mockReturnValue(rectAt(40, 100, 200, 34));

    await user.click(trigger);
    const listbox = screen.getByRole("listbox");
    expect(listbox.style.top).toBe("138px");

    // The trigger has moved, but this scroll came from the popup's own scroller:
    // the reader is working down a long option list, and re-anchoring on every
    // wheel tick moves the list out from under them.
    box.mockReturnValue(rectAt(40, 200, 200, 34));
    act(() => {
      listbox.dispatchEvent(new Event("scroll"));
    });
    expect(listbox.style.top).toBe("138px");

    // The same moved trigger, reported by a scroll of the page: that one counts.
    act(() => {
      globalThis.dispatchEvent(new Event("scroll"));
    });
    expect(listbox.style.top).toBe("238px");
  });
});

describe("a pick whose write is out", () => {
  it.each(["field", "compact"] as const)(
    "turns the busy mark on the %s face and still opens",
    async (appearance) => {
      const user = userEvent.setup();
      const { trigger } = renderSelect({ appearance, "aria-busy": true });

      expect(trigger.querySelector(".busy-mark")).not.toBeNull();
      await user.click(trigger);
      expect(screen.getByRole("listbox")).toBeTruthy();
    },
  );

  it("leaves the mark to the control that started the write when disabled", () => {
    const { trigger } = renderSelect({ "aria-busy": true, disabled: true });

    expect(trigger.querySelector(".busy-mark")).toBeNull();
  });
});

describe("committing a choice", () => {
  it("reports the chosen VALUE, not an event, and closes back onto the trigger", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect();

    await pickOption(user, trigger, "Won");

    expect(changes).toEqual(["won"]);
    expect(screen.queryByRole("listbox")).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it("shows the commit on the trigger face once the caller feeds the value back", async () => {
    const user = userEvent.setup();
    render(<ControlledSelect />);
    const trigger = screen.getByRole("combobox", { name: "Stage" });
    expect(trigger.textContent).toContain("Pick a stage");

    await pickOption(user, trigger, "Proposal");

    expect(trigger.textContent).toContain("Proposal");
  });

  // Closing on the trigger is a dismissal like Escape and like a press
  // outside, so the caller hears about it the same way. A caller that shows an
  // editing view around this control (InlineChoice) has no other signal to
  // leave that view by, and would sit in it with no list underneath.
  it("toggles shut on a second click of the trigger, committing nothing and reporting the dismissal", async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    const { trigger, changes } = renderSelect({ onCancel });

    await user.click(trigger);
    await user.click(trigger);

    expect(screen.queryByRole("listbox")).toBeNull();
    expect(changes).toEqual([]);
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it("closes on a pointer press outside, committing nothing", async () => {
    const user = userEvent.setup();
    render(
      <>
        <ControlledSelect />
        <button type="button">Elsewhere</button>
      </>,
    );
    const trigger = screen.getByRole("combobox", { name: "Stage" });
    await user.click(trigger);

    await user.click(screen.getByRole("button", { name: "Elsewhere" }));

    expect(screen.queryByRole("listbox")).toBeNull();
    expect(trigger.textContent).toContain("Pick a stage");
  });
});

// WCAG 2.2 AA 3.1.2 (Language of Parts). A language picker is the case the
// criterion is about: the names are proper nouns and stay untranslated, so every
// option is deliberately in a different language from the document around it.
// Without `lang` a screen reader reads "Tiếng Việt" with the phonemes of
// whatever locale the page is currently in.
const LANGUAGES: readonly SelectOption[] = [
  { value: "en", label: "English", lang: "en" },
  { value: "vi", label: "Tiếng Việt", lang: "vi" },
  // No `lang`: this one IS in the document's language, so declaring anything
  // would be a claim the option does not make.
  { value: "auto", label: "Match my browser" },
];

function renderLanguageSelect(value: string) {
  render(
    <Select
      aria-label="Language"
      options={LANGUAGES}
      value={value}
      onChange={() => {}}
    />,
  );
  return screen.getByRole("combobox", { name: "Language" });
}

function labelOf(optionName: string): HTMLElement {
  const label = screen
    .getByRole("option", { name: optionName })
    .querySelector<HTMLElement>(".select-option-label");
  if (!label) {
    throw new Error(`option "${optionName}" rendered no label element`);
  }
  return label;
}

describe("an option written in a language of its own", () => {
  it("declares that language on the option, and claims nothing for an option that carries none", async () => {
    const user = userEvent.setup();
    const trigger = renderLanguageSelect("en");

    await user.click(trigger);

    expect(labelOf("Tiếng Việt").getAttribute("lang")).toBe("vi");
    expect(labelOf("English").getAttribute("lang")).toBe("en");
    expect(labelOf("Match my browser").hasAttribute("lang")).toBe(false);
  });

  // The trigger face is the same passage as the option that produced it, and it
  // is the one a reader hears every time the control is announced — a `lang` that
  // stopped at the popup would fix only the moment the list is open.
  it("carries the same declaration onto the trigger face", () => {
    const trigger = renderLanguageSelect("vi");

    const face = trigger.querySelector<HTMLElement>(".select-face");

    expect(face?.textContent).toBe("Tiếng Việt");
    expect(face?.getAttribute("lang")).toBe("vi");
  });

  it("claims no language on a face showing a placeholder or an option that declares none", () => {
    const trigger = renderLanguageSelect("auto");

    expect(trigger.querySelector(".select-face")?.hasAttribute("lang")).toBe(
      false,
    );
  });
});

describe("the keyboard", () => {
  it("opens on Enter, Space, ArrowDown and ArrowUp", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();

    for (const key of ["{Enter}", " ", "{ArrowDown}", "{ArrowUp}"]) {
      trigger.focus();
      await user.keyboard(key);
      expect(screen.getByRole("listbox")).toBeTruthy();
      await user.keyboard("{Escape}");
      expect(screen.queryByRole("listbox")).toBeNull();
    }
  });

  // The active option is tracked by aria-activedescendant, and DOM focus stays
  // on the trigger: moving focus per option would take the reader out of the
  // combobox and break the typeahead they are in the middle of.
  it("moves the active option without moving focus off the trigger", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();

    trigger.focus();
    await user.keyboard("{ArrowDown}");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Qualify" }).id,
    );

    await user.keyboard("{ArrowDown}");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Proposal" }).id,
    );
    expect(document.activeElement).toBe(trigger);

    await user.keyboard("{ArrowUp}");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Qualify" }).id,
    );
  });

  it("jumps to the ends with Home and End", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect();

    trigger.focus();
    await user.keyboard("{ArrowDown}{End}");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Won" }).id,
    );

    await user.keyboard("{Home}");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Qualify" }).id,
    );
  });

  it("opens on the selected option rather than the top of the list", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect({ value: "won" });

    trigger.focus();
    await user.keyboard("{Enter}");

    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Won" }).id,
    );
  });

  it("commits the active option on Enter and on Space", async () => {
    const user = userEvent.setup();
    const first = renderSelect();
    first.trigger.focus();
    await user.keyboard("{ArrowDown}{ArrowDown}{Enter}");
    expect(first.changes).toEqual(["proposal"]);

    cleanup();
    const second = renderSelect();
    second.trigger.focus();
    await user.keyboard("{ArrowDown} ");
    expect(second.changes).toEqual(["qualify"]);
  });

  it("finds an option by typing its label", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect();

    trigger.focus();
    await user.keyboard("{ArrowDown}");
    // "pr" rather than "p": one character would match Proposal here anyway, and
    // the buffer is the behaviour worth pinning.
    await user.keyboard("pr");
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Proposal" }).id,
    );

    await user.keyboard("{Enter}");
    expect(changes).toEqual(["proposal"]);
  });

  it("closes on Escape without committing, and hands focus back", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect();

    trigger.focus();
    await user.keyboard("{ArrowDown}{ArrowDown}{Escape}");

    expect(screen.queryByRole("listbox")).toBeNull();
    expect(changes).toEqual([]);
    expect(document.activeElement).toBe(trigger);
  });

  it("keeps a press it claimed away from whatever is listening around it", async () => {
    // A dropdown is nearly always inside something that watches the document for
    // the same keys: `Modal` closes on Escape, a form submits on Enter. A press
    // meant for the open list must end at the list — otherwise abandoning a
    // dropdown takes the whole dialog with it, and choosing an option submits the
    // form around it. Both are the same defect, so both are pinned here.
    const user = userEvent.setup();
    const heard: string[] = [];
    const listen = (event: KeyboardEvent) => heard.push(event.key);
    document.addEventListener("keydown", listen);
    try {
      const { trigger } = renderSelect();
      trigger.focus();
      await user.keyboard("{ArrowDown}");
      await user.keyboard("{Enter}");
      expect(heard).toEqual([]);

      await user.keyboard("{ArrowDown}{Escape}");
      expect(heard).toEqual([]);
      // The press still did its own job — this is not a swallowed keystroke.
      expect(screen.queryByRole("listbox")).toBeNull();

      // And a press the control does NOT claim carries on as normal, or a
      // surrounding shortcut would be dead while the control merely has focus.
      await user.keyboard("{PageDown}");
      expect(heard).toEqual(["PageDown"]);
    } finally {
      document.removeEventListener("keydown", listen);
    }
  });

  it("closes on Tab without committing, and lets focus carry on", async () => {
    const user = userEvent.setup();
    const changes: string[] = [];
    render(
      <>
        <Select
          aria-label="Stage"
          options={STAGES}
          value=""
          onChange={(next) => changes.push(next)}
        />
        <button type="button">Next field</button>
      </>,
    );
    const trigger = screen.getByRole("combobox", { name: "Stage" });

    trigger.focus();
    await user.keyboard("{ArrowDown}{ArrowDown}");
    await user.tab();

    expect(screen.queryByRole("listbox")).toBeNull();
    expect(changes).toEqual([]);
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Next field" }),
    );
  });

  it("keeps the closed control to one tab stop", async () => {
    const user = userEvent.setup();
    render(
      <>
        <ControlledSelect />
        <button type="button">Next field</button>
      </>,
    );

    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("combobox", { name: "Stage" }),
    );
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Next field" }),
    );
  });
});

describe("disabled states", () => {
  it("does not open a disabled control", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect({ disabled: true });

    await user.click(trigger);
    trigger.focus();
    await user.keyboard("{Enter}");

    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("skips a disabled option on the keyboard and never commits it", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect({ options: WITH_DISABLED });

    trigger.focus();
    await user.keyboard("{ArrowDown}{ArrowDown}");

    // Second stop is Won, not Blocked — the hole in the middle is stepped over.
    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Won" }).id,
    );
    await user.keyboard("{Enter}");
    expect(changes).toEqual(["won"]);
  });

  it("lists a disabled option, marked, but does not commit it on a click", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect({ options: WITH_DISABLED });

    await user.click(trigger);
    const blocked = screen.getByRole("option", { name: "Blocked" });
    expect(blocked.getAttribute("aria-disabled")).toBe("true");

    await user.click(blocked);

    expect(changes).toEqual([]);
    // Still open: nothing was chosen, so the reader has not finished.
    expect(screen.getByRole("listbox")).toBeTruthy();
  });

  it("does not typeahead onto a disabled option", async () => {
    const user = userEvent.setup();
    const { trigger } = renderSelect({ options: WITH_DISABLED });

    trigger.focus();
    await user.keyboard("{ArrowDown}");
    await user.keyboard("bl");

    expect(trigger.getAttribute("aria-activedescendant")).toBe(
      screen.getByRole("option", { name: "Qualify" }).id,
    );
  });
});

describe("reduced motion", () => {
  // jsdom's own matchMedia always answers false, so the reduced arm needs it
  // stubbed to answer true, listener included.
  function stubReducedMotion(reduce: boolean) {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: reduce && query.includes("prefers-reduced-motion"),
      media: query,
      onchange: null,
      addEventListener: () => undefined,
      removeEventListener: () => undefined,
      addListener: () => undefined,
      removeListener: () => undefined,
      dispatchEvent: () => false,
    }));
  }

  it("opens the popup with no animation for a reader who asked for less motion", async () => {
    stubReducedMotion(true);
    const user = userEvent.setup();
    const { trigger } = renderSelect();

    await user.click(trigger);

    const box = screen.getByRole("listbox");
    expect(box?.dataset.motion).toBe("none");
    // The end state, not nothing: the list is there to be read.
    expect(screen.getAllByRole("option")).toHaveLength(3);
  });

  it("animates it in otherwise", async () => {
    stubReducedMotion(false);
    const user = userEvent.setup();
    const { trigger } = renderSelect();

    await user.click(trigger);

    expect(screen.getByRole("listbox").dataset.motion).toBe("in");
  });

  // The chevron's turn is resolved the same way as the popup's entry, in the
  // component rather than a second media query, so both halves of the preference
  // are readable here. Under reduced motion the turn still HAPPENS — it is the
  // control's state, and only the tween goes.
  it("drops the chevron's tween without dropping the turn", async () => {
    stubReducedMotion(true);
    const user = userEvent.setup();
    const { trigger } = renderSelect();
    expect(trigger.dataset.motion).toBe("none");

    await user.click(trigger);
    expect(trigger.getAttribute("aria-expanded")).toBe("true");

    cleanup();
    stubReducedMotion(false);
    expect(renderSelect().trigger.dataset.motion).toBe("in");
  });
});

describe("pickOption", () => {
  it("is the one way a suite drives this control, and it fails loudly on a label that is not offered", async () => {
    const user = userEvent.setup();
    const { trigger, changes } = renderSelect();

    await expect(pickOption(user, trigger, "Renewal")).rejects.toThrow();
    expect(changes).toEqual([]);
  });

  // It clicks the trigger first, so it takes a CLOSED control and one call is one
  // attempt. Handed an open one it toggles the list shut and then has nothing to
  // pick from — which it says out loud, because a helper that returned quietly
  // here would leave a suite asserting an untouched form and passing.
  it("refuses an already-open control rather than closing it and going quiet", async () => {
    const user = steppedClock();
    const { trigger, changes } = renderSelect();

    await user.click(trigger);
    await expect(pickOption(user, trigger, "Won")).rejects.toThrow();
    expect(changes).toEqual([]);
  });
});

describe("a face shorter than the label", () => {
  it("shows the picked option's face words and keeps its label in the list", async () => {
    const user = userEvent.setup();
    render(
      <Select
        aria-label="Rows per page"
        value="25"
        onChange={() => undefined}
        options={[
          { value: "25", label: "25 per page", faceLabel: "25" },
          { value: "50", label: "50 per page", faceLabel: "50" },
        ]}
      />,
    );
    const trigger = screen.getByRole("combobox", { name: "Rows per page" });
    expect(trigger.textContent).toBe("25");
    await user.click(trigger);
    expect(screen.getByRole("option", { name: "25 per page" })).toBeTruthy();
  });
});
