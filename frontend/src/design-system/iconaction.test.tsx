// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { armHoverIntent } from "./hoverintent-testing";
import { IconAction } from "./iconaction";

// A glyph verb's second sentence.
//
// `label` answers "what is this control" and stops there. Some verbs need more
// — a pin is a personal ordering preference that holds until it is undone, and
// none of that is in the word "Pin". `hint` carries it.
//
// The split is the whole point: the hint is a DESCRIPTION, never part of the
// NAME. A control list that read the sentence once per row would be worse than
// the bare word, so a screen reader must still hear "Pin" as the name.

afterEach(cleanup);

function describedTextOf(control: HTMLElement): string {
  return (control.getAttribute("aria-describedby") ?? "")
    .split(/\s+/)
    .map((id) => document.getElementById(id)?.textContent ?? "")
    .join(" ")
    .trim();
}

describe("a glyph verb that needs a second sentence", () => {
  it("keeps the hint out of the name and in the description", () => {
    render(
      <IconAction
        label="Pin"
        hint="Only you see it."
        icon={<span aria-hidden="true">*</span>}
      />,
    );

    // The NAME is the bare verb: this is what a control list reads.
    const control = screen.getByRole("button", { name: "Pin" });
    expect(describedTextOf(control)).toBe("Only you see it.");
  });

  // A caller that passes none is exactly the control it was — nineteen callers
  // do, and none of them should gain a description they never asked for.
  it("describes nothing where the caller gave no hint", () => {
    render(<IconAction label="Pin" icon={<span aria-hidden="true">*</span>} />);

    const control = screen.getByRole("button", { name: "Pin" });
    expect(control.getAttribute("aria-describedby")).toBeNull();
  });
});

// The one-line box is the HOST's, so the square keeps its size while the line
// it joins keeps its height; a verb in a row of verbs keeps its own box.
describe("a glyph verb inside a line of text", () => {
  it("draws its host as the one-line box only when inline", () => {
    render(
      <>
        <IconAction
          inline
          label="Explain"
          icon={<span aria-hidden="true">i</span>}
        />
        <IconAction label="Pin" icon={<span aria-hidden="true">*</span>} />
      </>,
    );
    const host = (name: string) =>
      screen.getByRole("button", { name }).parentElement;
    expect(host("Explain")?.classList.contains("icon-action-inline")).toBe(
      true,
    );
    expect(host("Pin")?.classList.contains("icon-action-inline")).toBe(false);
  });
});

// A glyph that opens a region says so as a disclosure: that something appeared
// and which region it was. `pressed` would claim a setting that stays on.
describe("a glyph verb that opens a region", () => {
  it("draws its state as expanded and names the region it controls", () => {
    render(
      <>
        <IconAction
          label="Explain this number"
          icon={<span aria-hidden="true">i</span>}
          disclosure={{ expanded: true, controls: "derivation" }}
        />
        <div id="derivation" />
      </>,
    );
    const control = screen.getByRole("button", { name: "Explain this number" });
    expect(control.getAttribute("aria-expanded")).toBe("true");
    expect(control.getAttribute("aria-controls")).toBe("derivation");
    expect(control.hasAttribute("aria-pressed")).toBe(false);
  });

  it("claims no disclosure where the caller named none", () => {
    render(
      <IconAction label="Call" icon={<span aria-hidden="true">c</span>} />,
    );
    const control = screen.getByRole("button", { name: "Call" });
    expect(control.hasAttribute("aria-expanded")).toBe(false);
    expect(control.hasAttribute("aria-controls")).toBe(false);
  });
});

describe("a glyph that goes somewhere", () => {
  it("is a link with the name, the tip and the word of the press form", async () => {
    const user = userEvent.setup();
    render(
      <IconAction
        label="Call"
        word="Call"
        href="tel:+493012345678"
        icon={<span aria-hidden="true">c</span>}
      />,
    );
    const link = screen.getByRole("link", { name: "Call" });
    expect(link.getAttribute("href")).toBe("tel:+493012345678");
    expect(link.querySelector(".verb-word")?.textContent).toBe("Call");
    expect(screen.queryByRole("button")).toBeNull();

    await user.tab();
    expect(link).toBe(document.activeElement);
    expect(screen.getByRole("tooltip").textContent).toBe("Call");
  });
});

describe("a glyph verb a key also presses", () => {
  it("names the key, and names none where the caller gave none", () => {
    render(
      <>
        <IconAction
          label="Email"
          keyShortcuts="m"
          icon={<span aria-hidden="true">@</span>}
        />
        <IconAction label="Call" icon={<span aria-hidden="true">c</span>} />
      </>,
    );
    expect(
      screen
        .getByRole("button", { name: "Email" })
        .getAttribute("aria-keyshortcuts"),
    ).toBe("m");
    expect(
      screen
        .getByRole("button", { name: "Call" })
        .hasAttribute("aria-keyshortcuts"),
    ).toBe(false);
  });
});

describe("a glyph verb refused by a sentence elsewhere on the page", () => {
  const WHY = "No address and no thread to reply to.";

  it("shows the sentence in its tip and is described by the page's copy alone", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    render(
      <>
        <IconAction
          label="Write"
          reasonId="page-why"
          reasonTip={WHY}
          icon={<span aria-hidden="true">@</span>}
        />
        <p id="page-why">{WHY}</p>
      </>,
    );
    const control = screen.getByRole("button", { name: "Write" });
    expect(control).toHaveProperty("disabled", true);
    expect(describedTextOf(control)).toBe(WHY);
    expect(screen.getAllByText(WHY)).toHaveLength(1);

    const host = control.closest(".icon-action");
    if (!(host instanceof HTMLElement)) {
      throw new Error("the glyph lost its tooltip host");
    }
    await user.hover(host);
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `Write. ${WHY}`,
    );
  });

  it("shows its own reason once, in the tip, when no page sentence is named", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    render(
      <IconAction
        label="Write"
        reason={WHY}
        icon={<span aria-hidden="true">@</span>}
      />,
    );
    const control = screen.getByRole("button", { name: "Write" });
    expect(control).toHaveProperty("disabled", true);
    expect(describedTextOf(control)).toBe(WHY);

    const host = control.closest(".icon-action");
    if (!(host instanceof HTMLElement)) {
      throw new Error("the glyph lost its tooltip host");
    }
    await user.hover(host);
    expect((await screen.findByRole("tooltip")).textContent).toBe(
      `Write. ${WHY}`,
    );
    const seen = screen
      .getAllByText(WHY, { exact: false })
      .filter((line) => !line.classList.contains("sr-only"));
    expect(seen).toHaveLength(1);
  });

  it("keeps a live control's tip to its name", async () => {
    const user = userEvent.setup();
    render(
      <IconAction
        label="Write"
        reasonTip={WHY}
        icon={<span aria-hidden="true">@</span>}
      />,
    );
    await user.tab();
    expect(screen.getByRole("tooltip").textContent).toBe("Write");
  });
});

// A speech user names a control by the word they see under its glyph. So the
// name holds that word, even where the full verb is another one.
describe("a verb whose tile word is not in its name", () => {
  it("keeps a name that already holds the word", () => {
    render(
      <IconAction
        label="Email Dana"
        word="Email"
        icon={<span aria-hidden="true">*</span>}
      />,
    );

    expect(screen.getByRole("button", { name: "Email Dana" })).toBeTruthy();
  });

  it("counts only whole words, so a longer word does not hold it", () => {
    render(
      <IconAction
        label="Meetings"
        word="Meet"
        icon={<span aria-hidden="true">*</span>}
      />,
    );

    expect(screen.getByRole("button", { name: "Meet, Meetings" })).toBeTruthy();
  });

  it("starts the name with the word it shows", () => {
    render(
      <IconAction
        label="Write"
        word="Email"
        icon={<span aria-hidden="true">*</span>}
      />,
    );

    expect(screen.getByRole("button", { name: "Email, Write" })).toBeTruthy();
  });
});
