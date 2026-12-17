// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { type Locale, LocaleProvider } from "../i18n";
import { AvatarStack } from "./avatarstack";

afterEach(cleanup);

const faces = (count: number) =>
  Array.from({ length: count }, (_, index) => ({
    name: `Member ${index + 1}`,
    identity: `u-${index + 1}`,
  }));

function renderStack(count: number, locale: Locale = "en") {
  return render(
    <LocaleProvider initial={locale}>
      <AvatarStack contacts={faces(count)} max={3} />
    </LocaleProvider>,
  );
}

describe("AvatarStack", () => {
  it("draws a remainder up to 99 as it is, for the eye and the ear alike", () => {
    const { container } = renderStack(102);
    const more = screen.getByText("+99");
    expect(more).not.toHaveAttribute("aria-hidden");
    expect(container.querySelector(".sr-only")).toBeNull();
  });

  it("stops the drawn remainder at 99+ and gives a screen reader the whole count", () => {
    renderStack(1234);
    expect(screen.getByText("99+")).toHaveAttribute("aria-hidden", "true");
    expect(screen.getByText("+1,231")).toHaveClass("sr-only");
  });

  it("writes the whole count in the reader's own digits", () => {
    renderStack(1234, "de");
    expect(screen.getByText("99+")).toHaveAttribute("aria-hidden", "true");
    expect(screen.getByText("+1.231")).toHaveClass("sr-only");
  });
});
