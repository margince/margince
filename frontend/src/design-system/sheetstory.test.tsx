/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { SheetStory } from "./sheetstory";

afterEach(cleanup);

const open = <button type="button">Fleet renewal 2027</button>;

describe("the headline", () => {
  it("is an h3 holding the caller's control", () => {
    render(<SheetStory size="secondary" headline={open} />);
    const heading = screen.getByRole("heading", {
      level: 3,
      name: "Fleet renewal 2027",
    });
    expect(heading.querySelector("button")).toBeTruthy();
  });

  it("takes the level the page's outline needs", () => {
    render(<SheetStory size="brief" headline={open} level={4} />);
    expect(screen.getByRole("heading", { level: 4 })).toBeTruthy();
  });
});

it("sets a drop cap on the lead's body and on nothing else", () => {
  const { container } = render(
    <>
      <SheetStory
        size="lead"
        headline={open}
        body="The deal has stood still."
      />
      <SheetStory size="secondary" headline={open} deck="A deck." />
      <SheetStory size="brief" headline={open} deck="A brief." />
    </>,
  );
  const capped = container.querySelectorAll(".sheet-story-dropcap");
  expect(capped).toHaveLength(1);
  expect(capped[0].closest("article")?.getAttribute("data-size")).toBe("lead");
  expect(capped[0].querySelector("p")?.textContent).toBe(
    "The deal has stood still.",
  );
});

it("says lateness in words and keeps the kicker out of the outline", () => {
  render(
    <SheetStory
      size="lead"
      mark="act_now"
      kicker="Act now · Brandt Logistik GmbH"
      headline={open}
      dateline="Due today, 11:00"
      late="2 hours late"
    />,
  );
  expect(screen.getByText("2 hours late")).toBeTruthy();
  expect(screen.getAllByRole("heading")).toHaveLength(1);
  expect(
    screen
      .getByText("Act now · Brandt Logistik GmbH")
      .closest(".sheet-story-kicker")
      ?.querySelector(".state-glyph"),
  ).toBeTruthy();
});

it("sets byline, dateline and lateness on one line, with the verb under it", () => {
  render(
    <SheetStory
      size="secondary"
      headline={open}
      byline="Mira Brandt · email"
      dateline="Due today, 11:00"
      late="2 hours late"
      action={<button type="button">Open →</button>}
    />,
  );
  const line = screen.getByText("Mira Brandt · email").closest("p");
  expect(line?.textContent).toBe(
    "Mira Brandt · emailDue today, 11:002 hours late",
  );
  expect(
    line?.nextElementSibling?.contains(
      screen.getByRole("button", { name: "Open →" }),
    ),
  ).toBe(true);
});

// Nothing moves without a browser, so a finished story leaves at once.
it("leaves the page when its work is finished", () => {
  const { rerender } = render(<SheetStory size="brief" headline={open} />);
  rerender(<SheetStory size="brief" headline={open} finished />);
  expect(screen.queryByRole("heading")).toBeNull();
});
