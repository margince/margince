// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { StoryProviders } from "../testing/story-utils";
import { Button } from "./atoms";
import { holdClipboard, stubClipboard } from "./clipboard-testing";
import {
  CopyAction,
  CopyableRow,
  CopyableText,
  useClipboardCopy,
} from "./clipboardcopy";

// The three states one copy control has, drawn by the hook that owns all three.
//
// Worth a story even though a hook draws nothing itself: the states are what a
// caller has to wire, and the reason this exists is that eight screens wired
// them eight ways. What a reader should take from this page is the SHAPE — a
// verb whose word changes, and a notice that appears under it saying what to do
// instead, never a button that quietly did nothing.

const LINK = "https://crm.example.test/#/rooms/acme-expansion?k=one-time";

function CopyTheLink({ text = LINK }: Readonly<{ text?: string }>) {
  const copy = useClipboardCopy(text, {
    copy: "Copy link",
    copied: "Copied",
    remedy: "Select the link and copy it manually.",
  });
  return (
    <div style={{ maxWidth: "40rem" }}>
      <CopyableRow text={text} label="Room link" copy={copy} />
    </div>
  );
}

function CompactCode() {
  const copy = useClipboardCopy("K7M2QX9A", {
    copy: "Copy code",
    copied: "Code copied",
    remedy: "Select the code and copy it by hand.",
  });
  return (
    <CopyableRow
      compact
      text="K7M2QX9A"
      label="Code"
      copy={copy}
      action={<Button variant="ghost">Cancel</Button>}
    />
  );
}

const meta: Meta<typeof CopyTheLink> = {
  title: "Components/Forms and input/Clipboard copy",
  component: CopyTheLink,
  parameters: { layout: "padded" },
  render: () => (
    <StoryProviders>
      <CopyTheLink />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof CopyTheLink>;

/** Nothing has happened yet: the verb, and no notice. */
export const Idle: Story = {};

/** Too narrow for both: the button drops under the value, which keeps its width. */
export const Narrow: Story = {
  render: () => (
    <StoryProviders>
      <div style={{ maxWidth: "18rem" }}>
        <CopyTheLink />
      </div>
    </StoryProviders>
  ),
};

/** A value of a few letters keeps its own width, with a second verb after Copy. */
export const Compact: Story = {
  render: () => (
    <StoryProviders>
      <CompactCode />
    </StoryProviders>
  ),
};

/** The copy landed. The word changes and nothing else moves — a notice here
 *  would be the surface congratulating itself. */
export const Copied: Story = {
  play: async ({ canvasElement }) => {
    // state: the Copied word shows only after a press whose write the clipboard took.
    const clipboard = stubClipboard("accepts");
    try {
      await userEvent.click(
        within(canvasElement).getByRole("button", { name: "Copy link" }),
      );
      await within(canvasElement).findByRole("button", { name: "Copied" });
    } finally {
      clipboard.restore();
    }
  },
};

/**
 * The browser would not take it. `navigator.clipboard` is UNDEFINED outside a
 * secure context, so the play takes it away rather than making a write throw —
 * that is the shape the real failure has, and it is the state the eight
 * hand-rolled sites each answered differently.
 */
export const Refused: Story = {
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after a press that the browser's missing clipboard refuses.
    // Put back whatever this browser had: the catalog renders many stories on
    // one page, and a clipboard taken away for good would make the next surface
    // that copies fail for a reason nobody could find here.
    const browserClipboard = holdClipboard();
    const clipboard = stubClipboard("absent");
    try {
      await userEvent.click(
        within(canvasElement).getByRole("button", { name: "Copy link" }),
      );
      await screen.findByText(englishCopy["clipboard.copyFailedTitle"]);
    } finally {
      clipboard.restore();
      browserClipboard();
    }
  },
};

/** The glyph form beside the value it copies, as a record's details draw an
 *  address. Its name turns to the Copied word once the write lands. */
export const Glyph: Story = {
  render: () => (
    <StoryProviders>
      <span>
        dana@brandt.example
        <CopyAction
          text="dana@brandt.example"
          labels={{
            copy: "Copy email address",
            copied: "Email address copied",
            remedy: "Select the address and copy it with your keyboard.",
          }}
        />
      </span>
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the glyph's name turns only after a press whose write the clipboard took.
    const clipboard = stubClipboard("accepts");
    try {
      await userEvent.click(
        within(canvasElement).getByRole("button", {
          name: englishCopy["contactLink.copyEmail"],
        }),
      );
      await within(canvasElement).findByRole("button", {
        name: englishCopy["contactLink.emailCopied"],
      });
    } finally {
      clipboard.restore();
    }
  },
};

function LazyReport() {
  const copy = useClipboardCopy(
    {
      key: "demo-report",
      read: async () => "Run 4711: provider unavailable; attempt 3 of 3.",
    },
    {
      copy: "Copy report",
      copied: "Copied",
      pending: "Reading report",
      remedy: "Select the report and copy it manually.",
    },
  );
  return (
    <>
      <Button pending={copy.pending} onClick={copy.copy}>
        {copy.label}
      </Button>
      {copy.notice}
      {copy.preparedText && (
        <CopyableText text={copy.preparedText} label="Technical report" />
      )}
    </>
  );
}
export const OnDemandReport: Story = {
  render: () => (
    <StoryProviders>
      <LazyReport />
    </StoryProviders>
  ),
};
