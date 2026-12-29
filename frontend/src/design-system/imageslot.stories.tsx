// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { CSSProperties } from "react";
import {
  expect,
  fireEvent,
  fn,
  userEvent,
  waitFor,
  within,
} from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { PORTRAIT } from "../testing/seatphotos";
import { Avatar } from "./atoms";
import { Heading } from "./heading";
import { IdentityFact, IdentityLine } from "./identityline";
import { ImageSlot } from "./imageslot";
import { Panel, PanelBody } from "./panel";

const VERBS = {
  edit: englishCopy["settings.imageEdit"],
  editLabel: englishCopy["account.pictureEdit"],
  upload: englishCopy["account.pictureAdd"],
  remove: englishCopy["account.pictureRemove"],
};

const wall: CSSProperties = {
  display: "flex",
  flexWrap: "wrap",
  gap: "var(--space-5)",
};

const meta = {
  title: "Components/Forms and input/Image slot",
  component: ImageSlot,
  parameters: { layout: "padded" },
  args: {
    shape: "round",
    filled: false,
    preview: <Avatar identity="seat-1" name="Lena Hoffmann" size="xl" />,
    editable: true,
    name: "Profile picture",
    emptyLabel: "Drop picture here, or choose a file",
    accept: "image/png,image/jpeg,image/webp",
    verbs: VERBS,
    uploading: false,
    removing: false,
    onPick: fn(),
    onRemove: fn(),
  },
} satisfies Meta<typeof ImageSlot>;
export default meta;

type Story = StoryObj<typeof meta>;

// Nothing stored: the monogram stands in, and the menu offers only Upload.
export const Empty: Story = {};

async function openEdit({ canvasElement }: { canvasElement: HTMLElement }) {
  await userEvent.click(
    within(canvasElement).getByRole("button", {
      name: englishCopy["account.pictureEdit"],
    }),
  );
}

export const EmptyMenuOpen: Story = {
  play: async (context) => {
    // state: the menu opens only from its Edit pill
    await openEdit(context);
    await within(context.canvasElement.ownerDocument.body).findByRole(
      "button",
      { name: englishCopy["account.pictureAdd"] },
    );
  },
};

export const Filled: Story = {
  args: {
    filled: true,
    preview: (
      <Avatar
        identity="seat-1"
        name="Lena Hoffmann"
        photo={PORTRAIT}
        size="xl"
      />
    ),
  },
};

export const FilledMenuOpen: Story = {
  args: { ...Filled.args },
  play: async (context) => {
    // state: the menu opens only from its Edit pill
    await openEdit(context);
    await within(context.canvasElement.ownerDocument.body).findByRole(
      "button",
      {
        name: englishCopy["account.pictureRemove"],
      },
    );
  },
};

export const FilledMenuOpenDark: Story = {
  ...FilledMenuOpen,
  globals: { theme: "dark" },
};

export const FilledMenuOpenPhone: Story = {
  ...FilledMenuOpen,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The upload is out: nothing takes a file, and the Edit pill shows the wait.
export const Uploading: Story = {
  args: { ...Filled.args, uploading: true },
};

// The removal is out: the same wait as an upload, on the stored picture.
export const Removing: Story = {
  args: { ...Filled.args, removing: true },
};

// A reader who may not change it sees the picture and no pill.
export const ReadOnly: Story = {
  args: { ...Filled.args, editable: false },
};

// Each tile is cut to the shape of what it holds.
export const Shapes: Story = {
  render: (args) => (
    <div style={wall}>
      <ImageSlot
        {...args}
        shape="wide"
        name="Wide logo"
        verbs={{ ...VERBS, editLabel: "Edit wide logo" }}
      />
      <ImageSlot
        {...args}
        shape="square"
        name="Square icon"
        verbs={{ ...VERBS, editLabel: "Edit square icon" }}
      />
      <ImageSlot {...args} shape="round" name="Profile picture" />
    </div>
  ),
};

export const ShapesDark: Story = {
  ...Shapes,
  globals: { theme: "dark" },
};

export const ShapesPhone: Story = {
  ...Shapes,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function Beside({
  name = "Lena Hoffmann",
  email = "lena@brandt.test",
}: Readonly<{ name?: string; email?: string }>) {
  return (
    <>
      <Heading size="medium">{name}</Heading>
      <IdentityLine>
        <IdentityFact>{email}</IdentityFact>
        <IdentityFact quiet>Brandt Automotive GmbH</IdentityFact>
      </IdentityLine>
    </>
  );
}

const inPanel: Story["decorators"] = (StoryView) => (
  <Panel>
    <PanelBody>
      <StoryView />
    </PanelBody>
  </Panel>
);

// Compact, nothing stored: one button opens the file chooser, with no menu.
export const Compact: Story = {
  decorators: inPanel,
  args: {
    layout: "compact",
    verbs: { ...VERBS, edit: englishCopy["account.pictureEdit"] },
    children: <Beside />,
  },
};

export const CompactFilled: Story = {
  ...Compact,
  args: { ...Compact.args, ...Filled.args },
};

export const CompactFilledDark: Story = {
  ...CompactFilled,
  globals: { theme: "dark" },
};

export const CompactPhone: Story = {
  ...CompactFilled,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

async function expectMenuEdge(
  context: { canvasElement: HTMLElement },
  edge: "left" | "right",
) {
  await openEdit(context);
  const page = within(context.canvasElement.ownerDocument.body);
  const row = await page.findByRole("button", {
    name: englishCopy["account.pictureRemove"],
  });
  const menu = row.closest(".overflow-menu-items");
  if (!menu) throw new Error("the row stands in no menu");
  const trigger = page.getByRole("button", {
    name: englishCopy["account.pictureEdit"],
  });
  await waitFor(() =>
    expect(Math.round(menu.getBoundingClientRect()[edge])).toBe(
      Math.round(trigger.getBoundingClientRect()[edge]),
    ),
  );
}

export const CompactMenuOpen: Story = {
  ...CompactFilled,
  play: async (context) => {
    // browser: layout, in the row the menu ends where its button ends
    await expectMenuEdge(context, "right");
  },
};

// Fullscreen: a padded frame leaves the card too narrow for the menu to start there.
export const CompactMenuOpenPhone: Story = {
  ...CompactFilled,
  parameters: { layout: "fullscreen" },
  // Written out, not spread: fe-uat reads a story's tags from its own literal.
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async (context) => {
    // browser: layout, under the content the menu starts where its button starts
    const slot = within(context.canvasElement);
    const facts = slot.getByRole("heading").parentElement;
    const button = slot.getByRole("button", {
      name: englishCopy["account.pictureEdit"],
    });
    if (!facts) throw new Error("nothing stands beside the picture");
    await expect(button.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      facts.getBoundingClientRect().bottom,
    );
    await expectMenuEdge(context, "left");
  },
};

export const CompactUploading: Story = {
  ...Compact,
  args: { ...Compact.args, uploading: true },
};

export const CompactRefused: Story = {
  ...Compact,
  args: { ...Compact.args, refusal: englishCopy["account.pictureTooLarge"] },
  play: async ({ canvasElement }) => {
    // browser: layout, the refusal stands clear of the button and under the content
    const canvas = within(canvasElement);
    const refusal = (await canvas.findByRole("alert")).getBoundingClientRect();
    const button = canvas
      .getByRole("button", { name: englishCopy["account.pictureAdd"] })
      .getBoundingClientRect();
    const heading = canvas.getByRole("heading").getBoundingClientRect();
    await expect(refusal.top).toBeGreaterThanOrEqual(button.bottom);
    await expect(Math.round(refusal.left)).toBe(Math.round(heading.left));
  },
};

export const CompactRefusedPhone: Story = {
  ...CompactRefused,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const CompactLongName: Story = {
  ...Compact,
  args: {
    ...Compact.args,
    children: (
      <Beside
        name="Maximiliane Alexandra von Hohenstein-Wittelsbach-Schwarzenberg"
        email="maximiliane-alexandra.von-hohenstein@vertrieb.beispielunternehmenmaschinenbau.example"
      />
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, a word with no break wraps inside the slot
    const slot = within(canvasElement).getByRole("group");
    await expect(slot.scrollWidth).toBeLessThanOrEqual(slot.clientWidth);
  },
};

export const CompactLongNamePhone: Story = {
  ...CompactLongName,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The veil says a press or a drop changes the picture.
export const CompactDraggedOver: Story = {
  ...CompactFilled,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, the veil shows while a file is held over the picture
    const input = canvasElement.querySelector("input[type=file]");
    const veil = canvasElement.querySelector(".image-slot-veil");
    if (!input || !veil) throw new Error("the slot drew no input or no veil");
    await expect(getComputedStyle(veil).opacity).toBe("0");
    fireEvent.dragOver(input);
    await waitFor(() => expect(getComputedStyle(veil).opacity).toBe("1"));
  },
};
