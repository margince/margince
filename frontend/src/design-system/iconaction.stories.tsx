import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, screen, userEvent, within } from "storybook/test";
import { Button } from "./atoms";
import { IconAction } from "./iconaction";
import {
  CalendarDays,
  Info,
  Mail,
  MoreHorizontal,
  PenLine,
  Phone,
} from "./icons";
import { ProviderMark } from "./provider-mark";

// The verb whose glyph is its whole label, and the row it belongs to. Hover or
// focus one and its name appears — the same string `aria-label` carries, so a
// pointer reader and a screen reader are told the same thing.

const meta: Meta<typeof IconAction> = {
  title: "Components/Forms and input/Icon action",
  component: IconAction,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof IconAction>;

export const Default: Story = {
  args: {
    label: "Call",
    icon: <Phone size={15} aria-hidden="true" />,
  },
};

// A record header the way the rule shapes it: ONE labelled primary saying what
// this page is for, then the verbs a reader already knows from their glyph, then
// the overflow for everything whose consequence has to be read before it is
// pressed. The labelled button is the widest thing in the row on purpose.
export const InARecordHeader: Story = {
  render: () => (
    <div
      style={{
        display: "flex",
        gap: "var(--space-2)",
        alignItems: "center",
        flexWrap: "wrap",
      }}
    >
      <Button variant="primary">
        <Mail aria-hidden="true" />
        Email
      </Button>
      <IconAction label="Call" icon={<Phone aria-hidden="true" />} />
      <IconAction
        label="See meetings"
        icon={<CalendarDays aria-hidden="true" />}
      />
      <IconAction label="Edit" icon={<PenLine aria-hidden="true" />} />
      <IconAction
        label="More actions"
        icon={<MoreHorizontal aria-hidden="true" />}
      />
    </div>
  ),
};

// In a list's row: no edge and no fill at rest, the ground on hover and focus.
export const Bare: Story = {
  args: {
    label: "Edit",
    icon: <PenLine aria-hidden="true" />,
    variant: "bare",
  },
};

// A glyph that goes somewhere rather than doing something here: a link with
// the same square, name and tip.
export const Link: Story = {
  args: {
    label: "Call",
    icon: <Phone size={15} aria-hidden="true" />,
    href: "tel:+493012345678",
  },
};

// A glyph to another site (a messenger's chat), opened in a new tab.
export const OffsiteLink: Story = {
  args: {
    label: "Open chat in WhatsApp",
    icon: <ProviderMark providerKey="whatsapp" />,
    href: "https://wa.me/493012345678",
    offsite: true,
  },
};

// Refused, and saying why: faded, and still a tab stop. The tip has the sentence
// on hover, focus and tap, and a screen reader hears it as the description.
export const Refused: Story = {
  args: {
    label: "Call",
    icon: <Phone size={15} aria-hidden="true" />,
    reason: "This contact has no phone number.",
  },
};

// The refused glyph with the focus on it: its name, then why.
export const RefusedWithFocus: Story = {
  args: Refused.args,
  play: async ({ canvasElement }) => {
    // browser: css-visibility, the ring stays whole beside the open tip
    await userEvent.tab();
    const call = within(canvasElement).getByRole("button", { name: "Call" });
    await expect(call).toHaveFocus();
    await expect(getComputedStyle(call).opacity).toBe("1");
    await expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Call. This contact has no phone number.",
    );
  },
};

// Refused by a sentence the page states. The tip shows it; the description
// points at the page's copy.
export const RefusedByThePage: Story = {
  render: () => (
    <>
      <IconAction
        label="Write"
        icon={<Mail aria-hidden="true" />}
        reasonId="refused-by-page"
      />
      <p id="refused-by-page" className="t-caption">
        No address and no thread to reply to.
      </p>
    </>
  ),
};

// A verb a key also presses: the key is named to a screen reader and draws nothing.
export const WithKeyShortcut: Story = {
  args: {
    label: "Email",
    icon: <Mail size={15} aria-hidden="true" />,
    keyShortcuts: "m",
  },
};

// Mid-write: faded, with a turning mark and the wait cursor.
export const Pending: Story = {
  args: {
    label: "Call",
    icon: <Phone size={15} aria-hidden="true" />,
    pending: true,
  },
};

// Held, with nothing to say. The precondition is "not yet" rather than a fact
// about this reader or this record — the quiet verbs of a row wait out the
// write its primary started — so there is no sentence to point at and `reason`
// would owe one. Hover still names it: the handlers ride the wrapping span, not
// the disabled control inside it.
export const Held: Story = {
  args: {
    label: "Call",
    icon: <Phone size={15} aria-hidden="true" />,
    disabled: true,
  },
};

// Inside a line of text, beside the words it explains: the square keeps its
// whole target and takes one line box, so the line is as tall as its neighbour.
export const Inline: Story = {
  render: () => (
    <div>
      <p>
        Qualify{" "}
        <IconAction
          inline
          label="Explain Qualify"
          icon={<Info aria-hidden="true" />}
        />
      </p>
      <p>Proposal</p>
    </div>
  ),
};

// A glyph that OPENS the region under it, as a report's explain does: the
// state is a disclosure, expanded or not, naming the region it controls.
function DisclosureDemo() {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <IconAction
        label="Explain this number"
        icon={<Info aria-hidden="true" />}
        disclosure={{ expanded: open, controls: "iconaction-derivation" }}
        onClick={() => setOpen((value) => !value)}
      />
      <p id="iconaction-derivation" hidden={!open}>
        Sum over 7 open deals, converted to EUR.
      </p>
    </div>
  );
}

export const Disclosure: Story = {
  render: () => <DisclosureDemo />,
};
