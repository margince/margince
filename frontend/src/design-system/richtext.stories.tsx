// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { takesPress } from "./pressable";
import { RichText } from "./richtext";

const meta: Meta<typeof RichText> = {
  title: "Components/Forms and input/Rich text",
  component: RichText,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof RichText>;

/** Both renderings, side by side — because both go on the wire. */
function Demo({
  initial,
  thinking,
}: Readonly<{ initial: string; thinking?: string }>) {
  const [value, setValue] = useState(initial);
  const [text, setText] = useState("");
  return (
    <div style={{ display: "grid", gap: "var(--space-3)" }}>
      <RichText
        value={value}
        onChange={(next) => {
          setValue(next.html);
          setText(next.text);
        }}
        label="Message"
        labels={{
          bold: "Bold",
          italic: "Italic",
          bulletList: "Bulleted list",
          numberList: "Numbered list",
          link: "Link",
        }}
        placeholder="Write your message…"
        thinking={thinking}
      />
      <div className="t-caption">
        The plain alternative a text client receives:
        <pre style={{ whiteSpace: "pre-wrap", margin: "var(--space-1) 0 0" }}>
          {text || "—"}
        </pre>
      </div>
    </div>
  );
}

// The surface a field of `lines` full lines takes: its lines and its insets.
function linesTall(surface: HTMLElement, lines: number): number {
  const style = getComputedStyle(surface);
  const px = (value: string) => Number.parseFloat(value);
  return (
    lines * px(style.lineHeight) +
    px(style.paddingTop) +
    px(style.paddingBottom)
  );
}

/** Empty, showing the placeholder. */
export const Empty: Story = {
  render: () => <Demo initial="" />,
  play: async ({ canvasElement }) => {
    // browser: layout, an empty surface is three lines tall
    const surface = within(canvasElement).getByRole("textbox", {
      name: "Message",
    });
    await waitFor(() =>
      expect(surface.offsetHeight).toBeCloseTo(linesTall(surface, 3), 0),
    );
  },
};

/** Forty lines: the surface stops at fifteen and scrolls inside. */
export const LongText: Story = {
  render: () => (
    <Demo
      initial={Array.from(
        { length: 40 },
        (_, at) => `<p>Line ${at + 1} of the call notes</p>`,
      ).join("")}
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long text stops the surface at fifteen lines and scrolls inside it
    const surface = within(canvasElement).getByRole("textbox", {
      name: "Message",
    });
    await waitFor(() => {
      expect(surface.offsetHeight).toBeCloseTo(linesTall(surface, 15), 0);
      expect(surface.scrollHeight).toBeGreaterThan(surface.clientHeight);
    });
  },
};

/** A model writing the first draft: its speck rows stand where the words will land. */
export const Thinking: Story = {
  render: () => <Demo initial="" thinking="Writing the draft." />,
};

/** The formatting the toolbar produces, which is all the wire carries. */
export const Formatted: Story = {
  render: () => (
    <Demo
      initial={
        "<p>Hallo Marine,</p>" +
        "<p>the <b>deadline</b> is <em>Friday</em>. Two things before then:</p>" +
        "<ul><li>the signed scope</li><li>the depot list</li></ul>" +
        '<p>Details on <a href="https://example.com">our page</a>.</p>'
      }
    />
  ),
};

/** The caret in bold words: Bold shows pressed, and Link, a verb, has no state. */
export const MarkOnAtCaret: Story = {
  render: () => (
    <Demo initial={"<p>The <b>deadline</b> is <em>Friday</em>.</p>"} />
  ),
  play: async ({ canvasElement }) => {
    // browser: editable, the real caret in bold words presses Bold and not Italic
    const canvas = within(canvasElement);
    const bold = await canvas.findByText("deadline");
    const box = canvas.getByRole("textbox", { name: "Message" });
    box.focus();
    const words = bold.firstChild;
    if (!words) throw new Error("the story holds no bold words");
    window.getSelection()?.collapse(words, 3);
    await waitFor(() =>
      expect(canvas.getByRole("button", { name: "Bold" })).toHaveAttribute(
        "aria-pressed",
        "true",
      ),
    );
    await expect(
      canvas.getByRole("button", { name: "Italic" }),
    ).toHaveAttribute("aria-pressed", "false");
    await expect(
      canvas.getByRole("button", { name: "Link" }),
    ).not.toHaveAttribute("aria-pressed");
  },
};

export const MarkOnAtCaretDark: Story = {
  ...MarkOnAtCaret,
  globals: { theme: "dark" },
};

/** The caret in a link: the link mark (or Cmd/Ctrl+K) offers its address and Remove link. */
export const EditingLink: Story = {
  render: () => (
    <Demo
      initial={'<p>Details on <a href="https://example.com">our page</a>.</p>'}
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: editable, a real caret in a link opens its address
    // The editor writes its value in an effect, after the first paint.
    const link = await within(canvasElement).findByRole("link", {
      name: "our page",
    });
    const words = link.firstChild;
    if (!words) throw new Error("the story holds no link");
    window.getSelection()?.collapse(words, 2);
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Link" }),
    );
    const dialog = within(await within(document.body).findByRole("dialog"));
    await expect(
      dialog.getByLabelText(englishCopy["richtext.linkAddress"]),
    ).toHaveValue("https://example.com");
    await expect(
      takesPress(dialog.getByRole("button", { name: "Remove link" })),
    ).toBe(true);
  },
};

/**
 * An AI draft arriving with markup the allowlist refuses — a tracking pixel and
 * a script. Neither reaches the editor, because a model's output is untrusted
 * input however friendly its source, and the words around them survive.
 */
export const HostileDraft: Story = {
  render: () => (
    <Demo
      initial={
        "<p>Real words.</p>" +
        '<img src="https://track.test/o.gif">' +
        "<script>alert(1)</script>" +
        "<div>kept, unwrapped</div>"
      }
    />
  ),
};

/** Markdown mode, as an activity body uses it: markdown in, markdown out. */
function MarkdownDemo({ initial }: Readonly<{ initial: string }>) {
  const [value, setValue] = useState(initial);
  return (
    <div style={{ display: "grid", gap: "var(--space-3)" }}>
      <RichText
        format="markdown"
        value={value}
        onChange={(next) => setValue(next.markdown)}
        label="Details"
        labels={{
          bold: "Bold",
          italic: "Italic",
          bulletList: "Bulleted list",
          numberList: "Numbered list",
          link: "Link",
          heading: "Heading",
        }}
      />
      <pre className="t-caption" style={{ whiteSpace: "pre-wrap", margin: 0 }}>
        {value || "—"}
      </pre>
    </div>
  );
}

/** A meeting recap stored as markdown; the heading button appears here only. */
export const Markdown: Story = {
  render: () => (
    <MarkdownDemo
      initial={
        "## Summary\n\n**Budget** is approved.\n\n- signed scope\n- depot list"
      }
    />
  ),
};
