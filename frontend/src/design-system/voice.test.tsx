/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { VOICE_SIZES, Voice } from "./voice";

afterEach(cleanup);

describe("Voice", () => {
  it("says its words in a paragraph bubble beside a decorative mark", () => {
    render(<Voice>Send the plan first.</Voice>);
    const bubble = screen.getByText("Send the plan first.");
    const voice = bubble.closest("[data-voice]");
    expect(voice?.tagName).toBe("P");
    expect(voice?.getAttribute("data-voice")).toBe("body");
    expect(voice?.hasAttribute("data-continues")).toBe(false);
    expect(
      voice?.querySelector(".voice-avatar")?.getAttribute("aria-hidden"),
    ).toBe("true");
  });

  it("keeps a heading a heading, named by its words alone", () => {
    render(
      <Voice as="h2" size="task" id="task-title">
        Call Anna about the depot plan
      </Voice>,
    );
    const heading = screen.getByRole("heading", {
      level: 2,
      name: "Call Anna about the depot plan",
    });
    expect(heading?.getAttribute("id")).toBe("task-title");
    expect(heading?.getAttribute("data-voice")).toBe("task");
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
  });

  it("names every size it is given", () => {
    render(
      <ul>
        {VOICE_SIZES.map((size) => (
          <Voice key={size} as="li" size={size}>
            {size}
          </Voice>
        ))}
      </ul>,
    );
    for (const size of VOICE_SIZES) {
      expect(
        screen
          .getByText(size)
          .closest("[data-voice]")
          ?.getAttribute("data-voice"),
      ).toBe(size);
    }
  });

  it("marks a bubble another of its message follows, and passes semantics through", () => {
    render(
      <Voice continues aria-label="Margince's reading" data-testid="reading">
        The pilot runs in two depots.
      </Voice>,
    );
    const voice = screen.getByTestId("reading");
    expect(voice?.hasAttribute("data-continues")).toBe(true);
    expect(voice?.getAttribute("aria-label")).toBe("Margince's reading");
  });
});
