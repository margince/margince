/** @vitest-environment happy-dom */
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { Button } from "./atoms";
import { ToastProvider, ToastRegion, useToast } from "./toast";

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
