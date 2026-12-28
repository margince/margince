// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { Button } from "./atoms";
import {
  type ToastOptions,
  ToastProvider,
  ToastRegion,
  useToast,
} from "./toast";

/**
 * The transient confirmation, fixed to the foot of the viewport.
 *
 * ## When a write gets one
 *
 * The bar is whether the reader can otherwise tell it worked. A toast for
 * something already visible on screen is noise, and noise is what teaches contacts
 * to stop reading the region that will one day carry something they need.
 *
 * **Show one** when the write succeeded and its result is NOT visible: a setting
 * saved, a background job queued, a bulk action over rows the reader cannot all
 * see, a value written from a control that already showed the new value before
 * the server agreed to it.
 *
 * **Show nothing** when the surface already answers: a row leaves the list, a
 * field updates in place, a modal closes onto the record it just created, the
 * reader is navigated somewhere that proves it.
 *
 * **Errors go inline where they have a home** — a field, a form, the card that
 * failed. A toast is for a refusal with nowhere else to land, and it takes
 * `tone: "danger"`, because the green completion dot the default tone draws
 * says the opposite of what the sentence says.
 *
 * **An action is offered only where an inverse write actually exists.** A
 * contact, company or deal archive comes back through
 * `POST /records/{entity_type}/{id}/history/{audit_id}/restore`, and pipelines,
 * lists, tags and roles have their own `/restore`; a merge or a send has none.
 * An Undo with nothing behind it is worse than no Undo, because the reader
 * stops looking for the real way back.
 *
 * **An Undo replaces a confirm only where the inverse is exact**: one call puts
 * the prior state back with nothing lost, as un-hiding a deal file, putting a
 * tag back on a record and putting a record back on a Shortlist do. A way back
 * that re-stamps who added it, drops a note, needs a reason, reaches someone
 * outside or changes access keeps its `ConfirmModal`.
 */
const meta: Meta<typeof ToastRegion> = {
  title: "Components/Messaging/Toast",
  component: ToastRegion,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <ToastProvider>
          <Story />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof ToastRegion>;

/**
 * Live, because the region's whole subject is timing: a confirmation withdraws
 * itself, one carrying an Undo lasts longer, and hovering either stops the clock.
 * None of that is visible in a static frame.
 */
function Bench({
  label,
  message,
  options,
  extra,
}: Readonly<{
  label: string;
  message: string;
  options?: ToastOptions;
  extra?: ReactNode;
}>) {
  const toast = useToast();
  return (
    <>
      <Button onClick={() => toast.show(message, options)}>{label}</Button>
      {extra}
    </>
  );
}

/**
 * A completion. The green dot belongs to the MESSAGE rather than to the region:
 * the same region carries a save that worked and a save that was refused, and a
 * tick beside a refusal says the opposite of what the sentence says.
 *
 * It withdraws itself after 3.5 seconds — unless a pointer is over it or focus
 * is inside it, which stops the clock and hands the full life back when the
 * reader moves away.
 */
export const Completion: Story = {
  render: () => <Bench label="Save" message="Signature saved." />,
};

/**
 * Every tone the region draws, one after another. The dot is the message's own
 * claim about itself — a completion, a caveat, work still running, something
 * the reader has just been given — and every message carries one, because the
 * arrangement this replaces could only turn the dot OFF, which drew the
 * messages that mattered most with the least.
 */
export const Tones: Story = {
  render: () => (
    <div style={{ display: "grid", gap: "var(--space-2)" }}>
      <Bench
        label="Report"
        message="Nine contacts are being re-read."
        options={{ tone: "info" }}
      />
      <Bench label="Completion" message="Signature saved." />
      <Bench
        label="Caveat"
        message="Saved, but two fields were left blank."
        options={{ tone: "warning" }}
      />
      <Bench
        label="Refusal"
        message="That did not save."
        options={{ tone: "danger" }}
      />
      <Bench
        label="Something new"
        message="Deal Rooms are available on this plan."
        options={{ tone: "discovery" }}
      />
    </div>
  ),
};

/** A refusal wears the danger dot, and stays until it is put down. */
export const Refusal: Story = {
  render: () => (
    <Bench
      label="Save without a stage"
      message="A deal needs a stage before it can be saved."
      options={{ tone: "danger", sticky: true }}
    />
  ),
};

/**
 * The verb, which is what this exists for. A toast carrying one stays about
 * eight seconds, and not at all while the pointer or focus is on it.
 *
 * Pressing it runs the inverse write and puts the message down — a message still
 * offering an action it has already taken is a second press waiting to happen.
 */
export const CarryingAnUndo: Story = {
  render: () => (
    <Bench
      label="Hide a file"
      message="Hidden from this deal"
      options={{
        action: { kind: "undo", label: "Undo", onAct: () => {} },
      }}
    />
  ),
};

/**
 * A message the reader has not answered is never taken away by one that is only
 * reporting. Press both: the archive keeps the region until it goes, and the
 * save waits its turn behind it.
 */
export const AVerbOutranksAReport: Story = {
  render: () => (
    <Bench
      label="Archive"
      message="Contract archived."
      options={{ action: { kind: "undo", label: "Undo", onAct: () => {} } }}
      extra={<QueuedBehind />}
    />
  ),
};

function QueuedBehind() {
  const toast = useToast();
  return (
    <Button variant="ghost" onClick={() => toast.show("Settings saved.")}>
      Save a setting
    </Button>
  );
}

/**
 * A refusal is never kept waiting behind a verb. Hide a file, then refuse the
 * next one. The refusal takes the region at once, and the Undo waits second
 * with its full eight seconds still ahead.
 */
export const ARefusalOutranksAVerb: Story = {
  render: () => (
    <Bench
      label="Hide a file"
      message="Hidden from this deal"
      options={{ action: { kind: "undo", label: "Undo", onAct: () => {} } }}
      extra={
        <Bench
          label="Hide another"
          message="That file could not be hidden."
          options={{ tone: "danger", sticky: true }}
        />
      }
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the refusal takes the region only after the two presses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Hide a file" }),
    );
    await userEvent.click(canvas.getByRole("button", { name: "Hide another" }));
    await screen.findByText("That file could not be hidden.");
  },
};

/**
 * An undo that fails after a newer one arrived. The newer one stays, and the
 * failure follows it without its Retry, which could take back the later choice.
 */
export const AFailedUndoWaitsForANewerOne: Story = {
  render: () => (
    <Bench
      label="Hide a file"
      message="Hidden from this deal"
      options={{ action: { kind: "undo", label: "Undo", onAct: () => {} } }}
      extra={
        <Bench
          label="Fail an earlier undo"
          message="That file could not be put back."
          options={{
            tone: "danger",
            action: {
              kind: "undo",
              label: en["common.retry"],
              onAct: () => {},
            },
          }}
        />
      }
    />
  ),
  play: async ({ canvasElement }) => {
    // state: the failure is on screen only after both presses and a close
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Hide a file" }),
    );
    await userEvent.click(
      canvas.getByRole("button", { name: "Fail an earlier undo" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: en["common.close"] }),
    );
    await screen.findByText("That file could not be put back.");
  },
};

/**
 * Closing hands focus back to the control that had it. A mouse press leaves the
 * page where the reader scrolled it; a key brings that control back into view.
 */
export const ClosingHandsFocusBack: Story = {
  render: () => (
    <div style={{ minHeight: "300vh" }}>
      <Bench
        label="Hide a file"
        message="Hidden from this deal"
        options={{ action: { kind: "undo", label: "Undo", onAct: () => {} } }}
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, where the page is scrolled to after a close
    const hide = await within(canvasElement).findByRole("button", {
      name: "Hide a file",
    });
    const showThenScroll = async () => {
      await userEvent.click(hide);
      const close = await screen.findByRole("button", { name: "Close" });
      window.scrollTo(0, document.body.scrollHeight);
      await waitFor(() =>
        expect(hide.getBoundingClientRect().bottom).toBeLessThan(0),
      );
      return close;
    };
    const clicked = await showThenScroll();
    const scrolledTo = window.scrollY;
    await userEvent.click(clicked);
    await waitFor(() => expect(hide).toHaveFocus());
    await expect(window.scrollY).toBe(scrolledTo);

    (await showThenScroll()).focus({ preventScroll: true });
    await userEvent.keyboard("{Enter}");
    await waitFor(() => expect(hide).toHaveFocus());
    await expect(hide.getBoundingClientRect().top).toBeGreaterThanOrEqual(0);
  },
};

/**
 * The long-content case, at the width a record name can reach. The sentence
 * wraps and the box stops at its own ceiling; the mark and the verbs beside it
 * keep their width, so the control never gets squeezed out by the words.
 */
export const LongContent: Story = {
  render: () => (
    <Bench
      label="Archive a long one"
      message="Archived “Nordwest Maschinenbau Vertriebsgesellschaft mbH & Co. KG — Rahmenvertrag 2026”."
      options={{ action: { kind: "undo", label: "Undo", onAct: () => {} } }}
    />
  ),
};

/** On a phone a short verb keeps one line, and a long one wraps beside its sentence. */
export const LongVerbPhone: Story = {
  tags: ["uat-phone"],
  globals: { viewport: { value: "phone" } },
  render: () => (
    <Bench
      label="Create a duplicate"
      message="A company with this name already exists."
      options={{
        tone: "warning",
        action: {
          kind: "open",
          label: en["dedupe.viewExisting"],
          onAct: () => {},
        },
      }}
      extra={
        <Bench
          label="Assign leads away"
          message="Ada Example and Ben Example are now with Cara Example."
          options={{
            action: {
              kind: "open",
              label: en["list.showAll"],
              onAct: () => {},
            },
          }}
        />
      }
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a short verb keeps one line and a long one wraps
    const verbOf = async (press: string, verb: string) => {
      await userEvent.click(
        await within(canvasElement).findByRole("button", { name: press }),
      );
      const button = await screen.findByRole("button", { name: verb });
      const words = document.createRange();
      words.selectNodeContents(button);
      return { button, lines: words.getClientRects().length };
    };
    const short = await verbOf("Assign leads away", en["list.showAll"]);
    await expect(short.lines).toBe(1);
    await userEvent.click(short.button);
    const long = await verbOf("Create a duplicate", en["dedupe.viewExisting"]);
    await expect(long.lines).toBeGreaterThan(1);
  },
};
