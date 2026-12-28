/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { describe, expect, it } from "vitest";

import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import {
  AttentionProvider,
  useAttention,
  usePublishScope,
  usePublishSelection,
} from "./attention";

const selected = (n: string) => en["attention.selected"].replace("{n}", n);

function Chrome() {
  const scope = useAttention();
  return <output>{scope?.label}</output>;
}

function List({ count }: Readonly<{ count: number }>) {
  usePublishSelection(count);
  return <p>list</p>;
}

function Screen({ label }: Readonly<{ label: string | null }>) {
  usePublishScope(label);
  return <p>screen</p>;
}

function Toggled({ children }: Readonly<{ children: ReactNode }>) {
  const [mounted, setMounted] = useState(true);
  return (
    <>
      <button type="button" onClick={() => setMounted(false)}>
        Leave
      </button>
      {mounted && children}
    </>
  );
}

function wrap(ui: ReactNode) {
  return (
    <LocaleProvider initial="en">
      <AttentionProvider>
        {ui}
        <Chrome />
      </AttentionProvider>
    </LocaleProvider>
  );
}

const told = () => screen.getByRole("status").textContent;

describe("what a screen tells the chrome about itself", () => {
  it("reports a selection in words, with the count in the reader's notation", () => {
    render(wrap(<List count={1204} />));

    expect(told()).toBe(selected("1,204"));
  });

  it("says nothing while no row is selected", () => {
    render(wrap(<List count={0} />));

    expect(told()).toBe("");
  });

  it("follows the selection as it changes and drops it when cleared", () => {
    const view = render(wrap(<List count={2} />));
    expect(told()).toBe(selected("2"));

    view.rerender(wrap(<List count={3} />));
    expect(told()).toBe(selected("3"));

    view.rerender(wrap(<List count={0} />));
    expect(told()).toBe("");
  });

  it("carries a scope that is not a count, until the screen withdraws it", () => {
    const view = render(wrap(<Screen label="No matches" />));
    expect(told()).toBe("No matches");

    view.rerender(wrap(<Screen label={null} />));
    expect(told()).toBe("");
  });

  it("forgets the scope when the screen that stated it goes away", async () => {
    const user = userEvent.setup();
    render(
      wrap(
        <Toggled>
          <List count={4} />
        </Toggled>,
      ),
    );
    expect(told()).toBe(selected("4"));

    await user.click(screen.getByRole("button", { name: "Leave" }));

    expect(told()).toBe("");
  });

  it("lets a screen publish and the chrome read with nothing connecting them", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider initial="en">
        <Toggled>
          <List count={4} />
        </Toggled>
        <Chrome />
      </LocaleProvider>,
    );
    expect(screen.getByText("list")).toBeTruthy();
    expect(told()).toBe("");

    await user.click(screen.getByRole("button", { name: "Leave" }));

    expect(screen.queryByText("list")).toBeNull();
    expect(told()).toBe("");
  });
});
