/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useRef, useState } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { Button, Modal } from "./atoms";
import { Heading } from "./heading";
import { holdExits, watchHiding } from "./presence-testing";

// The exit is held, so a closed dialog's overlay is still mounted, inert and
// hidden, when each case asks where focus went.
let exits: ReturnType<typeof holdExits>;
let hiding: ReturnType<typeof watchHiding>;

beforeEach(() => {
  exits = holdExits();
  hiding = watchHiding();
});

afterEach(() => {
  cleanup();
  hiding.restore();
  exits.mockRestore();
});

function overlayOf(name: string): Element {
  const found = document.getElementById(name)?.closest(".overlay");
  if (!found) throw new Error(`no dialog headed ${name} is on the page`);
  return found;
}

function LogActivity({ named }: Readonly<{ named?: boolean }>) {
  const [open, setOpen] = useState(false);
  const row = useRef<HTMLButtonElement>(null);
  return (
    <>
      <Button onClick={() => setOpen(true)}>Open</Button>
      <button type="button" ref={row}>
        The new row
      </button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy="log"
        intent="form"
        returnFocusTo={named ? () => row.current : undefined}
      >
        <Heading size="large" id="log">
          Log activity
        </Heading>
        <Button onClick={() => setOpen(false)}>Save</Button>
      </Modal>
    </>
  );
}

function OpenerInInertPage() {
  const [open, setOpen] = useState(false);
  const [locked, setLocked] = useState(false);
  return (
    <>
      <div inert={locked}>
        <Button onClick={() => setOpen(true)}>Open</Button>
      </div>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy="lock"
        intent="form"
      >
        <Heading size="large" id="lock">
          Lock the page
        </Heading>
        <Button
          onClick={() => {
            setLocked(true);
            setOpen(false);
          }}
        >
          Lock and close
        </Button>
      </Modal>
    </>
  );
}

describe("a dialog hands focus back before it hides its overlay", () => {
  it("returns focus to the opener", async () => {
    const user = userEvent.setup();
    render(<LogActivity />);
    const opener = screen.getByRole("button", { name: "Open" });
    await user.click(opener);
    await user.click(screen.getByRole("button", { name: "Save" }));

    hiding.expectHiddenAfterFocusLeft(overlayOf("log"));
    expect(document.activeElement).toBe(opener);
  });

  it("goes straight to the target the caller names, never via the opener", async () => {
    const user = userEvent.setup();
    render(<LogActivity named />);
    const opener = screen.getByRole("button", { name: "Open" });
    await user.click(opener);
    const focused: EventTarget[] = [];
    const record = (event: FocusEvent) => {
      if (event.target) focused.push(event.target);
    };
    document.addEventListener("focusin", record);
    try {
      await user.keyboard("{Escape}");
    } finally {
      document.removeEventListener("focusin", record);
    }

    hiding.expectHiddenAfterFocusLeft(overlayOf("log"));
    const row = screen.getByRole("button", { name: "The new row" });
    expect(document.activeElement).toBe(row);
    expect(focused).toContain(row);
    expect(focused).not.toContain(opener);
  });

  it("drops focus rather than hand it to an opener the page made inert", async () => {
    const user = userEvent.setup();
    render(<OpenerInInertPage />);
    const opener = screen.getByRole("button", { name: "Open" });
    await user.click(opener);
    await user.click(screen.getByRole("button", { name: "Lock and close" }));

    hiding.expectHiddenAfterFocusLeft(overlayOf("lock"));
    expect(opener.closest("[inert]")).not.toBeNull();
    expect(document.activeElement).toBe(document.body);
  });
});

// A page part that closes behind the dialog opened from it, as a record's head
// does when Back changes the tab under an open dialog.
function OpenerInFoldingPart({ named }: Readonly<{ named?: boolean }>) {
  const [open, setOpen] = useState(false);
  const [folded, setFolded] = useState(false);
  const row = useRef<HTMLButtonElement>(null);
  return (
    <>
      <button type="button" aria-expanded={!folded} aria-controls="part">
        All details
      </button>
      <button type="button" ref={row}>
        The new row
      </button>
      <div id="part" hidden={folded}>
        <Button onClick={() => setOpen(true)}>Edit</Button>
      </div>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy="edit"
        intent="form"
        returnFocusTo={named ? () => row.current : undefined}
      >
        <Heading size="large" id="edit">
          Edit the part
        </Heading>
        <Button onClick={() => setFolded(true)}>Fold the page</Button>
      </Modal>
    </>
  );
}

describe("a dialog whose opener's part closed behind it", () => {
  for (const [target, named] of [
    ["All details", false],
    ["The new row", true],
  ] as const) {
    it(`hands focus to "${target}"${named ? ", which the caller names" : ""}`, async () => {
      const user = userEvent.setup();
      render(<OpenerInFoldingPart named={named} />);
      await user.click(screen.getByRole("button", { name: "Edit" }));
      await user.click(screen.getByRole("button", { name: "Fold the page" }));
      await user.keyboard("{Escape}");

      hiding.expectHiddenAfterFocusLeft(overlayOf("edit"));
      expect(document.activeElement).toBe(
        screen.getByRole("button", { name: target }),
      );
    });
  }
});

function NamedTargetHidden() {
  const [open, setOpen] = useState(false);
  const row = useRef<HTMLButtonElement>(null);
  return (
    <>
      <Button onClick={() => setOpen(true)}>Edit</Button>
      <div hidden>
        <button type="button" ref={row}>
          The new row
        </button>
      </div>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy="edit"
        intent="form"
        returnFocusTo={() => row.current}
      >
        <Heading size="large" id="edit">
          Edit
        </Heading>
      </Modal>
    </>
  );
}

it("returns focus to the opener when the target the caller names is hidden and nothing opens it", async () => {
  const user = userEvent.setup();
  render(<NamedTargetHidden />);
  const opener = screen.getByRole("button", { name: "Edit" });
  await user.click(opener);
  await user.keyboard("{Escape}");
  expect(document.activeElement).toBe(opener);
});

function NoteInsideDeal() {
  const [deal, setDeal] = useState(false);
  const [note, setNote] = useState(false);
  const closeBoth = () => {
    setNote(false);
    setDeal(false);
  };
  return (
    <>
      <Button onClick={() => setDeal(true)}>Open deal</Button>
      <Modal
        open={deal}
        onClose={() => setDeal(false)}
        labelledBy="deal"
        intent="form"
      >
        <Heading size="large" id="deal">
          Deal
        </Heading>
        <Button onClick={() => setNote(true)}>Add a note</Button>
      </Modal>
      <Modal
        open={note}
        onClose={() => setNote(false)}
        labelledBy="note"
        intent="form"
      >
        <Heading size="large" id="note">
          Note
        </Heading>
        <Button onClick={() => setNote(false)}>Done</Button>
        <Button onClick={closeBoth}>Close the deal too</Button>
      </Modal>
    </>
  );
}

describe("a dialog opened from inside another", () => {
  it("returns focus into the dialog beneath, which stays live", async () => {
    const user = userEvent.setup();
    render(<NoteInsideDeal />);
    await user.click(screen.getByRole("button", { name: "Open deal" }));
    const addNote = screen.getByRole("button", { name: "Add a note" });
    await user.click(addNote);
    await user.click(screen.getByRole("button", { name: "Done" }));

    hiding.expectHiddenAfterFocusLeft(overlayOf("note"));
    expect(document.activeElement).toBe(addNote);
    const beneath = overlayOf("deal");
    expect(beneath.hasAttribute("aria-hidden")).toBe(false);
    expect(beneath.hasAttribute("inert")).toBe(false);
    expect(screen.getByRole("dialog", { name: "Deal" })).toBeDefined();
  });

  it("drops focus when its opener's dialog closes in the same commit", async () => {
    const user = userEvent.setup();
    render(<NoteInsideDeal />);
    const openDeal = screen.getByRole("button", { name: "Open deal" });
    await user.click(openDeal);
    await user.click(screen.getByRole("button", { name: "Add a note" }));
    await user.click(
      screen.getByRole("button", { name: "Close the deal too" }),
    );

    hiding.expectHiddenAfterFocusLeft(overlayOf("note"));
    hiding.expectHiddenAfterFocusLeft(overlayOf("deal"));
    expect(document.activeElement).toBe(openDeal);
  });
});
