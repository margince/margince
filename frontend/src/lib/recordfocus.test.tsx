/** @vitest-environment happy-dom */
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { useEffect, useRef } from "react";
import { afterEach, expect, it } from "vitest";
import { useRecordFocus } from "./recordfocus";

function Row({ id }: Readonly<{ id: string }>) {
  const row = useRef<HTMLDivElement>(null);
  useRecordFocus(row, id);
  return (
    <div ref={row} tabIndex={-1} data-testid="row">
      Account
    </div>
  );
}

function OpenDialog() {
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => button.current?.focus(), []);
  return (
    <div role="dialog" aria-modal="true" aria-label="Add customer channel">
      <button ref={button} type="button">
        Cancel
      </button>
    </div>
  );
}

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

it("brings the named row into focus when nothing else holds it", async () => {
  window.location.hash = "#/settings/integrations/telegram?record=acct-1";
  render(<Row id="acct-1" />);
  await waitFor(() =>
    expect(document.activeElement).toBe(screen.getByTestId("row")),
  );
});

it("leaves focus in a dialog the reader opened before the named row loaded", async () => {
  window.location.hash = "#/settings/integrations/telegram?record=acct-1";
  const { rerender } = render(<OpenDialog />);
  const cancel = screen.getByRole("button", { name: "Cancel" });
  await waitFor(() => expect(document.activeElement).toBe(cancel));
  rerender(
    <>
      <OpenDialog />
      <Row id="acct-1" />
    </>,
  );
  await screen.findByTestId("row");
  expect(document.activeElement).toBe(cancel);
});
