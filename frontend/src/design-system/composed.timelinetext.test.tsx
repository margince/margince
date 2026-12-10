/** @vitest-environment happy-dom */
import { cleanup, render as rtlRender, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { RecordView } from "./recordview";

// How TimelineText draws a body by kind. A note, call, meeting or task is
// markdown whose links show their real address. A mail or a transcript is plain
// text with bare addresses linked.

afterEach(cleanup);

const render = (ui: ReactNode) =>
  rtlRender(<LocaleProvider initial="en">{ui}</LocaleProvider>);

// The words under the clamp, without the Translate press that follows them.
function wordsOf(container: HTMLElement): string | undefined {
  const clamp = container.querySelector(".tl-text-clamp")?.cloneNode(true);
  if (!(clamp instanceof HTMLElement)) return undefined;
  for (const press of clamp.querySelectorAll(".readerrendering__toggle")) {
    press.parentElement?.remove();
  }
  return clamp.textContent?.trimEnd();
}

describe("TimelineText's links in a mail", () => {
  it("takes a balanced parenthesis and leaves the prose's closing one", () => {
    render(
      <RecordView
        identity="r-1"
        name="Acme"
        zone="UTC"
        timeline={[
          {
            id: "a-mail",
            kind: "email",
            title: "Passwort",
            atIso: "2026-07-01T00:00:00Z",
            atPrecision: "instant",
            provenance: { kind: "human" as const, self: true },
            body: "Neu setzen (über https://kunde.de/reset/(abc)) oder HTTPS://kunde.de/hilfe.",
          },
        ]}
      />,
    );
    expect(
      screen.getAllByRole("link").map((a) => a.getAttribute("href")),
    ).toEqual(["https://kunde.de/reset/(abc)", "HTTPS://kunde.de/hilfe"]);
  });
});

describe("TimelineText on a note", () => {
  const row = (
    kind: "note" | "email" | "meeting" | "call",
    body: string,
    transcript?: boolean,
  ) => (
    <RecordView
      identity="r-1"
      name="Acme"
      zone="UTC"
      timeline={[
        {
          id: `a-${kind}`,
          kind,
          title: "Gespräch",
          atIso: "2026-07-01T00:00:00Z",
          atPrecision: "instant",
          provenance: { kind: "human" as const, self: true },
          body,
          transcript,
        },
      ]}
    />
  );

  for (const kind of ["meeting", "call"] as const) {
    it(`draws a ${kind}'s bold and list, with no syntax left`, () => {
      const { container } = render(
        row(kind, "**Summary**\n\n- first point\n- second point"),
      );
      expect(screen.getByText("Summary").tagName).toBe("STRONG");
      expect(
        [...container.querySelectorAll(".tl-text li")].map(
          (li) => li.textContent,
        ),
      ).toEqual(["first point", "second point"]);
      expect(screen.queryByText(/\*\*|^- /)).toBeNull();
    });
  }

  it("leaves a transcript's lines as the text they are", () => {
    const { container } = render(
      row("meeting", "**Anna:** hello\n- Ben: hi", true),
    );
    expect(container.querySelector(".tl-text strong, .tl-text ul")).toBeNull();
    expect(wordsOf(container)).toBe("**Anna:** hello\n- Ben: hi");
  });

  it("draws a note's headings, lists and emphasis", () => {
    const { container } = render(
      row(
        "note",
        "## Summary\n\n- point one\n- point two\n\n**Next:** call back",
      ),
    );
    expect(screen.getByRole("heading", { name: "Summary" })).toBeTruthy();
    const items = [...container.querySelectorAll(".tl-text li")].map(
      (li) => li.textContent,
    );
    expect(items).toEqual(["point one", "point two"]);
    expect(screen.getByText("Next:").tagName).toBe("STRONG");
    expect(screen.queryByText(/##|\*\*/)).toBeNull();
  });

  it("shows raw HTML in a note as the characters it is", () => {
    const { container } = render(
      row("note", '<script>alert(1)</script> <img src=x onerror="alert(2)">'),
    );
    expect(container.querySelector(".tl-text script, .tl-text img")).toBeNull();
    expect(screen.getByText(/<script>alert\(1\)<\/script>/)).toBeTruthy();
  });

  it("keeps a plain note's line breaks and links its bare address", () => {
    const { container } = render(
      row("note", "Rückruf am Dienstag\nAgenda: https://kunde.de/plan"),
    );
    const body = container.querySelector(".tl-text-clamp");
    // The line break is kept as one, so the two lines never run together.
    expect(body?.querySelectorAll("br")).toHaveLength(1);
    expect(wordsOf(container)).toBe(
      "Rückruf am DienstagAgenda: https://kunde.de/plan",
    );
    expect(
      screen.getByRole("link", { name: "https://kunde.de/plan" }),
    ).toBeTruthy();
    expect(
      container.querySelector(".tl-text h1, .tl-text h2, .tl-text ul"),
    ).toBeNull();
  });

  it("shows a note link's real address, never only its label", () => {
    render(row("note", "[Your bank](https://evil.example/login)"));
    expect(screen.getByRole("link").textContent).toBe(
      "https://evil.example/login",
    );
  });

  it("holds a note's block content in block elements, never in a span", () => {
    const { container } = render(
      row("note", "## Summary\n\n- point one\n\nA closing paragraph."),
    );
    const blocks = container.querySelectorAll(".tl-text :is(div, p, ul, h2)");
    expect(blocks.length).toBeGreaterThan(0);
    for (const block of blocks) {
      expect(block.parentElement?.closest("span")).toBeNull();
    }
  });

  it("shows a label that looks like an address as text, then the real one", () => {
    const { container } = render(
      row("note", "[https://trusted.example](https://other.example)"),
    );
    expect(
      screen.getAllByRole("link").map((a) => a.getAttribute("href")),
    ).toEqual(["https://other.example"]);
    expect(wordsOf(container)).toBe(
      "https://trusted.example (https://other.example)",
    );
  });

  it("leaves a mail body's markdown characters as text", () => {
    render(row("email", "## Summary\n\n- point one"));
    expect(screen.queryByRole("heading", { name: "Summary" })).toBeNull();
    expect(screen.getByText(/## Summary/)).toBeTruthy();
  });
});
