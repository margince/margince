// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  Markdown,
  type MarkdownHighlightOutcome,
  NoteMarkdown,
} from "./markdown";

afterEach(cleanup);

/** Everything the reader can actually see, which is what the security
 *  assertions are about: not whether a payload was parsed, but whether it ends
 *  up on the page as text. */
function visibleText(container: HTMLElement): string {
  return container.textContent ?? "";
}

describe("the syntax the shipped handbook uses", () => {
  it("renders ATX headings at their own level", () => {
    render(<Markdown source={"# Title\n\n## Section\n\n### Detail"} />);
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Title",
    );
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent(
      "Section",
    );
    expect(screen.getByRole("heading", { level: 3 })).toHaveTextContent(
      "Detail",
    );
  });

  it("joins a wrapped paragraph and separates a blank-line break", () => {
    const { container } = render(
      <Markdown source={"One line\nand its wrap.\n\nA second paragraph."} />,
    );
    const paragraphs = container.querySelectorAll("p");
    expect(paragraphs).toHaveLength(2);
    expect(paragraphs[0].textContent).toBe("One line\nand its wrap.");
    expect(paragraphs[1].textContent).toBe("A second paragraph.");
  });

  it("renders bold, italic and inline code as their own elements", () => {
    const { container } = render(
      <Markdown source="A **stage** carries a *semantic* and a `win_probability`." />,
    );
    expect(container.querySelector("strong")).toHaveTextContent("stage");
    expect(container.querySelector("em")).toHaveTextContent("semantic");
    expect(container.querySelector("code")).toHaveTextContent(
      "win_probability",
    );
  });

  it("renders a fenced block verbatim, newlines and markup characters kept", () => {
    const { container } = render(
      <Markdown source={"```sh\nmake dev  # **not** bold\n```"} />,
    );
    const pre = container.querySelector("pre");
    expect(pre?.textContent).toBe("make dev  # **not** bold");
    expect(pre?.querySelector("strong")).toBeNull();
  });

  it("reads a line opening with a code span as prose, not a fence", () => {
    const { container } = render(
      <Markdown source={"```a``b``` after\n\nKeep this.\n\n```sh\nx\n```"} />,
    );
    expect(container.querySelector("p code")?.textContent).toBe("a``b");
    expect(container.querySelectorAll("p")[1]).toHaveTextContent("Keep this.");
    expect(container.querySelector("pre")?.textContent).toBe("x");
  });

  it.each([
    ["backticks", "````sh\nx\n```\n````\nafter", "x\n```"],
    ["tildes", "~~~~\nx\n~~~\n~~~~~\nafter", "x\n~~~"],
    ["the other character", "~~~\nx\n```\n~~~\nafter", "x\n```"],
  ])(
    "closes a fence of %s only on a run as long as its opener",
    (_, source, code) => {
      const { container } = render(<Markdown source={source} />);
      expect(container.querySelector("pre")?.textContent).toBe(code);
      expect(container.querySelector("p")).toHaveTextContent("after");
    },
  );

  it("renders unordered and ordered lists as their own kind", () => {
    const { container } = render(
      <Markdown source={"- a name\n- a position\n\n1. first\n2. second"} />,
    );
    expect(container.querySelectorAll("ul li")).toHaveLength(2);
    expect(container.querySelectorAll("ol li")).toHaveLength(2);
    expect(container.querySelectorAll("ol li")[1]).toHaveTextContent("second");
  });

  it("carries a wrapped list item into the item above it", () => {
    const { container } = render(
      <Markdown source={"- a **name** — yours\n  to choose\n- a position"} />,
    );
    const items = container.querySelectorAll("li");
    expect(items).toHaveLength(2);
    expect(items[0].textContent).toContain("to choose");
  });

  it("renders a blockquote, with the blocks inside it", () => {
    const { container } = render(
      <Markdown source={"> Only a human can.\n>\n> - never an agent"} />,
    );
    const quote = container.querySelector("blockquote");
    expect(quote?.querySelector("p")).toHaveTextContent("Only a human can.");
    expect(quote?.querySelector("li")).toHaveTextContent("never an agent");
  });

  it("renders a GFM table with its header row", () => {
    render(
      <Markdown
        source={[
          "| Stage | Semantic |",
          "|---|---|",
          "| Qualified | Open |",
          "| Won | Won |",
        ].join("\n")}
      />,
    );
    expect(screen.getAllByRole("columnheader")).toHaveLength(2);
    expect(screen.getAllByRole("row")).toHaveLength(3);
    expect(screen.getByRole("cell", { name: "Qualified" })).toBeInTheDocument();
  });

  it("renders a horizontal rule as a separator", () => {
    const { container } = render(
      <Markdown source={"before\n\n---\n\nafter"} />,
    );
    expect(container.querySelector("hr")).toBeInTheDocument();
  });

  // Not dropped and not raw: the failure this asks about is a document form
  // nobody taught the reader, and the honest answer is the author's own line.
  it("shows syntax it does not support as the plain text it is", () => {
    render(
      <Markdown source={"Setext\n======\n\n- [ ] a task nobody models"} />,
    );
    expect(screen.getByText(/Setext/)).toBeInTheDocument();
    expect(screen.getByText(/a task nobody models/)).toBeInTheDocument();
  });

  // Every plain handbook page opens with a `<!-- prose:plain -->` marker; no
  // reader of Markdown shows a comment line, so a cited page must not either.
  it("shows nothing for a line that is only a comment", () => {
    const { container } = render(
      <Markdown
        source={"<!-- prose:plain -->\n# Title\n\ntext <!-- kept -->"}
      />,
    );
    expect(container.textContent).not.toContain("prose:plain");
    expect(screen.getByText(/text <!-- kept -->/)).toBeInTheDocument();
  });
});

describe("an ordered list's numbering", () => {
  it("starts from the number its source was written from", () => {
    const { container } = render(<Markdown source={"5. Fifth\n6. Sixth"} />);
    expect(container.querySelector("ol")?.getAttribute("start")).toBe("5");
  });

  it("carries no start when the list begins at one", () => {
    const { container } = render(<Markdown source={"1. First\n2. Second"} />);
    expect(container.querySelector("ol")?.hasAttribute("start")).toBe(false);
  });
});

describe("a link is only a link when its scheme is one we allow", () => {
  it("renders an http link, opening it away from the answer", () => {
    render(<Markdown source="See [the docs](https://example.com/a)." />);
    const link = screen.getByRole("link", { name: "the docs" });
    expect(link).toHaveAttribute("href", "https://example.com/a");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("renders a mailto link in place", () => {
    render(<Markdown source="[write](mailto:a@example.com)" />);
    const link = screen.getByRole("link", { name: "write" });
    expect(link).toHaveAttribute("href", "mailto:a@example.com");
    expect(link).not.toHaveAttribute("target");
  });

  // The handbook links its own pages, and this app has no resolver for one:
  // `#filing` swaps the address for a not-found route and takes the Ask dialog
  // down with it, `capture.md#filing` leaves the SPA on a full load. Either way
  // the reader loses the answer AND the document they were checking.
  it.each(["capture.md#filing", "#filing", "../records.md"])(
    "leaves %s as its label, because nothing here can resolve it",
    (href) => {
      render(<Markdown source={`[read](${href})`} />);
      expect(screen.queryByRole("link")).toBeNull();
      expect(screen.getByText("read")).toBeInTheDocument();
    },
  );

  // The defect this primitive exists to make impossible: a corpus document is
  // customer-uploaded, so its hrefs are an attacker's text.
  it.each([
    ["javascript", "javascript:alert(1)"],
    ["data", "data:text/html;base64,PHNjcmlwdD4="],
    ["vbscript", "vbscript:msgbox(1)"],
    ["cased javascript", "JaVaScRiPt:alert(1)"],
    ["null-byte javascript", "java\u0000script:alert(1)"],
    ["protocol-relative", "//evil.example.com"],
  ])("refuses a %s href and leaves inert text", (_name, href) => {
    const { container } = render(<Markdown source={`[press me](${href})`} />);
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByText("press me")).toBeInTheDocument();
    // The payload does not survive as copyable text beside the words it hid
    // behind, either.
    expect(visibleText(container)).not.toContain("alert");
    expect(visibleText(container)).not.toContain("base64");
  });

  it("is not a link at all when whitespace splits the destination", () => {
    // A browser would strip the tab and navigate; no markdown reader makes this
    // a link, so the safest reading is the one that never builds an anchor.
    render(<Markdown source={"[press me](java\tscript:alert)"} />);
    expect(screen.queryByRole("link")).toBeNull();
  });
});

describe("nothing in the source becomes markup", () => {
  it("shows a script tag as text and never as an element", () => {
    const { container } = render(
      <Markdown
        source={"Before\n\n<script>window.stolen = 1;</script>\n\nAfter"}
      />,
    );
    expect(container.querySelector("script")).toBeNull();
    expect(
      screen.getByText(/<script>window\.stolen = 1;<\/script>/),
    ).toBeInTheDocument();
  });

  it("shows an onerror image as text and never as an element", () => {
    const { container } = render(
      <Markdown source={'<img src=x onerror="window.stolen = 1">'} />,
    );
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByText(/onerror/)).toBeInTheDocument();
  });

  it("shows a raw HTML block as text and never as elements", () => {
    const { container } = render(
      <Markdown source={"<div class='x'><b>bold?</b></div>"} />,
    );
    expect(container.querySelector("div.x")).toBeNull();
    expect(container.querySelector("b")).toBeNull();
    expect(visibleText(container)).toContain("<b>bold?</b>");
  });

  it("shows an html entity as the characters the author typed", () => {
    // Nothing here decodes entities, which is what keeps `&#106;avascript:`
    // from becoming a scheme after the allowlist has already read the href.
    // A JS string, not a JSX attribute: JSX decodes entities in an attribute
    // literal, so the attribute form would hand the component `<script>` and
    // quietly test something else.
    render(<Markdown source={"&lt;script&gt; &#106;avascript:"} />);
    expect(
      screen.getByText("&lt;script&gt; &#106;avascript:"),
    ).toBeInTheDocument();
  });
});

describe("an uploaded document cannot take the reader's tab or origin", () => {
  // A corpus holds files a tenant member uploads, and this parser runs
  // SYNCHRONOUSLY inside render. The first version located a code span's close
  // with a backreference, so a line of unclosed backticks made the engine retry
  // every prefix at every offset: 8,000 of them held the main thread for five
  // seconds, and nothing downstream has a timeout to save the tab.
  it("reads a long run of unclosed backticks in linear time", () => {
    const hostile = `a${"`".repeat(8000)}${"x".repeat(8000)}`;
    const started = performance.now();
    render(<Markdown source={hostile} />);
    expect(performance.now() - started).toBeLessThan(1000);
  });

  it("still reads a code span, and the longer run that is not its close", () => {
    const { container } = render(<Markdown source="a `b` c ``d`` e" />);
    expect(
      [...container.querySelectorAll("code")].map((el) => el.textContent),
    ).toEqual(["b", "d"]);
  });

  // The WHATWG parser treats a backslash as a slash for a special scheme, so
  // each of these resolves to ANOTHER ORIGIN while reading as a relative path —
  // and a relative path is drawn without the new tab that marks a link as
  // leaving. The `//` spelling was refused from the start; its siblings were not.
  it.each([
    "\\\\evil.example/login",
    "/\\evil.example/login",
    "\\/evil.example/login",
    "//evil.example/login",
  ])("refuses %s, which resolves off-origin", (href) => {
    const { container } = render(<Markdown source={`[Reset it](${href})`} />);
    expect(container.querySelector("a")).toBeNull();
    expect(container.textContent).toContain("Reset it");
  });
});

describe("the highlight has three outcomes and says which", () => {
  let scrolled: HTMLElement[];

  beforeEach(() => {
    scrolled = [];
    vi.spyOn(HTMLElement.prototype, "scrollIntoView").mockImplementation(
      function scrollIntoView(this: HTMLElement) {
        scrolled.push(this);
      },
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  // The citation is cut from the SOURCE and carries its markup; the page shows
  // the RENDERED text, where those markers are a font weight rather than
  // characters. Without this the common handbook citation — almost every one of
  // which is bold — matched nothing on a page that plainly contained it, and
  // the reader was told the quote could not be pinpointed.
  it("marks a quote that carries the source's own emphasis markers", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    const { container } = render(
      <Markdown
        source={"**Full seat.** Can read and change things, subject to role."}
        highlight={{
          quote: "**Full seat.** Can read and change things, subject to role.",
        }}
        onHighlight={onHighlight}
      />,
    );
    expect(onHighlight).toHaveBeenCalledWith("quote");
    expect(container.querySelectorAll("mark").length).toBeGreaterThan(0);
    // The asterisks are not on the page, so they are not in the mark either.
    expect(container.textContent).not.toContain("**");
  });

  it("marks a quote whose emphasis wraps one word inside it", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    render(
      <Markdown
        source={"A project is **not** a folder you create when you win."}
        highlight={{ quote: "A project is **not** a folder you create" }}
        onHighlight={onHighlight}
      />,
    );
    expect(onHighlight).toHaveBeenCalledWith("quote");
  });

  it("marks the quote where it is found, and scrolls to it", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    const { container } = render(
      <Markdown
        source={"# Stages\n\nA stage carries a win probability from 0 to 100."}
        highlight={{ quote: "a win probability" }}
        onHighlight={onHighlight}
      />,
    );
    const mark = container.querySelector("mark");
    expect(mark).toHaveTextContent("a win probability");
    expect(onHighlight).toHaveBeenCalledWith("quote");
    expect(scrolled).toEqual([mark]);
  });

  // The server locates a claim under collapsed whitespace
  // (claims.CollapseSpace), so a quote the model re-wrapped still matches.
  it("matches a quote whose whitespace does not agree with the document", () => {
    const { container } = render(
      <Markdown
        source={"The move is written\nimmediately   and confirmed."}
        highlight={{ quote: "  written immediately and   confirmed " }}
      />,
    );
    expect(container.querySelector("mark")?.textContent).toBe(
      "written\nimmediately   and confirmed",
    );
  });

  it("keeps the emphasis a quote runs through, marking each part", () => {
    const { container } = render(
      <Markdown
        source="A stage carries a **semantic** and a position."
        highlight={{ quote: "carries a semantic and" }}
      />,
    );
    expect(container.querySelector("strong mark")).toHaveTextContent(
      "semantic",
    );
    expect(container.querySelectorAll("mark")).toHaveLength(3);
    expect(visibleText(container)).toBe(
      "A stage carries a semantic and a position.",
    );
  });

  it("falls back to the line when the quote is not in the document", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    const { container } = render(
      <Markdown
        source={"# Stages\n\nFirst paragraph.\n\nSecond paragraph."}
        highlight={{ quote: "a sentence nobody wrote", line: 5 }}
        onHighlight={onHighlight}
      />,
    );
    const marked = container.querySelector("[data-markdown-mark]");
    expect(marked).toHaveTextContent("Second paragraph.");
    expect(container.querySelector("mark")).toBeNull();
    expect(onHighlight).toHaveBeenCalledWith("line");
    expect(scrolled).toEqual([marked]);
  });

  it("reports none, and renders the document plain, when neither lands", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    const { container } = render(
      <Markdown
        source={"# Stages\n\nFirst paragraph."}
        highlight={{ quote: "a sentence nobody wrote", line: 900 }}
        onHighlight={onHighlight}
      />,
    );
    expect(onHighlight).toHaveBeenCalledWith("none");
    expect(container.querySelector("mark")).toBeNull();
    expect(container.querySelector("[data-markdown-mark]")).toBeNull();
    expect(scrolled).toEqual([]);
    // Not silently empty: the document is all still there to read.
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Stages",
    );
    expect(screen.getByText("First paragraph.")).toBeInTheDocument();
  });

  it("reports none for a quote that is only whitespace", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    render(
      <Markdown
        source="A paragraph."
        highlight={{ quote: "   \n " }}
        onHighlight={onHighlight}
      />,
    );
    expect(onHighlight).toHaveBeenCalledWith("none");
  });

  it("marks a quote inside a table cell", () => {
    const { container } = render(
      <Markdown
        source={"| Stage | Semantic |\n|---|---|\n| Qualified | Open |"}
        highlight={{ quote: "Qualified" }}
      />,
    );
    expect(container.querySelector("td mark")).toHaveTextContent("Qualified");
  });

  it("says nothing to a caller that asked for no highlight", () => {
    const onHighlight = vi.fn<(outcome: MarkdownHighlightOutcome) => void>();
    render(<Markdown source="A paragraph." onHighlight={onHighlight} />);
    expect(onHighlight).toHaveBeenCalledWith("none");
    expect(scrolled).toEqual([]);
  });
});

describe("autolink", () => {
  const SOURCE =
    "See https://example.com/a, or [the terms](https://example.com/t).\n\n`https://example.com/code`";

  it("leaves a bare address as text unless asked", () => {
    render(<Markdown source={SOURCE} />);
    expect(screen.getAllByRole("link").map((a) => a.textContent)).toEqual([
      "the terms",
    ]);
  });

  it("links a bare address in prose and nothing in code or inside a link", () => {
    render(<Markdown source={SOURCE} autolink />);
    expect(
      screen.getAllByRole("link").map((a) => a.getAttribute("href")),
    ).toEqual(["https://example.com/a", "https://example.com/t"]);
    expect(screen.getByText("https://example.com/code").tagName).toBe("CODE");
  });
});

describe("autolink shows where every link goes", () => {
  it("keeps a label as text and makes the real address the link", () => {
    const { container } = render(
      <Markdown source="[Your bank](https://evil.example/login)" autolink />,
    );
    const link = screen.getByRole("link");
    expect(link.textContent).toBe("https://evil.example/login");
    expect(link.getAttribute("href")).toBe("https://evil.example/login");
    expect(screen.queryByRole("link", { name: "Your bank" })).toBeNull();
    expect(visibleText(container)).toBe(
      "Your bank (https://evil.example/login)",
    );
  });

  it("renders a javascript: link as its label and nothing to press", () => {
    const { container } = render(
      <Markdown source="[Verify](javascript:alert(1))" autolink />,
    );
    expect(screen.queryByRole("link")).toBeNull();
    expect(visibleText(container)).toBe("Verify");
  });

  it("leaves a link whose label is its address as one link", () => {
    render(
      <Markdown
        source="[https://example.com/t](https://example.com/t)"
        autolink
      />,
    );
    expect(screen.getAllByRole("link").map((a) => a.textContent)).toEqual([
      "https://example.com/t",
    ]);
  });
});

describe("a link to a Margince page stays in this tab", () => {
  const own = () =>
    `${window.location.origin}${window.location.pathname}#/deals/42`;
  const other = "https://example.com/#/deals/42";

  it.each([
    ["a bare address", (href: string) => href],
    ["a written link", (href: string) => `[the deal](${href})`],
  ])(
    "opens %s on this origin in place, and one elsewhere in a new tab",
    (_, write) => {
      render(
        <Markdown source={`${write(own())}\n\n${write(other)}`} autolink />,
      );
      const [inApp, outbound] = screen.getAllByRole("link");
      expect(inApp).toHaveAttribute("href", own());
      expect(inApp).not.toHaveAttribute("target");
      expect(inApp).toHaveAttribute("rel", "noopener noreferrer");
      expect(outbound).toHaveAttribute("href", other);
      expect(outbound).toHaveAttribute("target", "_blank");
    },
  );

  it.each([
    ["an API address", "/v1/attachments/7"],
    ["a hash route on another path", "/v1/export#/deals/42"],
    ["a page path with no hash route", "#section"],
  ])("opens %s on this origin in a new tab", (_, tail) => {
    const href = tail.startsWith("#")
      ? `${window.location.origin}${window.location.pathname}${tail}`
      : `${window.location.origin}${tail}`;
    render(<Markdown source={href} autolink />);
    expect(screen.getByRole("link")).toHaveAttribute("target", "_blank");
  });

  it("still shows the real address behind a label on this origin", () => {
    const { container } = render(
      <Markdown source={`[Your bank](${own()})`} autolink />,
    );
    expect(screen.getByRole("link").textContent).toBe(own());
    expect(visibleText(container)).toBe(`Your bank (${own()})`);
  });
});

describe("which characters a bare address takes", () => {
  const linked = (source: string) => {
    render(<Markdown source={source} autolink />);
    return screen.getAllByRole("link").map((a) => a.getAttribute("href"));
  };

  it("keeps a balanced parenthesis inside the address", () => {
    expect(linked("Reset at https://example.test/reset/(token) today")).toEqual(
      ["https://example.test/reset/(token)"],
    );
  });

  it("leaves the parenthesis that closes the prose around it", () => {
    expect(linked("(see https://x.test/a) and https://x.test/b.")).toEqual([
      "https://x.test/a",
      "https://x.test/b",
    ]);
  });

  it("links no scheme glued to the word before it", () => {
    render(
      <Markdown
        source="wordhttps://example.com/x and überhttps://example.com/y"
        autolink
      />,
    );
    expect(screen.queryByRole("link")).toBeNull();
  });

  it("reads the scheme in any case", () => {
    expect(linked("Open HTTPS://Example.test/Path now")).toEqual([
      "HTTPS://Example.test/Path",
    ]);
  });
});

// An underscore inside a word is a literal underscore, as CommonMark reads it.
// A note naming customer_id, a field such as utm_source, a file such as
// Q3_report_final.pdf or a URL keeps every underscore and sets nothing in
// italics. Underscores around a whole word still mark emphasis.
describe("underscores in a note", () => {
  it.each([
    ["snake_case", "Mentioned customer_id and order_id, then a_b_c."],
    ["a form field", "utm_source: x"],
    ["a name", "Anna_Maria O_Brien sent Q3_report_final.pdf"],
    [
      "a URL",
      "See https://example.test/path_to/page_one?utm_campaign=spring_sale",
    ],
    ["a leading underscore", "the _id field of the record"],
  ])("keeps the underscores in %s", (_case, source) => {
    const { container } = render(<Markdown source={source} />);
    expect(visibleText(container)).toBe(source);
    expect(container.querySelector("em")).toBeNull();
    expect(container.querySelector("strong")).toBeNull();
  });

  it("keeps a form's lines and their underscores", () => {
    const { container } = render(
      <Markdown source={"utm_source: x\nutm_medium: y"} />,
    );
    expect(visibleText(container)).toContain("utm_source: x");
    expect(visibleText(container)).toContain("utm_medium: y");
    expect(container.querySelector("em")).toBeNull();
  });

  it("still reads underscores around whole words as emphasis", () => {
    const { container } = render(
      <Markdown source={"This is _really_ and __very__ important, *too*."} />,
    );
    const ems = [...container.querySelectorAll("em")].map(
      (em) => em.textContent,
    );
    expect(ems).toEqual(["really", "too"]);
    expect(container.querySelector("strong")).toHaveTextContent("very");
  });
});

// A note is written line by line, often by a form. Each line stays a line in a
// note, while a document keeps Markdown's soft break and joins them.
describe("line breaks in a note and in a document", () => {
  const form = "Name: A\nEmail: b@example.com\nMessage: hi";

  it("shows a form submission in a note as three lines", () => {
    const { container } = render(<NoteMarkdown source={form} />);
    const paragraph = container.querySelector("p");
    expect(paragraph?.querySelectorAll("br")).toHaveLength(2);
    const lines = (paragraph?.innerHTML ?? "")
      .split(/<br\s*\/?>/)
      .map((line) => line.replace(/<[^>]+>/g, "").trim());
    expect(lines).toEqual(["Name: A", "Email: b@example.com", "Message: hi"]);
  });

  it("keeps the same text as one paragraph in a document", () => {
    const { container } = render(<Markdown source={form} />);
    expect(container.querySelectorAll("p")).toHaveLength(1);
    expect(container.querySelector("br")).toBeNull();
  });

  it("keeps a blank line as a new paragraph in a note", () => {
    const { container } = render(<NoteMarkdown source={"First\n\nSecond"} />);
    expect(container.querySelectorAll("p")).toHaveLength(2);
    expect(container.querySelector("br")).toBeNull();
  });
});

describe("a note's line breaks and links, edge cases", () => {
  it("keeps a CRLF line break as a line break", () => {
    const { container } = render(
      <NoteMarkdown
        source={"Name: A\r\nEmail: b@example.com\r\nMessage: hi"}
      />,
    );
    expect(container.querySelectorAll("p")).toHaveLength(1);
    expect(container.querySelectorAll("br")).toHaveLength(2);
    expect(visibleText(container)).toBe(
      "Name: AEmail: b@example.comMessage: hi",
    );
  });

  it("keeps the underscore inside a link's address", () => {
    const { container } = render(
      <NoteMarkdown source={"See [label](https://x.example/a_b) now"} />,
    );
    const links = [...container.querySelectorAll("a")];
    expect(links.map((a) => a.getAttribute("href"))).toEqual([
      "https://x.example/a_b",
    ]);
    expect(links[0]?.textContent).toBe("https://x.example/a_b");
    expect(container.querySelector("em")).toBeNull();
  });
});

// A run of underscores with no closer is read in one pass. A parser that
// rescans the rest of the line for every opener takes seconds here; the budget
// leaves a shared CI runner room for a linear parse.
describe("a long run of unclosed underscores", () => {
  it.each([
    ["alternating", "_a".repeat(10_000)],
    ["after spaces", " _a".repeat(6_667).slice(0, 20_000)],
    ["doubled", " __a".repeat(5_000)],
  ])("renders %s in well under half a second", (_case, source) => {
    expect(source.length).toBeGreaterThanOrEqual(20_000);
    const started = performance.now();
    const { container } = render(<NoteMarkdown source={source} />);
    const took = performance.now() - started;
    expect(visibleText(container).trim()).toBe(source.trim());
    expect(took).toBeLessThan(500);
  });
});
