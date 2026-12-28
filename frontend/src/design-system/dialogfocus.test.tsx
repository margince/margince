/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useEffect, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { Button, Modal } from "./atoms";
import { ConfirmModal } from "./confirmmodal";
import { Heading } from "./heading";
import { holdExits } from "./presence-testing";
import {
  type ToastOptions,
  ToastProvider,
  ToastRegion,
  useToast,
} from "./toast";

// A confirmation raised over a drawer stays painted while its exit plays. The
// keyboard is the drawer's from the moment the reader dismisses it, not from
// the moment the animation ends.

afterEach(cleanup);

// An exit that never ends, so every assertion below runs mid-exit.
beforeEach(() => {
  const exits = holdExits();
  return () => exits.mockRestore();
});

function DrawerWithConfirm({ onClose }: Readonly<{ onClose: () => void }>) {
  const [confirming, setConfirming] = useState(false);
  return (
    <Modal open onClose={onClose} labelledBy="links" intent="drawer">
      <Heading size="large" id="links">
        Shared links
      </Heading>
      <Button onClick={() => setConfirming(true)}>End link</Button>
      <Button>Copy link</Button>
      <ConfirmModal
        open={confirming}
        onClose={() => setConfirming(false)}
        title="End this link?"
        confirmLabel="End"
        onConfirm={() => setConfirming(false)}
      >
        <p>Anyone holding it loses access.</p>
      </ConfirmModal>
    </Modal>
  );
}

/** Opens the confirmation and dismisses it, leaving it mid-exit. */
async function dismissConfirmation() {
  const onClose = vi.fn();
  const user = userEvent.setup();
  render(<DrawerWithConfirm onClose={onClose} />);
  await user.click(screen.getByRole("button", { name: "End link" }));
  expect(screen.getByRole("dialog", { name: "End this link?" })).toBeTruthy();
  await user.keyboard("{Escape}");

  const leaving = document.querySelectorAll(".overlay")[1];
  expect(leaving?.getAttribute("data-state")).toBe("closing");
  expect(leaving?.hasAttribute("inert")).toBe(true);
  expect(onClose).not.toHaveBeenCalled();
  return { onClose, user };
}

describe("a dialog on its way out hands the keyboard to the one below", () => {
  it("lets Escape close the drawer while the confirmation is still leaving", async () => {
    const { onClose, user } = await dismissConfirmation();
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("keeps Tab inside the drawer while the confirmation is still leaving", async () => {
    const { user } = await dismissConfirmation();
    const drawer = screen.getByRole("dialog", {
      name: englishCopy["analytics.share.listOpen"],
    });
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "End link" }),
    );
    await user.keyboard("{Shift>}{Tab}{/Shift}");
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Close" }),
    );
    expect(drawer.contains(document.activeElement)).toBe(true);
  });
});

describe("Tab from the dialog box itself", () => {
  function Bare() {
    return (
      <Modal open onClose={() => undefined} labelledBy="bare" intent="form">
        <Heading size="large" id="bare">
          Task
        </Heading>
        <Button>Done</Button>
        <Button>Snooze</Button>
      </Modal>
    );
  }

  async function focusedBox() {
    const user = userEvent.setup();
    render(
      <>
        <button type="button">Behind</button>
        <Bare />
      </>,
    );
    const box = screen.getByRole("dialog", { name: "Task" });
    box.focus();
    expect(document.activeElement).toBe(box);
    return { user, box };
  }

  it("wraps Shift+Tab to the last stop rather than leaving", async () => {
    const { user, box } = await focusedBox();
    await user.keyboard("{Shift>}{Tab}{/Shift}");
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Close" }),
    );
    expect(box.contains(document.activeElement)).toBe(true);
  });

  it("moves Tab to the first stop", async () => {
    const { user } = await focusedBox();
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Done" }),
    );
  });

  it("wraps Shift+Tab from a title no Tab reaches, before the first stop", async () => {
    const user = userEvent.setup();
    render(
      <>
        <button type="button">Behind</button>
        <Modal open onClose={() => undefined} labelledBy="titled" intent="form">
          <Heading size="large" id="titled" tabIndex={-1}>
            Task
          </Heading>
          <Button>Done</Button>
        </Modal>
      </>,
    );
    screen.getByRole("heading", { name: "Task" }).focus();
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Close" }),
    );
  });
});

describe("Tab between a dialog and the toast above it", () => {
  const UNDO: ToastOptions = {
    sticky: true,
    action: { kind: "undo", label: "Undo", onAct: () => undefined },
  };
  const REFUSAL: ToastOptions = { tone: "danger", sticky: true };

  function Shown({ options }: Readonly<{ options: ToastOptions }>) {
    const toast = useToast();
    useEffect(() => {
      toast.show("Hidden", options);
    }, [toast, options]);
    return null;
  }

  function withToast(dialogs: ReactNode, options = UNDO) {
    render(
      <LocaleProvider initial="en">
        <ToastProvider>
          <button type="button">Behind</button>
          {dialogs}
          <Shown options={options} />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>,
    );
    const toast = within(screen.getByRole("status"));
    return {
      user: userEvent.setup(),
      undo: toast.queryByRole("button", { name: "Undo" }),
      putDown: toast.getByRole("button", { name: "Close" }),
    };
  }

  const task = (onClose = () => {}) => (
    <Modal open onClose={onClose} labelledBy="task" intent="form">
      <Heading size="large" id="task">
        Task
      </Heading>
      <Button>Done</Button>
      <Button>Snooze</Button>
    </Modal>
  );
  const inTask = (name: string) =>
    within(screen.getByRole("dialog", { name: "Task" })).getByRole("button", {
      name,
    });

  it("goes from the last stop through the toast to the first one", async () => {
    const { user, undo, putDown } = withToast(task());
    inTask("Close").focus();
    await user.tab();
    expect(document.activeElement).toBe(undo);
    await user.tab();
    expect(document.activeElement).toBe(putDown);
    await user.tab();
    expect(document.activeElement).toBe(inTask("Done"));
  });

  it("goes back the same way with Shift+Tab", async () => {
    const { user, undo, putDown } = withToast(task());
    inTask("Done").focus();
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(putDown);
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(undo);
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(inTask("Close"));
  });

  it("stops on a toast's one control in both directions", async () => {
    const { user, putDown } = withToast(task(), REFUSAL);
    inTask("Close").focus();
    await user.tab();
    expect(document.activeElement).toBe(putDown);
    await user.tab();
    expect(document.activeElement).toBe(inTask("Done"));
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(putDown);
    await user.tab({ shift: true });
    expect(document.activeElement).toBe(inTask("Close"));
  });

  it("comes back to the dialog on top, never to one beneath it", async () => {
    const { user, putDown } = withToast(
      <>
        {task()}
        <ConfirmModal
          open
          onClose={() => undefined}
          title="End this link?"
          confirmLabel="End"
          onConfirm={() => undefined}
        >
          <p>Anyone holding it loses access.</p>
        </ConfirmModal>
      </>,
    );
    putDown.focus();
    await user.tab();
    expect(
      screen
        .getByRole("dialog", { name: "End this link?" })
        .contains(document.activeElement),
    ).toBe(true);
  });

  it("puts down the toast alone on Escape, and focus returns to the dialog", async () => {
    const onClose = vi.fn();
    const { user, undo } = withToast(task(onClose));
    inTask("Close").focus();
    await user.tab();
    expect(document.activeElement).toBe(undo);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("status")).toBeNull();
    expect(onClose).not.toHaveBeenCalled();
    await waitFor(() => expect(document.activeElement).toBe(inTask("Close")));
  });
});
