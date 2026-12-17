/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { RichText } from "./richtext";
import {
  editorHTMLFromMarkdown,
  markdownOf,
  pastedMarkup,
} from "./richtext-markdown";

afterEach(cleanup);

const LABELS = {
  bold: "Bold",
  italic: "Italic",
  bulletList: "Bulleted list",
  numberList: "Numbered list",
  link: "Link",
  heading: "Heading",
};

// The caller's side of the wire: what the form would store as the body.
function Body({ initial = "" }: Readonly<{ initial?: string }>) {
  const [body, setBody] = useState(initial);
  return (
    <>
      <RichText
        format="markdown"
        value={body}
        onChange={(next) => setBody(next.markdown)}
        label="Details"
        labels={LABELS}
      />
      <output data-testid="stored">{body}</output>
    </>
  );
}

const stored = () => screen.getByTestId("stored").textContent;
const surface = () => screen.getByRole("textbox", { name: "Details" });

function editorOf(markdown: string): HTMLElement {
  const node = document.createElement("div");
  node.innerHTML = editorHTMLFromMarkdown(markdown);
  return node;
}

describe("a markdown body in the editor", () => {
  const recap = [
    "## Summary",
    "**Budget** is _approved_, see [the plan](https://gradion.com/plan).",
    "- first point\n- second point",
    "1. call Ida\n2. send the offer",
    "> They want it by Friday.",
    "Price: 5\\*3 for `snake_case` items",
  ].join("\n\n");

  it("loads formatted and saves the same markdown after an edit", async () => {
    render(<Body initial={recap} />);

    await waitFor(() => expect(surface().querySelector("h2")).not.toBeNull());
    expect(surface().querySelector("strong")?.textContent).toBe("Budget");
    expect(surface().querySelectorAll("ul > li")).toHaveLength(2);
    expect(surface().textContent).not.toContain("**");

    const appended = document.createElement("p");
    appended.textContent = "Next: a demo.";
    surface().append(appended);
    fireEvent.input(surface());

    expect(stored()).toBe(`${recap}\n\nNext: a demo.`);
  });

  it("keeps typed syntax characters as the text they were", () => {
    const node = document.createElement("div");
    node.innerHTML =
      "<p># not a heading</p><p>- not a list</p><p>2. not either</p><p>a_b *c*</p>";
    const markdown = markdownOf(node);

    expect(markdownOf(editorOf(markdown))).toBe(markdown);
    expect(editorOf(markdown).querySelector("h1, ul, ol, em")).toBeNull();
    expect(editorOf(markdown).textContent).toContain("# not a heading");
  });

  it("keeps the number an ordered list starts from", () => {
    const steps = "5. Fifth\n6. Sixth";

    expect(editorOf(steps).querySelector("ol")?.getAttribute("start")).toBe(
      "5",
    );
    expect(markdownOf(editorOf(steps))).toBe(steps);
  });

  it("leaves the spaces a selection caught outside the mark", () => {
    const node = document.createElement("div");
    node.innerHTML = "<p>say<strong> loudly </strong>now</p>";

    // `** loudly **` is not bold to a reader, so the mark hugs the word and
    // the spaces stay where the sentence needs them.
    expect(markdownOf(node)).toBe("say **loudly** now");
  });

  it("writes italic around bold so the reader reads it back", () => {
    const node = document.createElement("div");
    node.innerHTML = "<p><em><strong>both</strong></em></p>";

    const back = editorOf(markdownOf(node));

    expect(back.querySelector("strong em, em strong")?.textContent).toBe(
      "both",
    );
  });
});

describe("a paste into the markdown editor", () => {
  const paste = (data: Record<string, string>) =>
    fireEvent.paste(surface(), {
      clipboardData: { getData: (type: string) => data[type] ?? "" },
    });

  it("turns pasted markdown into formatting, with no syntax left", () => {
    render(<Body />);

    paste({ "text/plain": "**Summary**\n\n- first point\n- second point" });

    expect(surface().querySelector("strong")?.textContent).toBe("Summary");
    expect(surface().querySelectorAll("li")).toHaveLength(2);
    expect(surface().textContent).not.toMatch(/\*\*|^- /);
    expect(stored()).toBe("**Summary**\n\n- first point\n- second point");
  });

  it("keeps a document's formatting and drops what the body cannot hold", () => {
    render(<Body />);

    paste({
      "text/html":
        '<b style="font-weight:normal" id="docs-internal-guid-1"><h2>Summary</h2><p><span style="font-weight:700">Budget</span> approved</p><ul><li>first</li></ul><script>alert(1)</script></b>',
      "text/plain": "Summary\nBudget approved\nfirst",
    });

    expect(surface().querySelector("script")).toBeNull();
    expect(stored()).toBe("## Summary\n\n**Budget** approved\n\n- first");
  });

  it("keeps the break between pasted lines a document wrapped in containers", () => {
    render(<Body />);

    paste({
      "text/html": "<div><strong>First</strong></div><div>Second</div>",
      "text/plain": "First\nSecond",
    });

    expect(stored()).toBe("**First**\n\nSecond");
  });

  it("keeps pasted code literal rather than reading it as markdown", () => {
    render(<Body />);

    paste({
      "text/html": "<pre><code># literal</code></pre>",
      "text/plain": "# literal",
    });

    expect(surface().querySelector("h1")).toBeNull();
    expect(stored()).toBe("```\n# literal\n```");
  });

  it("reads the plain text as markdown when the markup carries no formatting", () => {
    render(<Body />);

    paste({
      "text/html": '<div><span style="color:#333">**Summary**</span></div>',
      "text/plain": "**Summary**",
    });

    expect(surface().querySelector("strong")?.textContent).toBe("Summary");
    expect(stored()).toBe("**Summary**");
  });
});

describe("the toolbar per mode", () => {
  it("offers a heading only in markdown mode", () => {
    render(
      <>
        <RichText
          value=""
          onChange={() => {}}
          label="Message"
          labels={LABELS}
        />
        <RichText
          format="markdown"
          value=""
          onChange={() => {}}
          label="Details"
          labels={LABELS}
        />
      </>,
    );

    const [email, activity] = screen.getAllByRole("toolbar");

    expect(within(email).queryByRole("button", { name: "Heading" })).toBeNull();
    expect(
      within(activity).getByRole("button", { name: "Heading" }),
    ).toBeTruthy();
  });
});

function closing(opening: string): string {
  const tags = Array.from(opening.matchAll(/<(\w+)/g), (match) => match[1]);
  return tags
    .map((tag) => `</${tag}>`)
    .reverse()
    .join("");
}

// The pasted markup read back as letters, upper case where the mark covers
// them, and `|` for each line break.
function partsOf(markup: string, selector: string): string {
  const root = document.createElement("div");
  root.innerHTML = markup;
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_ALL);
  let parts = "";
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (node instanceof HTMLElement && node.tagName === "BR") parts += "|";
    if (node.nodeType !== Node.TEXT_NODE) continue;
    const marked = node.parentElement?.closest(selector);
    const text = node.textContent ?? "";
    parts += marked ? text.toUpperCase() : text.toLowerCase();
  }
  return parts;
}

describe("a mark the copied markup writes twice", () => {
  const pasted = (html: string) => {
    const root = document.createElement("div");
    root.innerHTML = pastedMarkup(html, "");
    return markdownOf(root);
  };
  const BOLD = 'style="font-weight:700"';
  const ITALIC = 'style="font-style:italic"';

  it.each([
    ["<strong>Who:</strong>", "**Who:**"],
    [`<strong><span ${BOLD}>Who:</span></strong>`, "**Who:**"],
    [`<span ${BOLD}><strong>Who:</strong></span>`, "**Who:**"],
    ["<b><strong>Who:</strong></b>", "**Who:**"],
    ["<strong><b>Who:</b></strong>", "**Who:**"],
    ['<strong style="font-weight:bold">Who:</strong>', "**Who:**"],
    [`<b><span ${BOLD}>Who:</span></b>`, "**Who:**"],
    ["<b>one <strong>two</strong> three</b>", "**one two three**"],
    [`<em><span ${ITALIC}>Who:</span></em>`, "_Who:_"],
    ["<i><em>Who:</em></i>", "_Who:_"],
    [`<span ${ITALIC}><em>Who:</em></span>`, "_Who:_"],
    ["<strong><em><strong>x</strong></em></strong>", "**_x_**"],
    ["<em><strong><em>x</em></strong></em>", "**_x_**"],
    [`<em><span ${BOLD}>x</span></em>`, "**_x_**"],
    ["<em><strong>x</strong></em>", "**_x_**"],
    ['<span style="font-weight:600">Who:</span>', "**Who:**"],
    ['<span style="font-weight:bolder">Who:</span>', "**Who:**"],
    ['<strong style="font-weight:bolder">Who:</strong>', "**Who:**"],
    [
      '<strong>bold <span style="font-weight:400">plain</span> bold</strong>',
      "**bold** plain **bold**",
    ],
    [
      '<strong>bold <span style="font-weight:normal">plain</span></strong>',
      "**bold** plain",
    ],
    [
      `<span ${BOLD}>bold <span style="font-weight:400">plain</span> bold</span>`,
      "**bold** plain **bold**",
    ],
    [
      '<em>ital <span style="font-style:normal">plain</span> ital</em>',
      "_ital_ plain _ital_",
    ],
    [
      '<b style="font-weight:normal" id="docs-internal-guid-1"><span style="font-weight:400">plain </span><span style="font-weight:700">bold</span></b>',
      "plain **bold**",
    ],
    [
      '<strong><em>A<span style="font-weight:400">P</span>B</em></strong>',
      "**_A_**_P_**_B_**",
    ],
    [
      '<strong><em>A<span style="font-weight:400">P</span></em></strong>',
      "**_A_**_P_",
    ],
    [
      '<em><strong>A <span style="font-style:normal">P</span> B</strong></em>',
      "**_A_** **P** **_B_**",
    ],
    [
      '<strong>A<span style="font-weight:400">P</span>B<span style="font-weight:400">Q</span>C</strong>',
      "**A**P**B**Q**C**",
    ],
    [
      '<em>A<span style="font-style:normal">P</span>B<span style="font-style:normal">Q</span>C</em>',
      "*A*P*B*Q*C*",
    ],
    ['<em>A<span style="font-style:normal">p</span>5*3</em>', "*A*p5\\*3"],
    ["<strong>A<br><br>B</strong>", "**A**\n\n**B**"],
    [
      '<strong>A<span style="font-weight:inherit">P</span>B</strong>',
      "**APB**",
    ],
    ['<strong>A<span style="font-weight:unset">P</span>B</strong>', "**APB**"],
    ['<b style="font-weight:inherit">Who:</b>', "**Who:**"],
    [
      '<strong><div>A <span style="font-weight:normal">P</span> B</div></strong>',
      "**A** P **B**",
    ],
    [
      '<strong><p>A <span style="font-weight:normal">P</span></p><p>B</p></strong>',
      "**A** P\n\n**B**",
    ],
    [
      '<p>start<strong><br><span style="font-weight:normal">P</span>X</strong>end</p>',
      "start\nP**X**end",
    ],
  ])("writes %s as %s", (html, markdown) => {
    expect(pasted(html)).toBe(markdown);
    expect(markdownOf(editorOf(markdown))).toBe(markdown);
  });

  // Upper-case letters sit in the mark, lower-case ones in a plain run, and `|`
  // is a line break. Every order of up to four parts, under every mark shape.
  describe.each([
    {
      mark: "bold",
      selector: "b, strong",
      opens: ["<strong>", "<b><strong>", `<span ${BOLD}>`, "<strong><em>"],
      plain: '<span style="font-weight:400">',
    },
    {
      mark: "italic",
      selector: "i, em",
      opens: ["<em>", "<i><em>", `<span ${ITALIC}>`, "<em><strong>"],
      plain: '<span style="font-style:normal">',
    },
  ])("a plain run inside $mark", ({ selector, opens, plain }) => {
    const parts = ["mark", "plain", "break"] as const;
    const orders: (typeof parts)[number][][] = [[]];
    for (let length = 0; length < 4; length++) {
      for (const order of orders.filter((o) => o.length === length)) {
        orders.push(...parts.map((part) => [...order, part]));
      }
    }
    const between = ["", "<span>", "<span><u>"];

    it.each(opens.flatMap((open) => between.map((inner) => [open, inner])))(
      "keeps every part once and marks only the marked ones under %s%s",
      (open, inner) => {
        for (const order of orders.slice(1)) {
          const pieces = order.map(
            (part, at) =>
              ({
                mark: ["ABCD"[at], "ABCD"[at]],
                plain: ["abcd"[at], `${plain}${"abcd"[at]}</span>`],
                break: ["|", "<br>"],
              })[part],
          );
          const expected = pieces.map(([letter]) => letter).join("");
          const body = pieces.map(([, html]) => html).join("");
          const html = `${open}${inner}${body}${closing(inner)}${closing(open)}`;
          const text = expected.replaceAll("|", "\n");
          const markup = pastedMarkup(html, text);
          expect(partsOf(markup, selector), html).toBe(expected);
          const pastedBody = document.createElement("div");
          pastedBody.innerHTML = markup;
          const read = editorOf(markdownOf(pastedBody));
          const letters = expected.replaceAll("|", "");
          expect(
            partsOf(read.innerHTML, selector).replaceAll("|", ""),
            html,
          ).toBe(letters);
        }
      },
    );
  });

  // Every mix of inline and block levels, up to three deep, between a bold
  // mark and a plain run. A step budget turns a loop that never ends into a failure.
  it("ends and keeps every letter under any nesting of blocks and inline elements", () => {
    const levels = ["span", "div", "strong", "u", "p", "section", "em"];
    let nestings: string[][] = [[]];
    for (let depth = 0; depth < 3; depth++) {
      nestings = [
        ...nestings,
        ...nestings
          .filter((nesting) => nesting.length === depth)
          .flatMap((nesting) => levels.map((level) => [...nesting, level])),
      ];
    }
    const original = Element.prototype.replaceWith;
    let steps = 0;
    const budget = vi
      .spyOn(Element.prototype, "replaceWith")
      .mockImplementation(function (this: Element, ...nodes) {
        steps += 1;
        if (steps > 10_000) throw new Error("the split never ends");
        original.apply(this, nodes);
      });
    try {
      for (const nesting of nestings) {
        let body = '<span style="font-weight:400">p</span>';
        const letters = nesting.map((_, at) => "ABC"[at]);
        nesting.forEach((level, at) => {
          body = `<${level}>${letters[at]}${body}</${level}>`;
        });
        const html = `<strong>X${body}</strong>`;
        steps = 0;
        const markup = pastedMarkup(html, "");
        const expected = `X${letters.reverse().join("")}p`;
        expect(partsOf(markup, "b, strong"), html).toBe(expected);
        const pastedBody = document.createElement("div");
        pastedBody.innerHTML = markup;
        const read = editorOf(markdownOf(pastedBody));
        const readBack = partsOf(read.innerHTML, "b, strong");
        expect(readBack.replaceAll("|", ""), html).toBe(expected);
      }
    } finally {
      budget.mockRestore();
    }
  });

  it("writes the same text again after a read", () => {
    const first = pasted(`<strong><span ${BOLD}>Who:</span></strong> A`);
    expect(markdownOf(editorOf(first))).toBe(first);
  });

  it("stores a doubled bold once from a paste", () => {
    render(<Body />);

    fireEvent.paste(surface(), {
      clipboardData: {
        getData: (type: string) =>
          type === "text/html"
            ? `<p><b><strong>Who:</strong></b> A</p>`
            : "Who: A",
      },
    });

    expect(stored()).toBe("**Who:** A");
  });
});

// A line break inside a link must not cut the link apart when a mark around it
// is written once per line.
describe("a link whose words span a line break", () => {
  const href = "https://example.com/";
  it.each([
    ["no mark", `<a href="${href}">first<br>second</a>`, ""],
    [
      "bold",
      `<strong><a href="${href}">first<br>second</a></strong>`,
      "strong",
    ],
    ["italic", `<em><a href="${href}">first<br>second</a></em>`, "em"],
    [
      "bold italic",
      `<strong><em><a href="${href}">first<br>second</a></em></strong>`,
      "strong em",
    ],
    [
      "a blank line",
      `<strong><a href="${href}">first<br><br>second</a></strong>`,
      "strong",
    ],
    [
      "italic in a word",
      `pre<em><a href="${href}">first<br>second</a></em>post`,
      "em",
    ],
    [
      "marks inside",
      `<a href="${href}"><strong>first</strong><br><em>second</em></a>`,
      "",
    ],
  ])("keeps every word linked under %s", (_, html, marks) => {
    const root = document.createElement("div");
    root.innerHTML = html;
    const markdown = markdownOf(root);
    const read = editorOf(markdown);

    expect(read.textContent, markdown).not.toContain("](");
    const links = Array.from(read.querySelectorAll("a"));
    expect(links.map((link) => link.textContent).join("|"), markdown).toBe(
      "first|second",
    );
    for (const link of links) {
      expect(link.getAttribute("href")).toBe(href);
      if (marks !== "") expect(link.closest(marks), markdown).not.toBeNull();
    }
    expect(markdownOf(read)).toBe(markdown);
  });
});

// Stored code may hold a line break; under a mark or link written once per
// line, each line must stay code.
describe("code whose text spans a line break", () => {
  it.each([
    ["no mark", "`one\ntwo`", "code"],
    ["a link", "[`one\ntwo`](https://example.com/)", "a code"],
    ["bold", "**`one\ntwo`**", "strong code"],
  ])("keeps every line code under %s", (_, stored, inside) => {
    const markdown = markdownOf(editorOf(stored));
    const read = editorOf(markdown);

    expect(read.textContent, markdown).not.toContain("`");
    const spans = Array.from(read.querySelectorAll(inside));
    expect(spans.map((span) => span.textContent).join("|"), markdown).toBe(
      "one|two",
    );
    expect(markdownOf(read)).toBe(markdown);
  });
});

// A code span may open a line with three or more backticks. It must not read
// back as a fence, which would swallow the paragraphs after it as code.
describe("code whose backticks open a line", () => {
  const after = "<p>Keep this paragraph.</p>";
  it.each([
    ["a line start", "<p><code>x``y</code> after</p>", "p > code"],
    ["a second line", "<p>Use <code>one\nx``y</code> after</p>", "p > code"],
    ["a long run", "<p><code>x````y</code></p>", "p > code"],
    ["a backtick at its edge", "<p><code>``x</code></p>", "p > code"],
    ["bold", "<p><strong><code>one\nx``y</code></strong></p>", "strong code"],
    ["italic", "<p><em><code>one\nx``y</code></em></p>", "em code"],
    [
      "a link",
      '<p><a href="https://example.com/"><code>one\nx``y</code></a></p>',
      "a code",
    ],
    ["a list item", "<ul><li><code>one\nx``y</code></li></ul>", "li code"],
    [
      "a quote",
      "<blockquote><p><code>x``y</code></p></blockquote>",
      "blockquote code",
    ],
  ])("keeps it inline at %s", (_, html, inside) => {
    const root = document.createElement("div");
    root.innerHTML = html + after;
    const markdown = markdownOf(root);
    const read = editorOf(markdown);

    expect(read.querySelector("pre"), markdown).toBeNull();
    expect(read.lastElementChild?.outerHTML, markdown).toBe(after);
    const code = Array.from(read.querySelectorAll(inside));
    expect(code.map((span) => span.textContent).join("\n"), markdown).toBe(
      root.querySelector("code")?.textContent,
    );
    expect(markdownOf(read)).toBe(markdown);
  });

  it("keeps the paragraph after a stored multi-line span", () => {
    const stored = "Use ```one\nx``y``` after\n\nKeep this paragraph.";
    const markdown = markdownOf(editorOf(stored));
    const read = editorOf(markdown);

    expect(read.querySelector("pre"), markdown).toBeNull();
    expect(read.lastElementChild?.outerHTML, markdown).toBe(after);
  });
});

describe("a code block whose lines look like fences", () => {
  it.each([
    ["backticks", "```\nx"],
    ["both characters", "```\n~~~\n~~~~"],
  ])("keeps every line and the paragraph after it with %s", (_, body) => {
    const root = document.createElement("div");
    const pre = document.createElement("pre");
    pre.textContent = body;
    root.append(pre);
    root.insertAdjacentHTML("beforeend", "<p>after</p>");
    const markdown = markdownOf(root);
    const read = editorOf(markdown);

    expect(read.querySelector("pre")?.textContent, markdown).toBe(body);
    expect(read.lastElementChild?.outerHTML, markdown).toBe("<p>after</p>");
    expect(markdownOf(read)).toBe(markdown);
  });
});
