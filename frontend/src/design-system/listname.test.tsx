// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Badge } from "./atoms";
import { ListName } from "./listname";

afterEach(cleanup);

describe("a record's name in its list", () => {
  it("leads with the chip of the record's kind and holds the name in full on hover", () => {
    const { container } = render(
      <ListName kind="project" identity="p-1" name="Harbour rollout" />,
    );
    const chip = container.querySelector(".avatar");
    expect(chip).toHaveAttribute("data-shape", "hexagon");
    // The name beside it says who this is, so the initials are not read too.
    expect(chip).toHaveAttribute("aria-hidden", "true");
    const name = screen.getByText("Harbour rollout");
    expect(name.tagName).toBe("STRONG");
    expect(name).toHaveAttribute("title", "Harbour rollout");
  });

  it("draws the marks after the name, outside what is cut short", () => {
    const { container } = render(
      <ListName kind="deal" identity="d-1" name="Fleet retrofit">
        <Badge job="status">Archived</Badge>
      </ListName>,
    );
    const row = container.firstElementChild;
    expect(row?.lastElementChild).toHaveTextContent("Archived");
    expect(screen.getByText("Fleet retrofit").parentElement).toBe(row);
  });

  it("reads a caption with the name, in the part that is cut short", () => {
    render(
      <ListName
        kind="human"
        identity="c-1"
        name="Anna Weber"
        caption="Head of IT"
      />,
    );
    const name = screen.getByText("Anna Weber");
    expect(name.parentElement).toHaveTextContent("Anna Weber · Head of IT");
  });

  it("shows the list's words for a record with no name, and draws no letters", () => {
    const { container } = render(
      <ListName kind="lead" identity="l-1" name="" unnamed="Unnamed lead" />,
    );
    expect(screen.getByText("Unnamed lead")).toHaveAttribute(
      "title",
      "Unnamed lead",
    );
    expect(container.querySelector(".avatar")).toBeEmptyDOMElement();
  });
});
