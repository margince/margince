/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { IndexLine } from "./indexline";

afterEach(cleanup);

it("names each pressable entry by its label and count", () => {
  const actNow = vi.fn();
  render(
    <IndexLine
      label="Work by state"
      entries={[
        { key: "act", label: "Act now", count: 5, onPress: actNow },
        { key: "wai", label: "Waiting", count: 4 },
      ]}
      figure="€2.77m in play"
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Act now 5" }));
  expect(actNow).toHaveBeenCalledOnce();
  expect(screen.queryByRole("button", { name: "Waiting 4" })).toBeNull();
  expect(
    screen
      .getAllByRole("listitem")
      .map((entry) => entry.textContent?.replace(/\s+/g, " ").trim()),
  ).toEqual(["Act now 5·", "Waiting 4·", "€2.77m in play"]);
});

it("leaves the dots out of what a screen reader hears", () => {
  const { container } = render(
    <IndexLine
      label="Work by state"
      entries={[
        { key: "act", label: "Act now", count: 5 },
        { key: "wai", label: "Waiting", count: 4 },
      ]}
    />,
  );
  const dots = container.querySelectorAll(".index-line-dot");
  expect(dots).toHaveLength(1);
  expect(dots[0].getAttribute("aria-hidden")).toBe("true");
});

it("follows an entry that names an address", () => {
  render(
    <IndexLine
      label="Work by state"
      entries={[{ key: "rev", label: "Review", count: 2, href: "#/worklist" }]}
    />,
  );
  expect(
    screen.getByRole("link", { name: "Review 2" }).getAttribute("href"),
  ).toContain("worklist");
});

it("prints its scope before the entries and leaves it to the list's name for a screen reader", () => {
  render(
    <IndexLine
      label="Deals by state"
      scope="Your deals"
      entries={[{ key: "act", label: "Act now", count: 5 }]}
    />,
  );
  expect(screen.getByRole("list", { name: "Deals by state" })).toBeTruthy();
  expect(screen.getByText("Your deals:").getAttribute("aria-hidden")).toBe(
    "true",
  );
  expect(screen.getAllByRole("listitem")).toHaveLength(1);
});
