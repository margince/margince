/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactElement, type SyntheticEvent, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useArrivalFocus } from "./arrivalfocus";
import { Button, Modal } from "./atoms";
import { Heading } from "./heading";
import { armHoverIntent } from "./hoverintent-testing";
import { IconAction } from "./iconaction";
import { Mail } from "./icons";
import { MenuGroup, OverflowMenu } from "./overflowmenu";

// A button refused with a sentence has to be reachable, or nobody without a
// mouse can read the sentence. `Button` and `IconAction` hold one contract.

afterEach(cleanup);

const WHY = "Connect an inbox first.";

const FACES: ReadonlyArray<
  readonly [string, (onClick: () => void) => ReactElement, string]
> = [
  [
    "Button with reason",
    (onClick) => (
      <Button reason={WHY} onClick={onClick}>
        Send
      </Button>
    ),
    WHY,
  ],
  [
    "Button with reasonId",
    (onClick) => (
      <>
        <p id="page-why">{WHY}</p>
        <Button reasonId="page-why" onClick={onClick}>
          Send
        </Button>
      </>
    ),
    WHY,
  ],
  [
    "IconAction with reason",
    (onClick) => (
      <IconAction label="Send" icon={<Mail />} reason={WHY} onClick={onClick} />
    ),
    `Send. ${WHY}`,
  ],
  [
    "IconAction with reasonId",
    (onClick) => (
      <>
        <p id="page-why">{WHY}</p>
        <IconAction
          label="Send"
          icon={<Mail />}
          reasonId="page-why"
          onClick={onClick}
        />
      </>
    ),
    `Send. ${WHY}`,
  ],
];

describe.each(FACES)("%s", (_name, face, said) => {
  const draw = () => {
    const onClick = vi.fn();
    render(
      <>
        {face(onClick)}
        <p>Bare page</p>
      </>,
    );
    return { onClick, button: screen.getByRole("button", { name: "Send" }) };
  };

  it("keeps its tab stop, and says why in one tip that Escape closes", async () => {
    const user = userEvent.setup();
    const { button } = draw();
    expect(button).toHaveAttribute("aria-disabled", "true");
    expect(button).not.toHaveAttribute("disabled");
    expect(button).toHaveAccessibleDescription(WHY);

    await user.tab();
    expect(button).toHaveFocus();
    expect(screen.getAllByRole("tooltip")).toHaveLength(1);
    expect(screen.getByRole("tooltip")).toHaveTextContent(said);

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("tooltip")).toBeNull();
    expect(button).toHaveFocus();
  });

  it("says why on hover", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    const { button } = draw();
    await user.hover(button);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(said);
  });

  it("answers a tap with the sentence until a tap elsewhere", async () => {
    const user = userEvent.setup();
    const { onClick, button } = draw();
    await user.pointer({ keys: "[TouchA]", target: button });
    expect(screen.getAllByRole("tooltip")).toHaveLength(1);
    expect(screen.getByRole("tooltip")).toHaveTextContent(said);
    expect(onClick).not.toHaveBeenCalled();

    await user.pointer({
      keys: "[TouchA]",
      target: screen.getByText("Bare page"),
    });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  // Safari moves no focus on a click, and the tip leaves with the pointer
  // unless the button holds focus.
  it("takes focus from a click that moved none", () => {
    const { button } = draw();
    fireEvent.click(button, { detail: 1 });
    expect(button).toHaveFocus();
  });

  it("refuses Enter and Space, and says why again after Escape", async () => {
    const user = userEvent.setup();
    const { onClick } = draw();
    await user.tab();
    await user.keyboard("{Escape}");
    await user.keyboard("{Enter}");
    expect(screen.getByRole("tooltip")).toHaveTextContent(said);
    await user.keyboard(" ");
    expect(onClick).not.toHaveBeenCalled();
  });
});

describe("a refused submit", () => {
  it("submits by no press, and hands none to a row around it", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn((event: SyntheticEvent) => event.preventDefault());
    const onRow = vi.fn();
    render(
      // biome-ignore lint/a11y/noStaticElementInteractions lint/a11y/useKeyWithClickEvents: a clickable row, as a list draws one
      <div onClick={onRow}>
        <form onSubmit={onSubmit}>
          <Button type="submit" reason={WHY}>
            Send
          </Button>
        </form>
      </div>,
    );
    const button = screen.getByRole("button", { name: "Send" });
    await user.click(button);
    await user.pointer({ keys: "[TouchA]", target: button });
    await user.keyboard("{Enter}");
    await user.keyboard(" ");
    expect(onSubmit).not.toHaveBeenCalled();
    expect(onRow).not.toHaveBeenCalled();
  });

  // Enter in a field presses the form's submit button, as a click would.
  it("holds back Enter pressed in a field of its form", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn((event: SyntheticEvent) => event.preventDefault());
    const form = (reason?: string) => (
      <form onSubmit={onSubmit}>
        <input aria-label="Address" />
        <Button type="submit" reason={reason}>
          Send
        </Button>
      </form>
    );
    const { rerender } = render(form(WHY));
    const field = screen.getByRole("textbox", { name: "Address" });
    await user.type(field, "{Enter}");
    expect(onSubmit).not.toHaveBeenCalled();
    // The reader is still typing, so neither focus nor a tip leaves the field.
    expect(field).toHaveFocus();
    expect(screen.queryByRole("tooltip")).toBeNull();

    rerender(form());
    await user.type(field, "{Enter}");
    expect(onSubmit).toHaveBeenCalledOnce();
  });
});

describe("where the sentence is already a line", () => {
  it("raises no tip in a dialog, and lands on a control that works", async () => {
    const user = userEvent.setup();
    render(
      <Modal open onClose={() => undefined} labelledBy="ask" intent="form">
        <Heading size="large" id="ask">
          Send the offer
        </Heading>
        <Button reason={WHY}>Send</Button>
        <Button>Cancel</Button>
      </Modal>,
    );
    const dialog = within(screen.getByRole("dialog"));
    expect(dialog.getByRole("button", { name: "Cancel" })).toHaveFocus();

    await user.tab({ shift: true });
    expect(dialog.getByRole("button", { name: "Send" })).toHaveFocus();
    expect(dialog.getByText(WHY)).toBeVisible();
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("raises no tip in a menu, whose arrows reach the refused row", async () => {
    const user = userEvent.setup();
    render(
      <>
        <p id="page-why">{WHY}</p>
        <OverflowMenu label="More" glyphs="none">
          <MenuGroup>
            <Button>Copy</Button>
            <Button reasonId="page-why">Send</Button>
          </MenuGroup>
        </OverflowMenu>
      </>,
    );
    await user.click(screen.getByRole("button", { name: "More" }));
    await user.keyboard("{ArrowDown}");
    expect(screen.getByRole("button", { name: "Send" })).toHaveFocus();
    // The page's own, and the panel's line for a page it covers.
    expect(screen.getAllByText(WHY)).toHaveLength(2);
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});

describe("a sentence the page prints", () => {
  afterEach(() => vi.restoreAllMocks());

  const draw = (words: DOMRect, box: DOMRect = words) => {
    render(
      <>
        <p id="page-why">{WHY}</p>
        <Button reasonId="page-why">Send</Button>
      </>,
    );
    vi.spyOn(screen.getByText(WHY), "getBoundingClientRect").mockReturnValue(
      box,
    );
    vi.spyOn(Range.prototype, "getBoundingClientRect").mockReturnValue(words);
    vi.spyOn(
      screen.getByRole("button", { name: "Send" }),
      "getBoundingClientRect",
    ).mockReturnValue(new DOMRect(0, 400, 96, 32));
  };

  it("is not repeated in a tip over the line right beside the button", async () => {
    const user = userEvent.setup();
    draw(new DOMRect(0, 376, 200, 18));
    await user.tab();
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it.each([
    ["up in the page's head", new DOMRect(0, 40, 200, 18), undefined],
    [
      "across the row, in a paragraph that runs on to the button",
      new DOMRect(-900, 376, 200, 18),
      new DOMRect(-900, 376, 1200, 18),
    ],
    [
      "for a screen reader alone",
      new DOMRect(0, 399, 200, 18),
      new DOMRect(0, 399, 1, 1),
    ],
  ])("is repeated when it stands %s", async (_where, words, box) => {
    const user = userEvent.setup();
    draw(words, box);
    await user.tab();
    expect(screen.getByRole("tooltip")).toHaveTextContent(WHY);
  });
});

describe("a refusal that changes under the reader", () => {
  it.each([
    ["is lifted", WHY, undefined],
    ["arrives", undefined, WHY],
  ])("keeps the focus on the button when it %s", async (_how, was, is) => {
    const user = userEvent.setup();
    const { rerender } = render(<Button reason={was}>Send</Button>);
    await user.tab();
    rerender(<Button reason={is}>Send</Button>);
    expect(screen.getByRole("button", { name: "Send" })).toHaveFocus();
    expect(screen.queryAllByRole("tooltip")).toHaveLength(is ? 1 : 0);
  });

  it("leaves the focus to what the same change moved it to", async () => {
    const user = userEvent.setup();
    const Arrived = () => (
      <p ref={useArrivalFocus<HTMLParagraphElement>()} tabIndex={-1}>
        Sent
      </p>
    );
    const view = (done: boolean) => (
      <>
        {done && <Arrived />}
        <Button reason={done ? undefined : WHY}>Send</Button>
      </>
    );
    const { rerender } = render(view(false));
    await user.tab();
    rerender(view(true));
    expect(screen.getByText("Sent")).toHaveFocus();
  });

  it("hands no focus to another verb drawn in its place", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<Button busyLabel="Sending">Send</Button>);
    await user.tab();
    rerender(<Button>Done</Button>);
    expect(document.body).toHaveFocus();
  });

  it("takes no focus the reader had elsewhere", () => {
    const { rerender } = render(<Button reason={WHY}>Send</Button>);
    rerender(<Button>Send</Button>);
    expect(document.body).toHaveFocus();
  });

  it("says why at once when a page's sentence comes to refuse it", async () => {
    const user = userEvent.setup();
    const view = (reasonId?: string) => (
      <>
        <p id="page-why">{WHY}</p>
        <Button reasonId={reasonId}>Send</Button>
      </>
    );
    const { rerender } = render(view());
    await user.tab();
    rerender(view("page-why"));
    expect(screen.getByRole("tooltip")).toHaveTextContent(WHY);
  });

  it.each([
    ["Button", (why: string) => <Button reason={why}>Send</Button>],
    [
      "IconAction",
      (why: string) => <IconAction label="Send" icon={<Mail />} reason={why} />,
    ],
  ])("says the new reason in the open tip of a %s", async (_name, view) => {
    const user = userEvent.setup();
    const { rerender } = render(view("Enter an amount."));
    await user.tab();
    rerender(view("Enter a positive amount."));
    expect(screen.getByRole("tooltip")).toHaveTextContent(
      "Enter a positive amount.",
    );
  });
});

describe("what is not refused with a sentence", () => {
  it("leaves the tab order when it is disabled without a word", async () => {
    const user = userEvent.setup();
    render(
      <>
        <Button disabled>Save</Button>
        <Button>Cancel</Button>
      </>,
    );
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
    await user.tab();
    expect(screen.getByRole("button", { name: "Cancel" })).toHaveFocus();
  });

  it("takes the press again once the refusal is lifted, on the same node", async () => {
    const user = userEvent.setup();
    const onSend = vi.fn();
    function Lifting() {
      const [refused, setRefused] = useState(true);
      return (
        <>
          <p id="page-why">{WHY}</p>
          <Button reasonId={refused ? "page-why" : undefined} onClick={onSend}>
            Send
          </Button>
          <Button onClick={() => setRefused(false)}>Connect</Button>
        </>
      );
    }
    render(<Lifting />);
    const send = screen.getByRole("button", { name: "Send" });
    await user.click(screen.getByRole("button", { name: "Connect" }));
    expect(screen.getByRole("button", { name: "Send" })).toBe(send);
    await user.click(send);
    expect(onSend).toHaveBeenCalledOnce();
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("hands the node to a caller's ref while it listens on it", () => {
    const held = { current: null as HTMLButtonElement | null };
    render(
      <Button ref={held} reason={WHY}>
        Send
      </Button>,
    );
    expect(held.current).toBe(screen.getByRole("button", { name: "Send" }));
  });
});
