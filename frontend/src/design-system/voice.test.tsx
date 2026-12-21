/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Voice } from "./voice";

afterEach(cleanup);

describe("Voice", () => {
  it("says its words in a paragraph note that names Margince aloud", () => {
    render(<Voice>Send the plan first.</Voice>);
    const voice = screen.getByRole("note");
    expect(voice.tagName).toBe("P");
    const speaker = voice.querySelector(".voice-name");
    expect(speaker?.textContent).toBe("Margince");
    expect(speaker?.hasAttribute("aria-hidden")).toBe(false);
    expect(voice.querySelector(".voice-words")?.textContent).toBe(
      "Send the plan first.",
    );
  });

  it("gives a list item, a heading or a span no role and hides its speaker", () => {
    render(
      <ul>
        <Voice as="li">The pilot runs in two depots.</Voice>
      </ul>,
    );
    const item = screen.getByRole("listitem");
    expect(item.hasAttribute("role")).toBe(false);
    expect(item.querySelector(".voice-name")?.getAttribute("aria-hidden")).toBe(
      "true",
    );
    expect(screen.queryByRole("note")).toBeNull();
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

  it("sets its words in a bare span with no role when inline", () => {
    render(
      <a href="#deal">
        <Voice inline data-testid="title">
          Ask for the signed scope
        </Voice>
      </a>,
    );
    const voice = screen.getByTestId("title");
    expect(voice.tagName).toBe("SPAN");
    expect(voice.hasAttribute("data-inline")).toBe(true);
    expect(voice.hasAttribute("role")).toBe(false);
    expect(voice.querySelector(".voice-bubble, .voice-name")).toBeNull();
    expect(screen.getByRole("link").textContent).toContain(
      "Ask for the signed scope",
    );
    expect(screen.getByRole("link").textContent).not.toContain("Margince");
  });

  it("draws a quiet bubble without its speaker line, the speaker still read", () => {
    render(<Voice quiet>Send the plan first.</Voice>);
    const voice = screen.getByRole("note");
    expect(voice.hasAttribute("data-quiet")).toBe(true);
    expect(voice.querySelector(".voice-name")).toBeNull();
    expect(voice.querySelector(".sr-only")?.textContent).toBe("Margince");
  });
});
