/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { globSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { Button } from "./atoms";
import { Send } from "./icons";
import { takesPress } from "./pressable";

const here = dirname(fileURLToPath(import.meta.url));

// jsdom resolves no custom properties and computes no layout, so the geometry
// this component owns — the shared control height, the width floor, the icon
// size — is held by tokens.css and base.css rather than by anything below. What
// IS testable here is the contract those rules key on: which classes a given set
// of props emits, and the two attributes Button computes for itself and must not
// let a caller's props overwrite.

afterEach(cleanup);

function classesOf(name: string): string[] {
  return (screen.getByRole("button", { name }).className ?? "").split(" ");
}

// A stylesheet's selectors, with comments removed first. A prose comment naming
// a class would otherwise arrive inside the text preceding a `{` and be read as
// part of the selector that follows it.
function stripComments(css: string): string {
  return css.replace(/\/\*[\s\S]*?\*\//g, "");
}

describe("Button", () => {
  it("names its variant in the class list the stylesheet keys on", () => {
    render(
      <>
        <Button variant="primary">Save</Button>
        <Button variant="danger">Delete</Button>
      </>,
    );
    expect(classesOf("Save")).toContain("btn");
    expect(classesOf("Save")).toContain("btn-primary");
    expect(classesOf("Delete")).toContain("btn-danger");
  });

  // There is ONE button height, and the variant classes are the only thing a
  // caller can pick. A size prop is what the class list used to also carry, and
  // a second height is a second answer to "how tall is a control" — the pair
  // drifted apart on every screen that mixed them. Held over the sheet as well
  // as over the class list: a rule reintroducing a rung would render at a
  // height no assertion here would otherwise see.
  it("has one height, so no rule in the sheet sets a second one", () => {
    render(<Button variant="primary">Save</Button>);
    expect(
      classesOf("Save").some((name) => /^btn-(sm|lg|xs)$/.test(name)),
    ).toBe(false);

    const css = stripComments(readFileSync(join(here, "base.css"), "utf8"));
    expect(css).not.toContain("btn-sm");
    const rule = /(?:^|\n)\.btn\s*\{([^}]*)\}/.exec(css);
    expect(rule).not.toBeNull();
    expect(rule?.[1]).toMatch(/min-block-size:\s*var\(--controlHeight\)/);
  });

  it("defaults to the ghost variant, so a bare Button is still a styled one", () => {
    render(<Button>Cancel</Button>);
    expect(classesOf("Cancel")).toContain("btn-ghost");
  });

  it("marks an icon-only button so it drops the width floor and turns square", () => {
    render(
      <Button iconOnly aria-label="Reconnect">
        <svg aria-hidden />
      </Button>,
    );
    expect(classesOf("Reconnect")).toContain("btn-icon");
  });

  it("keeps a caller's own class beside its own", () => {
    render(<Button className="connector-verb">Reconnect</Button>);
    expect(classesOf("Reconnect")).toEqual(
      expect.arrayContaining(["btn", "btn-ghost", "connector-verb"]),
    );
  });

  // The reason contract promises two things at once: the control is refused,
  // and the sentence saying why is announced from it. Both were defeatable,
  // because `{...rest}` was spread AFTER the computed attributes — so a caller
  // passing `disabled={false}` re-enabled a button the contract had refused,
  // and a caller passing its own `aria-describedby` dropped the pointer to the
  // explanation.
  describe("the refusal contract survives the caller's props", () => {
    it("refuses the button and points it at the sentence", () => {
      render(<Button reason="Connect an inbox first.">Send</Button>);
      const button = screen.getByRole("button", { name: "Send" });
      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).not.toHaveAttribute("disabled");
      const describedBy = button.getAttribute("aria-describedby");
      expect(describedBy).toBeTruthy();
      expect(document.getElementById(describedBy ?? "")?.textContent).toBe(
        "Connect an inbox first.",
      );
    });

    it("keeps its own face, with no lock added to it", () => {
      render(
        <>
          <Button variant="aiQuiet">Draft</Button>
          <Button variant="aiQuiet" reason="Connect an inbox first.">
            Draft a reply
          </Button>
          <Button iconOnly aria-label="Send" reason="Connect an inbox first.">
            <Send aria-hidden />
          </Button>
        </>,
      );
      const marksOf = (name: string) =>
        Array.from(
          screen.getByRole("button", { name }).querySelectorAll("svg"),
          (mark) => mark.outerHTML,
        );
      expect(marksOf("Draft a reply")).toEqual(marksOf("Draft"));
      expect(marksOf("Send")).toHaveLength(1);
      expect(classesOf("Draft a reply")).toEqual([
        ...classesOf("Draft"),
        "btn-refused",
      ]);
    });

    it("stays refused when the caller passes disabled={false}", () => {
      render(
        <Button reason="Connect an inbox first." disabled={false}>
          Send
        </Button>,
      );
      expect(screen.getByRole("button", { name: "Send" })).toHaveAttribute(
        "aria-disabled",
        "true",
      );
    });

    it("keeps its own description when the caller passes one too", () => {
      render(
        <>
          <p id="caller-note">Something else entirely.</p>
          <Button
            reason="Connect an inbox first."
            aria-describedby="caller-note"
          >
            Send
          </Button>
        </>,
      );
      const describedBy = screen
        .getByRole("button", { name: "Send" })
        .getAttribute("aria-describedby");
      expect(describedBy).not.toBe("caller-note");
      expect(document.getElementById(describedBy ?? "")?.textContent).toBe(
        "Connect an inbox first.",
      );
    });

    it("points several refused controls at one sentence via reasonId", () => {
      render(
        <>
          <p id="seat-note">Your seat cannot send.</p>
          <Button reasonId="seat-note">Send</Button>
          <Button reasonId="seat-note">Schedule</Button>
        </>,
      );
      for (const name of ["Send", "Schedule"]) {
        const button = screen.getByRole("button", { name });
        expect(button).toHaveAttribute("aria-disabled", "true");
        expect(button.getAttribute("aria-describedby")).toBe("seat-note");
      }
    });

    it("leaves a caller's aria-describedby alone when nothing is refused", () => {
      render(
        <>
          <p id="hint">Sends to everyone on the list.</p>
          <Button aria-describedby="hint">Send</Button>
        </>,
      );
      const button = screen.getByRole("button", { name: "Send" });
      expect(button.getAttribute("aria-describedby")).toBe("hint");
      expect(takesPress(button)).toBe(true);
    });
  });

  // A write in flight and a write you are not allowed to make are opposite
  // facts, and before `pending` existed the product spelled both as `disabled`:
  // the same dimmed, barred control, and the same detached focus. What is held
  // here is the difference — the reader keeps their place, the state is
  // announced from where they are standing, and the second press does not land.
  describe("the pending contract", () => {
    it("refuses the press without taking the button out of the tab order", () => {
      render(<Button pending>Save</Button>);
      const button = screen.getByRole("button", { name: "Save" });
      // Not `disabled`: that is what drops focus to <body> on the very click
      // that started the write, leaving the announcement with nobody on it.
      expect(button).not.toHaveAttribute("disabled");
      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).toHaveAttribute("aria-busy", "true");
      button.focus();
      expect(button).toHaveFocus();
    });

    it("keeps the label it had, so the accessible name does not move", () => {
      const { rerender } = render(<Button>Save</Button>);
      rerender(<Button pending>Save</Button>);
      // Found by the SAME name while busy. A caller that swapped in "Saving…"
      // would rename a control the reader is focused on, and a screen reader
      // re-reads a name that changes under it.
      expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
    });

    it("swallows a second press while the first write is out", async () => {
      const user = userEvent.setup();
      const onClick = vi.fn();
      render(
        <Button pending onClick={onClick}>
          Save
        </Button>,
      );
      await user.click(screen.getByRole("button", { name: "Save" }));
      expect(onClick).not.toHaveBeenCalled();
    });

    it("does not submit the form it sits in while a write is out", async () => {
      const user = userEvent.setup();
      const onSubmit = vi.fn((event: { preventDefault(): void }) =>
        event.preventDefault(),
      );
      render(
        // A `type="submit"` is the case an early return in the handler does not
        // cover: the browser posts on the click itself, so only
        // `preventDefault` stops a form going out twice.
        <form onSubmit={onSubmit}>
          <Button type="submit" pending>
            Save
          </Button>
        </form>,
      );
      await user.click(screen.getByRole("button", { name: "Save" }));
      expect(onSubmit).not.toHaveBeenCalled();
    });

    it("carries no busy attributes at all when nothing is in flight", () => {
      render(<Button>Save</Button>);
      const button = screen.getByRole("button", { name: "Save" });
      expect(button).not.toHaveAttribute("aria-busy");
      expect(button).not.toHaveAttribute("aria-disabled");
    });

    it("still calls the caller's handler once the write has landed", async () => {
      const user = userEvent.setup();
      const onClick = vi.fn();
      const { rerender } = render(
        <Button pending onClick={onClick}>
          Save
        </Button>,
      );
      rerender(<Button onClick={onClick}>Save</Button>);
      await user.click(screen.getByRole("button", { name: "Save" }));
      expect(onClick).toHaveBeenCalledTimes(1);
    });

    // A refused button was never pressed, so it cannot also be waiting for an
    // answer. If a caller says both, the refusal is the true one — drawing the
    // mark would claim a write nobody started.
    it("lets a reason outrank it, and refuses properly rather than busily", () => {
      render(
        <Button pending reason="Connect an inbox first.">
          Send
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Send" });
      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).not.toHaveAttribute("aria-busy");
    });

    // `iconOnly` documents TWO ways to name the control — an `aria-label` or a
    // visually-hidden child — and an earlier cut of this feature dropped the
    // children while busy, which took the second one with it and left a
    // focusable control with no accessible name (WCAG 4.1.2). The glyph gives
    // way in CSS now; the children stay.
    it("keeps an icon-only button's name when that name is a hidden child", () => {
      render(
        <Button iconOnly pending>
          <svg aria-hidden />
          <span className="sr-only">Reconnect</span>
        </Button>,
      );
      expect(screen.getByRole("button", { name: "Reconnect" })).toBeTruthy();
    });

    // A control nobody may press cannot also be mid-press. Getting this wrong
    // produced the exact failure the prop exists to prevent: a natively
    // disabled button — focus already gone — announcing itself busy.
    it("lets disabled outrank it, and never sets both", () => {
      render(
        <Button disabled pending>
          Save
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Save" });
      expect(button.hasAttribute("disabled")).toBe(true);
      expect(button).not.toHaveAttribute("aria-busy");
      expect(button).not.toHaveAttribute("aria-disabled");
    });

    it("owns the busy attributes, so a caller cannot set them by hand", () => {
      render(
        <Button aria-busy="true" aria-disabled="true">
          Save
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Save" });
      // Nothing is in flight, so nothing may claim it is. A caller's own
      // spelling of this state can only disagree with the component's.
      expect(button).not.toHaveAttribute("aria-busy");
      expect(button).not.toHaveAttribute("aria-disabled");
    });
  });

  // `aria-busy` is a legal global state on a button, but ARIA defines it as
  // permission for assistive tech to DEFER exposing a change — not as an
  // instruction to announce one. So a screen with something worth saying says
  // it through a description, which a reader focused on this control does hear,
  // rather than through a renamed button, which makes them re-hear the control.
  describe("busyLabel", () => {
    it("describes the wait without touching the accessible name", () => {
      render(
        <Button pending busyLabel="Signing in…">
          Sign in
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Sign in" });
      const describedBy = button.getAttribute("aria-describedby");
      expect(describedBy).toBeTruthy();
      expect(document.getElementById(describedBy ?? "")?.textContent).toBe(
        "Signing in…",
      );
    });

    it("keeps the sentence OUTSIDE the button, or it would rename it", () => {
      render(
        <Button pending busyLabel="Signing in…">
          Sign in
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Sign in" });
      // Anything rendered inside a button joins its accessible name, which is
      // the one thing holding the label steady was for.
      expect(button.textContent).toBe("Sign in");
    });

    it("holds the description element from the first render, and empties it", () => {
      const { rerender } = render(
        <Button busyLabel="Signing in…">Sign in</Button>,
      );
      const idle = screen.getByRole("button", { name: "Sign in" });
      // Present before the write, so the sentence is a CHANGE a screen reader
      // reads rather than a node arriving with its text already in it — which
      // is frequently missed.
      expect(idle).not.toHaveAttribute("aria-describedby");
      const holder = document.querySelector(".btn-shell .sr-only");
      expect(holder?.textContent).toBe("");
      rerender(
        <Button pending busyLabel="Signing in…">
          Sign in
        </Button>,
      );
      expect(holder?.textContent).toBe("Signing in…");
    });
  });

  it("is type=button unless the caller asks for a submit", () => {
    render(
      <>
        <Button>Cancel</Button>
        <Button type="submit">Save</Button>
      </>,
    );
    expect(
      screen.getByRole("button", { name: "Cancel" }).getAttribute("type"),
    ).toBe("button");
    expect(
      screen.getByRole("button", { name: "Save" }).getAttribute("type"),
    ).toBe("submit");
  });

  describe("the waiting contract", () => {
    it("refuses the press and keeps focus, with no busy state or mark", async () => {
      const user = userEvent.setup();
      const onClick = vi.fn();
      const { container } = render(
        <Button waiting onClick={onClick}>
          Confirm
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Confirm" });
      expect(button).not.toBeDisabled();
      expect(button).toHaveAttribute("aria-disabled", "true");
      expect(button).not.toHaveAttribute("aria-busy");
      expect(container.querySelector(".busy-mark")).toBeNull();
      await user.click(button);
      expect(onClick).not.toHaveBeenCalled();
      expect(button).toHaveFocus();
    });

    it("takes a Tab, and refuses Enter and Space from the keyboard", async () => {
      const user = userEvent.setup();
      const onClick = vi.fn();
      render(
        <>
          <Button>Before</Button>
          <Button waiting onClick={onClick}>
            Confirm
          </Button>
        </>,
      );
      screen.getByRole("button", { name: "Before" }).focus();
      await user.tab();
      const button = screen.getByRole("button", { name: "Confirm" });
      expect(button).toHaveFocus();
      await user.keyboard("{Enter}");
      await user.keyboard(" ");
      expect(onClick).not.toHaveBeenCalled();
      expect(button).toHaveFocus();
    });

    it("does not submit the form it sits in", async () => {
      const user = userEvent.setup();
      const onSubmit = vi.fn((event: { preventDefault(): void }) =>
        event.preventDefault(),
      );
      render(
        <form onSubmit={onSubmit}>
          <Button type="submit" waiting>
            Save
          </Button>
        </form>,
      );
      await user.click(screen.getByRole("button", { name: "Save" }));
      expect(onSubmit).not.toHaveBeenCalled();
    });

    it("yields to pending, so a write this button started keeps its mark", () => {
      const { container } = render(
        <Button waiting pending busyLabel="Confirming…">
          Confirm
        </Button>,
      );
      const button = screen.getByRole("button", { name: "Confirm" });
      expect(button).toHaveAttribute("aria-busy", "true");
      expect(button).toHaveAccessibleDescription("Confirming…");
      expect(container.querySelector(".busy-mark")).not.toBeNull();
    });

    it("yields to a reason, which is still read, and to disabled, which leaves", () => {
      render(
        <>
          <Button waiting reason="Open a deal first.">
            Suggest roles
          </Button>
          <Button waiting disabled>
            Change role
          </Button>
        </>,
      );
      const refused = screen.getByRole("button", { name: "Suggest roles" });
      expect(refused).toHaveAttribute("aria-disabled", "true");
      expect(refused).toHaveAccessibleDescription("Open a deal first.");
      expect(
        screen.getByRole("button", { name: "Change role" }),
      ).toBeDisabled();
    });

    // A sentence the button carries keeps its wrapper in every state, so
    // the focused node survives each move between them.
    it("keeps the same node from waiting to pending and back", () => {
      const view = (state: { waiting?: boolean; pending?: boolean }) => (
        <Button {...state} busyLabel="Confirming…">
          Confirm
        </Button>
      );
      const { rerender } = render(view({ waiting: true }));
      const button = screen.getByRole("button", { name: "Confirm" });
      expect(button).not.toHaveAccessibleDescription("Confirming…");
      rerender(view({ pending: true }));
      expect(screen.getByRole("button", { name: "Confirm" })).toBe(button);
      rerender(view({}));
      expect(screen.getByRole("button", { name: "Confirm" })).toBe(button);
      expect(button).not.toHaveAttribute("aria-disabled");
    });
  });

  // The federated door and its resting refusal. The sign-in surface draws both
  // dims at once — every provider goes pale while the password form beside it
  // writes, and a provider with nothing behind it is dead at the same moment —
  // so what matters is that they are two states rather than one selector tuned
  // at the other's expense.
  describe("the unavailable contract", () => {
    it("refuses the press and names the resting state for the stylesheet", () => {
      render(
        <Button variant="federated" unavailable>
          Continue with Microsoft
        </Button>,
      );
      const door = screen.getByRole("button", {
        name: "Continue with Microsoft",
      });
      expect(door).toBeDisabled();
      expect(classesOf("Continue with Microsoft")).toEqual(
        expect.arrayContaining(["btn", "btn-federated", "btn-unavailable"]),
      );
    });

    it("stays refused when the caller passes disabled={false}", () => {
      render(
        <Button variant="federated" unavailable disabled={false}>
          Continue with Microsoft
        </Button>,
      );
      expect(
        screen.getByRole("button", { name: "Continue with Microsoft" }),
      ).toBeDisabled();
    });

    it("outranks pending, so a door with nothing behind it never draws a mark", () => {
      const { container } = render(
        <Button variant="federated" unavailable pending>
          Continue with Microsoft
        </Button>,
      );
      const door = screen.getByRole("button", {
        name: "Continue with Microsoft",
      });
      expect(door).toBeDisabled();
      expect(door.getAttribute("aria-busy")).toBeNull();
      expect(container.querySelector(".busy-mark")).toBeNull();
    });

    it("adds no words to the name the caller gave it", () => {
      render(
        <Button variant="federated" unavailable>
          Anmeldung über Werk-IT
        </Button>,
      );
      expect(
        screen.getByRole("button", { name: "Anmeldung über Werk-IT" })
          .textContent,
      ).toBe("Anmeldung über Werk-IT");
    });
  });
});

// A swallowed rule body still parses and still paints, so the two promises the
// federated variant makes about somebody else's logo are asserted on the
// stylesheet itself rather than on the class list above.
describe("base.css draws the federated door without touching the mark", () => {
  it("recolours nothing about the provider mark, and only sizes or fades it", () => {
    const css = stripComments(readFileSync(join(here, "base.css"), "utf8"));
    const rules = [...css.matchAll(/([^{}]*)\{([^}]*)\}/g)].filter(([, sel]) =>
      sel.includes(".provider-mark"),
    );
    expect(rules.map(([, , body]) => body).join("")).toMatch(
      /inline-size:\s*var\(--providerMarkSize/,
    );
    // Sizing is ours — the mark's own proportions against the atom's 16px glyph
    // rule. Its colours are not: a fill, a stroke or a filter here would be this
    // sheet recolouring another company's logo, which is the whole reason
    // provider-mark.tsx is the one file the colour gates exempt by name.
    for (const [, , body] of rules) {
      expect(body).not.toMatch(/fill|stroke|filter|color/);
    }
  });

  it("fades the dead door deeper than the pale one, and later in the sheet", () => {
    const css = readFileSync(join(here, "base.css"), "utf8");
    const pale = /(?:^|\n)\.btn:disabled\s*\{([^}]*)\}/.exec(css);
    const dead = /(?:^|\n)\.btn-unavailable:disabled\s*\{([^}]*)\}/.exec(css);
    expect(pale).not.toBeNull();
    expect(dead).not.toBeNull();
    // Equal specificity, so the deeper fade wins by POSITION or not at all.
    expect((dead?.index ?? 0) > (pale?.index ?? 0)).toBe(true);
    expect(pale?.[1]).toMatch(/opacity:\s*0\.5/);
    expect(dead?.[1]).toMatch(/opacity:\s*var\(--btnFade\)/);
    expect(css).toMatch(/\n\.btn-unavailable\s*\{\s*--btnFade:\s*40%;/);
  });

  // Opacity would fade the focus ring a refused or waiting button keeps; only
  // paint fades.
  it("fades a refused or waiting button's fill and ink, never the whole box", () => {
    const css = stripComments(readFileSync(join(here, "base.css"), "utf8"));
    const waiting = [...css.matchAll(/([^{}]*)\{([^}]*)\}/g)].filter(
      ([, selector]) =>
        selector.includes('[aria-disabled="true"]:not([aria-busy="true"])'),
    );
    const onTheBox = waiting.filter(([, selector]) =>
      selector.trim().endsWith(':not([aria-busy="true"])'),
    );
    expect(onTheBox).toHaveLength(1);
    const body = onTheBox[0][2];
    expect(body).toMatch(
      /background-color:\s*color-mix\(\s*in srgb,\s*var\(--btnFill\) var\(--btnFade\),\s*transparent\s*\)/,
    );
    expect(body).toMatch(
      /(^|;)\s*color:\s*color-mix\(in srgb, var\(--btnInk\) var\(--btnFade\), var\(--btnInkUnder\)\)/,
    );
    for (const [selector, , ruleBody] of waiting) {
      expect(selector).not.toContain(":focus-visible");
      if (!selector.includes(".provider-mark")) {
        expect(ruleBody).not.toMatch(/opacity/);
      }
    }
  });

  // A head verb's own paint would tie the waiting fade on specificity. Only a
  // paint that skips a waiting verb lets the fade win in either sheet order.
  it("leaves a waiting head verb to the fade whatever the sheet order", () => {
    const css = stripComments(
      readFileSync(join(here, "recordview.css"), "utf8"),
    );
    const verbRules = [...css.matchAll(/([^{}]+)\{([^}]*)\}/g)]
      .map(([, selector, body]) => [selector.replace(/\s+/g, ""), body])
      .filter(([selector]) => selector.startsWith(".record-split-verbs"));
    expect(verbRules.length).toBeGreaterThan(0);
    const paints = verbRules.filter(
      ([selector, body]) =>
        selector.includes(".btn") &&
        !selector.includes(":hover") &&
        /(^|;)\s*(background|color):/.test(body),
    );
    for (const [selector] of paints) {
      expect(selector).toContain(
        ':where(:not([aria-disabled="true"]:not([aria-busy="true"])))',
      );
    }
  });

  // A variant painted without the tokens would keep full paint while waiting.
  it("paints every variant's own rule through --btnFill and --btnInk", () => {
    const css = stripComments(readFileSync(join(here, "base.css"), "utf8"));
    const variants = [...css.matchAll(/([^{}]*)\{([^}]*)\}/g)].filter(
      ([, selector]) => /^\.btn-[A-Za-z]+$/.test(selector.trim()),
    );
    expect(variants.length).toBeGreaterThan(4);
    for (const [, , body] of variants) {
      if (/(^|;)\s*background:/.test(body)) {
        expect(body).toMatch(/(^|;)\s*background:\s*var\(--btnFill\);/);
      }
      if (/(^|;)\s*color:/.test(body)) {
        expect(body).toMatch(/(^|;)\s*color:\s*var\(--btnInk\);/);
      }
    }
  });

  // The fade is a mix of these two, so a screen that repaints a button without
  // them draws the variant's own fill back over a refused one.
  it("is fed the paint of every screen rule that repaints a button", () => {
    const rules = globSync("**/*.css", { cwd: join(here, "..") }).flatMap(
      (sheet) => {
        const css = stripComments(
          readFileSync(join(here, "..", sheet), "utf8"),
        );
        return [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(
          ([, selector, body]) => ({
            where: `${sheet} ${selector.trim()}`,
            subjects: selector.split(/,(?![^(]*\))/),
            body,
          }),
        );
      },
    );
    // At rest: a hover, a press and an open popup belong to a live control.
    const repaints = rules.filter(({ subjects }) =>
      subjects.some(
        (subject) =>
          /\.btn(?![\w-])[^\s>+~]*$/.test(subject.trim()) &&
          !/:hover|:active|:focus|:disabled|aria-(disabled|busy|expanded)/.test(
            subject,
          ),
      ),
    );
    expect(repaints.length).toBeGreaterThan(20);
    const unfed = repaints
      .filter(
        ({ body, where }) =>
          // `link` and `bare` have no fill to begin with.
          (/(^|;)\s*background(-color)?:/.test(body) &&
            !(
              /\.btn-(link|bare)/.test(where) &&
              /background: transparent;/.test(body)
            ) &&
            !body.includes("--btnFill")) ||
          (/(^|;)\s*color:/.test(body) &&
            !/(^|;)\s*color:\s*inherit/.test(body) &&
            !body.includes("--btnInk")),
      )
      .map(({ where }) => where);
    expect(unfed).toEqual([]);
  });

  // The dead door is drawn by TWO rules — the fade and the border it gives up —
  // and they have to agree about when they apply. An enabled `.btn-unavailable`
  // is a state Button cannot emit, so neither may key on the class alone: the
  // border rule did, which left a pale box with no fade behind it as the drawing
  // of a state the component has no way to be in.
  it("keys the border it gives up on the same refusal as the fade", () => {
    const css = readFileSync(join(here, "base.css"), "utf8");
    const border = /(?:^|\n)(\.btn-federated\.btn-unavailable[^{]*)\{/.exec(
      css,
    );
    expect(border).not.toBeNull();
    expect(border?.[1].trim()).toBe(
      '.btn-federated.btn-unavailable:is(:disabled, [aria-disabled="true"])',
    );
  });

  it("floors the door at the touch target on a fine pointer too", () => {
    const css = readFileSync(join(here, "base.css"), "utf8");
    // The variant's OWN rule, not every rule whose selector list names it: the
    // wrap it shares with `.btn-valuelabel` is declared under both, and a match
    // on the first selector list would read that one's declarations instead.
    const rule =
      /(?:^|\n)\.btn-federated\s*\{([^}]*min-block-size[^}]*)\}/.exec(css);
    expect(rule).not.toBeNull();
    // `--controlHeight` is 32 for every pointer, so leaning on the shared height
    // alone lands this box short of the target a door owes. The floor is declared here, and `max()` keeps the
    // shared height wherever it is the taller of the two.
    // The RENDERED height is what actually matters and jsdom cannot compute
    // `max()`; the login spec measures it. This asserts the declaration survives,
    // because a deletion here would only surface in that slower lane.
    expect(rule?.[1]).toMatch(
      /min-block-size:\s*max\(var\(--controlHeight\),\s*44px\)/,
    );
  });
});

describe("the link variant is the .link-button affordance, not a copy of it", () => {
  it("emits the class the stylesheet keys on", () => {
    render(<Button variant="link">Make private</Button>);
    expect(classesOf(englishCopy["compose.threadMakePrivate"])).toContain(
      "btn-link",
    );
  });

  // The look has ONE declaration, and this holds both halves of that.
  //
  // Every rule reaching the variant must name `.link-button` in the same
  // selector list, or it is a second spelling of the text affordance and the
  // two drift the moment either is touched. And each must be written
  // `.btn.btn-link`: one class ties with `.btn` on specificity, and a tie is
  // settled by which sheet the bundler emitted first — an order neither file
  // states and nothing here could assert.
  //
  // Derived from the sheet rather than from a list of the rules that exist
  // today, because a rule added later is exactly the case a list would miss.
  it("shares every rule with .link-button, and outranks the button box", () => {
    const sheet = stripComments(readFileSync(join(here, "atoms.css"), "utf8"));
    const selectors = [...sheet.matchAll(/([^{}]*)\{[^}]*\}/g)]
      .map(([, selector]) => selector.replace(/\s+/g, " ").trim())
      .filter((selector) => selector.includes("btn-link"));
    expect(selectors.length).toBeGreaterThan(0);
    for (const selector of selectors) {
      expect(selector).toContain(".link-button");
      expect(selector).toContain(".btn.btn-link");
    }
  });

  // The two floors `.btn` keeps so a short verb still reads as a pressable box.
  // A text affordance is not a box: left in place they draw 6rem of width and
  // a control's height around a link, which is the button chrome surviving the
  // variant that removed it.
  it("gives up the width and height floors the button box keeps", () => {
    const css = readFileSync(join(here, "atoms.css"), "utf8");
    const rule = /\.link-button,\s*\.btn\.btn-link\s*\{([^}]*)\}/.exec(
      stripComments(css),
    );
    expect(rule).not.toBeNull();
    expect(rule?.[1]).toMatch(/min-inline-size:\s*0/);
    expect(rule?.[1]).toMatch(/min-block-size:\s*0/);
  });
});

describe("align sets where the label's lines sit", () => {
  it("centres by default and marks no alignment", () => {
    render(<Button variant="link">Acme Holdings</Button>);
    const label = screen.getByRole("button", { name: "Acme Holdings" });
    expect(label).not.toHaveAttribute("data-align");
  });

  it("marks align start on the button", () => {
    render(
      <Button variant="link" align="start">
        Acme Holdings
      </Button>,
    );
    const label = screen.getByRole("button", { name: "Acme Holdings" });
    expect(label).toHaveAttribute("data-align", "start");
  });

  it("compiles only for a button with a label", () => {
    render(
      <>
        {/* @ts-expect-error a glyph has no lines to align */}
        <Button iconOnly align="start" aria-label="Add">
          <svg aria-hidden />
        </Button>
        {/* @ts-expect-error a glyph has no lines to align */}
        <Button variant="bare" iconOnly align="start" aria-label="Bell">
          <svg aria-hidden />
        </Button>
      </>,
    );
    expect(classesOf("Add")).toContain("btn-icon");
  });

  it("outranks the button box on specificity, not on sheet order", () => {
    const css = stripComments(readFileSync(join(here, "base.css"), "utf8"));
    const rule = /(?:^|\n)\.btn\[data-align="start"\]\s*\{([^}]*)\}/.exec(css);
    expect(rule).not.toBeNull();
    expect(rule?.[1]).toMatch(/justify-content:\s*flex-start/);
    expect(rule?.[1]).toMatch(/text-align:\s*start/);
  });
});

describe("the bare variant is the .iconbtn control, not a copy of it", () => {
  it("emits the class the stylesheet keys on", () => {
    render(
      <Button variant="bare" iconOnly aria-label="Notifications">
        <svg aria-hidden />
      </Button>,
    );
    expect(classesOf("Notifications")).toContain("btn-bare");
  });

  it("compiles only as a glyph button", () => {
    render(
      // @ts-expect-error bare is a glyph button only
      <Button variant="bare">Bell</Button>,
    );
    expect(classesOf("Bell")).toContain("btn-bare");
  });
});
