/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Modal } from "./modal";
import { Voice, VoicePaper } from "./voice";
import { wholeEnd } from "./voiceend";

afterEach(cleanup);

const read = (of: Element | null | undefined) =>
  of?.textContent?.replace(/\s/g, " ");

describe("Voice", () => {
  it("says its words in a paragraph note that names Margince aloud", () => {
    render(<Voice kind="suggestion">Send the plan first.</Voice>);
    const voice = screen.getByRole("note");
    expect(voice.tagName).toBe("P");
    const speaker = voice.querySelector(".voice-name");
    expect(speaker?.textContent).toBe("Suggested");
    expect(speaker?.hasAttribute("aria-hidden")).toBe(false);
    // The chip is the ai Badge itself, so the two looks cannot part.
    expect(speaker?.firstElementChild?.classList.contains("badge-ai")).toBe(
      true,
    );
    expect(read(voice.querySelector(".voice-words"))).toBe(
      "Send the plan first.",
    );
  });

  it("parts the chip's word from the text with a space, read and copied alike", () => {
    render(
      <>
        <Voice kind="insight" data-testid="named">
          The pilot runs in two depots.
        </Voice>
        <Voice kind="insight" quiet data-testid="quiet">
          The pilot runs in two depots.
        </Voice>
        <Voice kind="insight" follows data-testid="follows">
          The pilot runs in two depots.
        </Voice>
      </>,
    );
    const all = (id: string) => read(screen.getByTestId(id));
    expect(all("named")).toBe("Insights The pilot runs in two depots.");
    expect(all("quiet")).toBe("Insights The pilot runs in two depots.");
    expect(all("follows")).toBe("The pilot runs in two depots.");
  });

  it("gives a list item, a heading or a span no role and hides its speaker", () => {
    render(
      <ul>
        <Voice as="li" kind="insight">
          The pilot runs in two depots.
        </Voice>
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
      <Voice as="h2" kind="suggestion" id="task-title">
        Call Anna about the depot plan
      </Voice>,
    );
    const heading = screen.getByRole("heading", {
      level: 2,
      name: wholeEnd("Call Anna about the depot plan"),
    });
    expect(heading?.getAttribute("id")).toBe("task-title");
    expect(heading?.hasAttribute("data-voice")).toBe(true);
  });

  it("sits inside a sentence as a span", () => {
    render(
      <p>
        Listen for{" "}
        <Voice as="span" kind="suggestion">
          a start window
        </Voice>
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
      <Voice
        kind="summary"
        follows
        aria-label="Margince's reading"
        data-testid="reading"
      >
        The pilot runs in two depots.
      </Voice>,
    );
    const voice = screen.getByTestId("reading");
    expect(voice?.hasAttribute("data-follows")).toBe(true);
    expect(voice?.querySelector(".voice-name")).toBeNull();
    expect(voice?.getAttribute("aria-label")).toBe("Margince's reading");
  });

  it("sets the mark, then the words, in a span with no role when inline", () => {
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
    expect(voice.querySelector(".voice-name")).toBeNull();
    const [mark, words] = voice.querySelector(".voice-bubble")?.children ?? [];
    expect(mark?.getAttribute("aria-hidden")).toBe("true");
    expect(read(words)).toBe("Ask for the signed scope");
    expect(
      screen.getByRole("link", { name: wholeEnd("Ask for the signed scope") }),
    ).toBeTruthy();
  });

  it("draws a quiet bubble without its chip, the speaker still read", () => {
    render(
      <Voice kind="suggestion" quiet>
        Send the plan first.
      </Voice>,
    );
    const voice = screen.getByRole("note");
    expect(voice.hasAttribute("data-quiet")).toBe(true);
    expect(voice.querySelector(".voice-name")).toBeNull();
    expect(voice.querySelector(".sr-only")?.textContent).toBe("Suggested");
  });

  it.each([
    ["suggestion", "Suggested"],
    ["summary", "Summary"],
    ["insight", "Insights"],
    ["update", "Update"],
  ] as const)("names a %s on its chip as %s", (kind, label) => {
    render(<Voice kind={kind}>The pilot runs in two depots.</Voice>);
    expect(
      screen.getByRole("note").querySelector(".voice-name")?.textContent,
    ).toBe(label);
  });

  it("keeps a short last word with the one before it, when they are a string", () => {
    render(
      <>
        <Voice inline>Waiting for a first reply.</Voice>
        <Voice inline>
          Waiting for <b>a first reply.</b>
        </Voice>
      </>,
    );
    const [tied, mixed] = document.querySelectorAll(".voice-words");
    expect(tied?.textContent).toBe("Waiting for a first\u00a0reply.");
    expect(mixed?.textContent).toBe("Waiting for a first reply.");
  });

  it("is print on a paper: no chip and no mark, and a dialog keeps the bubble", () => {
    render(
      <VoicePaper>
        <Voice kind="suggestion">Send the plan first.</Voice>
        <Voice inline>Waiting for a reply.</Voice>
        <Modal open onClose={() => {}} intent="form" labelledBy="dialog-title">
          <p id="dialog-title">Details</p>
          <Voice kind="insight" data-testid="in-dialog">
            The pilot runs in two depots.
          </Voice>
        </Modal>
      </VoicePaper>,
    );
    const [note, line] = document.querySelectorAll("[data-paper]");
    expect(note?.querySelector(".voice-name")).toBeNull();
    // A screen reader still hears what the text is.
    expect(note?.querySelector(".sr-only")?.textContent).toBe("Suggested");
    expect(line?.querySelector("svg")).toBeNull();
    const inside = screen.getByTestId("in-dialog");
    expect(inside.hasAttribute("data-paper")).toBe(false);
    expect(inside.querySelector(".voice-name")?.textContent).toBe("Insights");
  });
});
