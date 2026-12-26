// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { ComboBox } from "../combobox";
import { Select } from "../select";
import { KEY_REACHED, markKeyMoves } from "./keymoves";

const STAGES = ["Lead", "Offer", "Won"];
const marked = () =>
  [...document.querySelectorAll(`[${KEY_REACHED}]`)].map(
    (option) => option.textContent,
  );

const painted = () =>
  new Promise((done) => requestAnimationFrame(() => done(undefined)));

let stop = () => {};
beforeEach(() => {
  stop = markKeyMoves();
});
afterEach(() => {
  stop();
  cleanup();
});

function openSelect() {
  render(
    <Select
      aria-label="Stage"
      value="Lead"
      onChange={() => {}}
      options={STAGES.map((value) => ({ value, label: value }))}
    />,
  );
  screen.getByRole("combobox").focus();
}

describe("the option a reader's keys reached", () => {
  it("is not the one a list marks as it opens", async () => {
    const user = userEvent.setup();
    openSelect();
    await user.keyboard("{ArrowDown}");
    expect(screen.getAllByRole("option")).toHaveLength(3);
    await painted();
    expect(marked()).toEqual([]);
  });

  it("follows the arrows and a typed letter, one option at a time", async () => {
    const user = userEvent.setup();
    openSelect();
    await user.keyboard("{ArrowDown}{ArrowDown}");
    await waitFor(() => expect(marked()).toEqual(["Offer"]));
    await user.keyboard("w");
    await waitFor(() => expect(marked()).toEqual(["Won"]));
  });

  it("stays unmarked where a key moved nothing, and once the pointer moves on", async () => {
    const user = userEvent.setup();
    openSelect();
    await user.keyboard("{ArrowDown}{End}");
    await waitFor(() => expect(marked()).toEqual(["Won"]));
    await user.keyboard("{ArrowDown}");
    await painted();
    expect(marked()).toEqual([]);
    await user.keyboard("{ArrowUp}");
    await waitFor(() => expect(marked()).toEqual(["Offer"]));
    fireEvent.pointerOver(document.body);
    expect(marked()).toEqual([]);
  });

  it("is not found by typing in a text box, only by walking its list", async () => {
    const user = userEvent.setup();
    render(
      <ComboBox
        aria-label="Stage"
        value=""
        onChange={() => {}}
        suggestions={STAGES.map((value) => ({ value }))}
      />,
    );
    await user.type(screen.getByRole("combobox"), "o");
    await painted();
    expect(marked()).toEqual([]);
    await user.keyboard("{ArrowDown}");
    await waitFor(() => expect(marked()).toHaveLength(1));
  });
});
