/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Voice } from "./voice";

afterEach(cleanup);

describe("Voice", () => {
  it("says its words in a paragraph bubble that names Margince, hidden from the name", () => {
    render(<Voice>Send the plan first.</Voice>);
    const words = screen.getByText("Send the plan first.");
    const voice = words.closest("[data-voice]");
    expect(voice?.tagName).toBe("P");
    const speaker = voice?.querySelector(".voice-name");
    expect(speaker?.textContent).toBe("Margince");
    expect(speaker?.getAttribute("aria-hidden")).toBe("true");
  });

  it("keeps a heading a heading, named by its words alone", () => {
    render(
      <Voice as="h2" id="task-title">
        Call Anna about the depot plan
      </Voice>,
    );
    const heading = screen.getByRole("heading", {
      level: 2,
      name: "Call Anna about the depot plan",
    });
    expect(heading?.getAttribute("id")).toBe("task-title");
    expect(heading?.hasAttribute("data-voice")).toBe(true);
  });

  it("sits inside a sentence as a span", () => {
    render(
      <p>
        Listen for <Voice as="span">a start window</Voice>
      </p>,
    );
    const voice = screen.getByText("a start window").closest("[data-voice]");
    expect(voice?.tagName).toBe("SPAN");
    expect(voice?.parentElement?.tagName).toBe("P");
    expect(
      [...(voice?.querySelectorAll("*") ?? [])].every((inside) =>
        ["SPAN", "svg", "path"].includes(inside.tagName),
      ),
    ).toBe(true);
  });

  it("names no speaker on a bubble that follows, and passes semantics through", () => {
    render(
      <Voice follows aria-label="Margince's reading" data-testid="reading">
        The pilot runs in two depots.
      </Voice>,
    );
    const voice = screen.getByTestId("reading");
    expect(voice?.hasAttribute("data-follows")).toBe(true);
    expect(voice?.querySelector(".voice-name")).toBeNull();
    expect(voice?.getAttribute("aria-label")).toBe("Margince's reading");
  });
});
