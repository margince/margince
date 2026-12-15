/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { Masthead } from "./masthead";

afterEach(cleanup);

it("names the page by its nameplate and adds no heading for the sub-line", () => {
  render(
    <Masthead
      earStart="Tuesday, 15 December 2026"
      name="The Margince Daily"
      sub="Good morning, Demo. 10 deals need you."
      actions={<button type="button">Work through</button>}
    />,
  );
  expect(screen.getAllByRole("heading")).toEqual([
    screen.getByRole("heading", { level: 1, name: "The Margince Daily" }),
  ]);
  expect(
    screen.getByText("Good morning, Demo. 10 deals need you.").tagName,
  ).toBe("P");
  expect(screen.getByRole("button", { name: "Work through" })).toBeTruthy();
});

it("draws no ear and no foot when the caller gives none", () => {
  const { container } = render(<Masthead name="The Margince Weekly" />);
  expect(container.querySelector(".masthead-ear")).toBeNull();
  expect(container.querySelector(".masthead-foot")).toBeNull();
});

it("keeps its one h1 on the folio line of a compact edition", () => {
  const { container } = render(
    <Masthead
      compact
      earStart="Tuesday 15 December"
      name="The Margince Daily"
    />,
  );
  const name = screen.getByRole("heading", {
    level: 1,
    name: "The Margince Daily",
  });
  expect(container.querySelector(".masthead-ear")?.contains(name)).toBe(true);
  expect(screen.getAllByRole("heading")).toHaveLength(1);
});
