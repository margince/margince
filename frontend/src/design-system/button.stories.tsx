// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type CSSProperties, useState } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Button, TextInput } from "./atoms";
import { Bell, Plus, RefreshCw, Trash2 } from "./icons";
import { ProviderMark } from "./provider-mark";
import { QuietVerbs } from "./verbvolume";

const meta: Meta<typeof Button> = {
  title: "Components/Forms and input/Button",
  component: Button,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof Button>;

const row: CSSProperties = {
  display: "flex",
  gap: "0.75rem",
  alignItems: "center",
  flexWrap: "wrap",
};
const stack: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "1rem",
};

// Height, icon size, width floor and focus ring each look fine one variant at a
// time; only a row of every axis shows them disagreeing.
export const EveryAxis: Story = {
  render: () => (
    <div style={stack}>
      <div style={stack}>
        <span className="t-label">Variants</span>
        <div style={row}>
          <Button variant="primary">Save</Button>
          <Button variant="ghost">Cancel</Button>
          <Button variant="danger">Delete</Button>
          <Button variant="ai">Draft a reply</Button>
          <Button variant="aiQuiet">Shorter</Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">The secondary text affordance</span>
        <div style={row}>
          <Button variant="primary">Save changes</Button>
          <a className="link-button" href="#link-button-story">
            Download the signed PDF
          </a>
          <button type="button" className="link-button">
            View existing
          </button>
          <button type="button" className="link-button">
            <Plus aria-hidden />
            Add another
          </button>
          <Button variant="link">Make private</Button>
          <Button variant="link" pending>
            Make private
          </Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">With an icon</span>
        <div style={row}>
          <Button variant="primary">
            <Plus aria-hidden />
            Add contact
          </Button>
          <Button variant="ghost">
            <RefreshCw aria-hidden />
            Reconnect
          </Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">
          Icon only — square, and named for a reader
        </span>
        <div style={row}>
          <Button variant="primary" iconOnly aria-label="Add contact">
            <Plus aria-hidden />
          </Button>
          <Button variant="ghost" iconOnly aria-label="Reconnect">
            <RefreshCw aria-hidden />
          </Button>
          <Button variant="bare" iconOnly aria-label="Notifications">
            <Bell aria-hidden />
          </Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">Short labels keep the width floor</span>
        <div style={row}>
          <Button variant="ghost">No</Button>
          <Button variant="primary">Yes</Button>
          <Button variant="ghost">Add</Button>
          <Button variant="primary">Save</Button>
          <Button variant="ghost">Disconnect this inbox</Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">Beside a field, which is the same box</span>
        <div style={row}>
          <TextInput
            aria-label="Address to invite"
            defaultValue="ops@example.com"
            style={{ inlineSize: "16rem" }}
          />
          <Button variant="primary">Invite</Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">
          Refused, disabled, and the icon affordance
        </span>
        <div style={row}>
          <Button variant="primary" reason="Connect an inbox first.">
            Send
          </Button>
          <Button variant="ghost" disabled>
            Cancel
          </Button>
          <button type="button" className="iconbtn" aria-label="Remove">
            <Trash2 aria-hidden />
          </button>
        </div>
      </div>
      {/* The label stays put while it works: "Saving…" would rename the
          control the reader is standing on. */}
      <div style={stack}>
        <span className="t-label">
          Working — faded like refused, with the wait cursor and the mark
        </span>
        <div style={row}>
          <Button variant="primary" pending>
            Save
          </Button>
          <Button variant="ghost" pending>
            Reconnect
          </Button>
          <Button variant="ghost" iconOnly pending aria-label="Reconnect">
            <RefreshCw aria-hidden />
          </Button>
          <Button variant="link" pending>
            Show more evidence
          </Button>
          <Button
            variant="primary"
            pending
            busyLabel="Signing you in — this can take a moment."
          >
            Sign in
          </Button>
          <Button variant="primary" disabled>
            Save
          </Button>
        </div>
      </div>
      <div style={stack}>
        <span className="t-label">Refused wins over busy, both ways round</span>
        <div style={row}>
          <Button variant="primary" disabled pending>
            Save
          </Button>
          <Button variant="primary" pending reason="Connect an inbox first.">
            Send
          </Button>
        </div>
      </div>
      {/* No dim state greys a mark: another company's colours are not ours to
          recolour. */}
      <div style={stack}>
        <span className="t-label">
          Federated sign-in — offered, in flight, unavailable
        </span>
        <div style={{ ...stack, gap: "0.5rem", maxInlineSize: "20rem" }}>
          <Button variant="federated">
            <ProviderMark providerKey="google" />
            Continue with Google
          </Button>
          <Button variant="federated" disabled>
            <ProviderMark providerKey="google" />
            Continue with Google
          </Button>
          <Button variant="federated" unavailable>
            <ProviderMark providerKey="microsoft" />
            Continue with Microsoft
          </Button>
        </div>
      </div>
    </div>
  ),
};

export const DataLabelAlignment: Story = {
  render: () => (
    <div style={{ ...stack, maxInlineSize: "16rem" }}>
      {(["center", "start"] as const).map((align) => (
        <div key={align} style={stack}>
          <span className="t-label">align="{align}"</span>
          <p className="t-body" style={{ margin: 0 }}>
            Read from{" "}
            <Button variant="link" align={align} className="btn-valuelabel">
              Quarterly renewal for Thraud Logistics Holdings, Montreal office
            </Button>
          </p>
        </div>
      ))}
    </div>
  ),
};

// One filled button per screen, panel or card in hand; a row in a list has
// none. An AI verb fills only as a dialog's main step, and keeps its ✦ in both.
export const OneFillPerRegion: Story = {
  render: () => (
    <div style={stack}>
      <span className="t-label">A dialog that asks the model</span>
      <div style={row}>
        <Button variant="ai">Write the request</Button>
        <Button variant="ghost">Cancel</Button>
      </div>
      <span className="t-label">A card</span>
      <div style={row}>
        <Button variant="aiQuiet">Prepare</Button>
        <Button variant="ghost">Snooze</Button>
      </div>
      <span className="t-label">A row in a list</span>
      <QuietVerbs>
        <div style={row}>
          <Button variant="ai">Draft reply</Button>
          <Button variant="primary">Set next step</Button>
          <Button variant="ghost">Snooze</Button>
        </div>
      </QuietVerbs>
    </div>
  ),
};

// A ghost button that stays set: `aria-pressed` draws which one is on, words
// and glyphs alike, and a refused one keeps the state.
function ToggleRows() {
  const [cut, setCut] = useState("active");
  const [following, setFollowing] = useState(true);
  return (
    <div style={stack}>
      <div style={row}>
        <Button aria-pressed={cut === "all"} onClick={() => setCut("all")}>
          All contracts
        </Button>
        <Button
          aria-pressed={cut === "active"}
          onClick={() => setCut("active")}
        >
          Active only
        </Button>
        <Button aria-pressed disabled>
          Signed only
        </Button>
      </div>
      <div style={row}>
        <Button
          iconOnly
          aria-label="Follow"
          aria-pressed={following}
          onClick={() => setFollowing(!following)}
        >
          <Bell aria-hidden />
        </Button>
        <Button
          iconOnly
          aria-label="Keep in sync"
          aria-pressed={!following}
          onClick={() => setFollowing(!following)}
        >
          <RefreshCw aria-hidden />
        </Button>
      </div>
    </div>
  );
}

export const Toggles: Story = { render: () => <ToggleRows /> };

export const TogglesDark: Story = { ...Toggles, globals: { theme: "dark" } };

type EachState = Readonly<{
  waiting?: boolean;
  disabled?: boolean;
  reason?: string;
}>;

function EveryVariant({ name, ...state }: EachState & { name: string }) {
  return (
    <section style={row} aria-label={name}>
      <Button variant="primary" {...state}>
        Save
      </Button>
      <Button variant="ghost" {...state}>
        Cancel
      </Button>
      <Button variant="danger" {...state}>
        Delete
      </Button>
      <Button variant="ai" {...state}>
        Draft a reply
      </Button>
      <Button variant="aiQuiet" {...state}>
        Shorter
      </Button>
      <Button variant="link" {...state}>
        Make private
      </Button>
      <Button variant="bare" iconOnly {...state} aria-label="Notifications">
        <Bell aria-hidden />
      </Button>
      <div style={{ inlineSize: "16rem" }}>
        <Button variant="federated" {...state}>
          <ProviderMark providerKey="google" />
          Continue with Google
        </Button>
      </div>
    </section>
  );
}

/** The data a press needs is still loading and nothing was pressed: fill and
 *  ink at half, no busy mark, still focusable. The last one started a write. */
export const WaitingOnItsData: Story = {
  render: () => (
    <div style={stack}>
      <span className="t-label">Live</span>
      <EveryVariant name="Live" />
      <span className="t-label">Waiting</span>
      <EveryVariant name="Waiting" waiting />
      <span className="t-label">Waiting, with a write this button started</span>
      <div style={row}>
        <Button variant="primary" waiting pending busyLabel="Saving…">
          Save
        </Button>
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, keyboard focus keeps the ring whole
    const canvas = within(canvasElement);
    const row = (name: string) => within(canvas.getByRole("region", { name }));
    const live = row("Live").getByRole("button", { name: "Save" });
    const waiting = row("Waiting").getByRole("button", { name: "Save" });
    row("Waiting").getByRole("button", { name: "Cancel" }).focus();
    await userEvent.tab({ shift: true });
    await expect(waiting).toHaveFocus();
    await expect(getComputedStyle(waiting).opacity).toBe("1");
    await expect(getComputedStyle(waiting).backgroundColor).not.toBe(
      getComputedStyle(live).backgroundColor,
    );
  },
};

/** A sentence refuses the button: the fade of `disabled`, and still a tab stop.
 *  Hover, focus or a tap shows the sentence; here the first has the focus. */
export const RefusedWithASentence: Story = {
  render: () => (
    <div style={stack}>
      <span className="t-label">Disabled without a sentence</span>
      <EveryVariant name="Disabled" disabled />
      <span className="t-label">Refused with one</span>
      <EveryVariant name="Refused" reason="Connect an inbox first." />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, the ring stays whole and the tip stands on top
    const refused = within(
      within(canvasElement).getByRole("region", { name: "Refused" }),
    ).getByRole("button", { name: "Save" });
    await userEvent.tab();
    await expect(refused).toHaveFocus();
    await expect(getComputedStyle(refused).opacity).toBe("1");
    const tip = await screen.findByRole("tooltip");
    await expect(tip).toHaveTextContent("Connect an inbox first.");
    await waitFor(() => expect(getComputedStyle(tip).opacity).toBe("1"));
  },
};

export const RefusedWithASentenceDark: Story = {
  ...RefusedWithASentence,
  globals: { theme: "dark" },
};

export const RefusedWithASentencePhone: Story = {
  ...RefusedWithASentence,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function SendsOnce() {
  const [sent, setSent] = useState(false);
  return (
    <Button
      reason={sent ? "Already sent." : undefined}
      onClick={() => setSent(true)}
    >
      Send
    </Button>
  );
}

/** Its own press refuses it: the focus stays, and the sentence shows at once. */
export const RefusedByItsOwnPress: Story = {
  render: () => <SendsOnce />,
  play: async ({ canvasElement }) => {
    // browser: focus, the swapped node drops it to the page and gets it back
    const send = () =>
      within(canvasElement).getByRole("button", { name: "Send" });
    send().focus();
    await userEvent.keyboard("{Enter}");
    await waitFor(() => expect(send()).toHaveAttribute("aria-disabled"));
    await waitFor(() => expect(send()).toHaveFocus());
    await expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Already sent.",
    );
  },
};
