/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { SheetSection } from "./sheetsection";

afterEach(cleanup);

it("is a region named by its h2, with its verb outside the name", () => {
  render(
    <SheetSection
      title="Your tasks"
      action={<button type="button">All tasks</button>}
    >
      <p>Send the signed NDA</p>
    </SheetSection>,
  );
  const heading = screen.getByRole("heading", { level: 2, name: "Your tasks" });
  expect(screen.getByRole("region", { name: "Your tasks" })).toBeTruthy();
  expect(
    heading.contains(screen.getByRole("button", { name: "All tasks" })),
  ).toBe(false);
});

it("draws no box around its body", () => {
  const { container } = render(
    <SheetSection title="Payments">
      <p>Kessler AG · €12,400</p>
    </SheetSection>,
  );
  expect(container.querySelector(".card")).toBeNull();
  expect(container.querySelector(".sheet-section-body")?.textContent).toBe(
    "Kessler AG · €12,400",
  );
});
