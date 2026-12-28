/** @vitest-environment happy-dom */
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  type ExoticComponent,
  Fragment,
  type PropsWithChildren,
  StrictMode,
} from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import {
  ACTION_TOAST_MS,
  type Toast,
  type ToastOptions,
  ToastProvider,
  ToastRegion,
  useToast,
} from "./toast";

afterEach(cleanup);

function Hide() {
  const toast = useToast();
  return (
    <Button
      onClick={() => {
        toast.show("Hidden", {
          sticky: true,
          action: { kind: "undo", label: "Undo", onAct: () => undefined },
        });
        toast.show("Not sent.", { tone: "danger", sticky: true });
      }}
    >
      Hide
    </Button>
  );
}

async function hideThenFocusClose() {
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <ToastProvider>
        <Hide />
        <ToastRegion />
      </ToastProvider>
    </LocaleProvider>,
  );
  const hide = screen.getByRole("button", { name: "Hide" });
  await user.click(hide);
  await user.tab();
  expect(document.activeElement).toBe(
    screen.getByRole("button", { name: "Close" }),
  );
  return { user, hide };
}

// The message waiting behind takes its place, and never the focus.
describe("focus after the reader puts a message down", () => {
  const keys = ["{Enter}", "{Escape}"];
  it.each(keys)("goes back where it was on %s", async (key) => {
    const { user, hide } = await hideThenFocusClose();
    await user.keyboard(key);
    expect(screen.getByRole("status").textContent).toContain("Hidden");
    await waitFor(() => expect(document.activeElement).toBe(hide));
  });
});

function controlled(Mode: ExoticComponent<PropsWithChildren> = Fragment) {
  const held: { toast?: Toast } = {};
  function Capture() {
    held.toast = useToast();
    return null;
  }
  render(
    <Mode>
      <LocaleProvider initial="en">
        <ToastProvider>
          <Capture />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </Mode>,
  );
  return (): Toast => {
    if (held.toast === undefined) {
      throw new Error("the toast controls were never rendered");
    }
    return held.toast;
  };
}

// Taking a focused node off the page fires no blur the region hears.
describe("a message withdrawn with focus still in it", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("leaves the next one on its own clock", () => {
    vi.useFakeTimers();
    const toast = controlled();
    act(() => {
      toast().show("Not sent.", { tone: "danger", sticky: true });
      toast().show("Hidden", {
        action: { kind: "undo", label: "Undo", onAct: () => undefined },
      });
    });
    act(() => screen.getByRole("button", { name: "Close" }).focus());
    act(() => toast().dismiss());
    expect(screen.getByRole("status").textContent).toContain("Hidden");
    act(() => {
      vi.advanceTimersByTime(ACTION_TOAST_MS);
    });
    expect(screen.queryByRole("status")).toBeNull();
  });
});

describe("the last message withdrawn with focus still in it", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("leaves a later one on its own clock", () => {
    vi.useFakeTimers();
    const toast = controlled();
    act(() => {
      toast().show("Not sent.", { tone: "danger", sticky: true });
    });
    act(() => screen.getByRole("button", { name: "Close" }).focus());
    act(() => toast().dismiss());
    expect(screen.queryByRole("status")).toBeNull();
    act(() => {
      toast().show("Hidden", {
        action: { kind: "undo", label: "Undo", onAct: () => undefined },
      });
    });
    expect(screen.getByRole("status").textContent).toContain("Hidden");
    act(() => {
      vi.advanceTimersByTime(ACTION_TOAST_MS);
    });
    expect(screen.queryByRole("status")).toBeNull();
  });
});

describe("a message replaced while its Undo has focus", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("holds the new one's clock under StrictMode, until focus leaves it", () => {
    vi.useFakeTimers();
    const toast = controlled(StrictMode);
    const undo: ToastOptions = {
      action: { kind: "undo", label: "Undo", onAct: () => undefined },
    };
    act(() => {
      toast().show("First done", undo);
    });
    act(() => screen.getByRole("button", { name: "Undo" }).focus());
    act(() => {
      toast().show("Second done", undo);
    });
    act(() => {
      vi.advanceTimersByTime(ACTION_TOAST_MS * 2);
    });
    expect(screen.getByRole("status").textContent).toContain("Second done");
    expect(document.activeElement?.textContent).toBe("Undo");

    act(() => screen.getByRole("button", { name: "Undo" }).blur());
    act(() => {
      vi.advanceTimersByTime(ACTION_TOAST_MS);
    });
    expect(screen.queryByRole("status")).toBeNull();
  });
});
