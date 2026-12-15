// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { Modal } from "./atoms";
import { Heading } from "./heading";

afterEach(cleanup);

function Draft({ unsavedBody }: Readonly<{ unsavedBody?: string }>) {
  return (
    <Modal
      open
      onClose={vi.fn()}
      labelledBy="n"
      intent="drawer"
      unsaved
      unsavedBody={unsavedBody}
    >
      <Heading size="large" id="n">
        Log activity
      </Heading>
    </Modal>
  );
}

const button = (name: string) => screen.queryByRole("button", { name });

describe("the way back out of the discard question", () => {
  it("is Keep editing for a draft the caller did not word", async () => {
    const user = userEvent.setup();
    render(<Draft />);
    await user.keyboard("{Escape}");
    expect(button(englishCopy["unsaved.keepEditing"])).toBeTruthy();
    expect(button(englishCopy["create.cancel"])).toBeNull();
  });

  it("is Cancel, under the caller's words, where the caller names the loss", async () => {
    const user = userEvent.setup();
    render(<Draft unsavedBody="Closing loses the key." />);
    await user.keyboard("{Escape}");
    expect(screen.getByText("Closing loses the key.")).toBeTruthy();
    expect(button(englishCopy["create.cancel"])).toBeTruthy();
    expect(button(englishCopy["unsaved.keepEditing"])).toBeNull();
  });
});
