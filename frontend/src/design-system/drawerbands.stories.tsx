// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId, useState } from "react";
import { expect, screen, waitFor, within } from "storybook/test";
import { Badge, Button, Field, Modal, TextInput } from "./atoms";
import { DrawerBody, DrawerFoot, DrawerHead } from "./drawerbands";
import { Heading } from "./heading";

const meta: Meta<typeof DrawerHead> = {
  title: "Components/Overlays and layering/Drawer bands",
  component: DrawerHead,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof DrawerHead>;

// A claim per 12px of window: each is a line or more, so the body overflows
// at any canvas height.
const claims = () =>
  Array.from(
    { length: Math.ceil(window.innerHeight / 12) },
    (_, n) =>
      `Claim ${n + 1}: Globex GmbH named a procurement lead on its careers page, quoted with the date it was read.`,
  );

function BandedDrawer({ wide }: Readonly<{ wide: boolean }>) {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Button variant="primary" onClick={() => setOpen(true)}>
        Open the drawer
      </Button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent={wide ? "drawer-reading" : "drawer"}
      >
        <DrawerHead mark={<Badge>Public sources only</Badge>}>
          <Heading size="large" id={titleId} className="t-h2 modal-title">
            Research on Anna Brandt
          </Heading>
        </DrawerHead>
        <DrawerBody>
          {claims().map((claim) => (
            <p key={claim} className="t-body">
              {claim}
            </p>
          ))}
        </DrawerBody>
        <DrawerFoot>
          <span className="t-caption">Nothing is saved until you map it.</span>
          <Button variant="primary" onClick={() => setOpen(false)}>
            Save 3 claims
          </Button>
        </DrawerFoot>
      </Modal>
    </>
  );
}

// A form drawer: its body is the field stack and its foot the action row. The
// dialog footer pin leaves a band-body stack alone; the bands pin themselves.
function FormBandedDrawer() {
  const titleId = useId();
  return (
    <Modal
      open
      onClose={() => undefined}
      labelledBy={titleId}
      intent="drawer-reading"
    >
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          Map a claim
        </Heading>
      </DrawerHead>
      <DrawerBody className="form-stack">
        <Field label="Field on the record">
          {(control) => <TextInput {...control} defaultValue="Buying role" />}
        </Field>
        <Field label="Value">
          {(control) => (
            <TextInput {...control} defaultValue="Procurement lead" />
          )}
        </Field>
      </DrawerBody>
      <DrawerFoot className="actions">
        <Button variant="ghost">Cancel</Button>
        <Button variant="primary">Map claim</Button>
      </DrawerFoot>
    </Modal>
  );
}

const bodyScrollsToItsEnd = async () => {
  // browser: layout, the body scrolls between a head and a foot that stay put
  const dialog = await screen.findByRole("dialog", {
    name: "Research on Anna Brandt",
  });
  const body = dialog.querySelector<HTMLElement>(".drawer-body");
  if (!body) throw new Error("The drawer drew no body band.");
  await Promise.allSettled(
    document.getAnimations().map((motion) => motion.finished),
  );
  await expect(body.scrollHeight).toBeGreaterThan(body.clientHeight);
  const save = within(dialog).getByRole("button", { name: "Save 3 claims" });
  const footTop = save.getBoundingClientRect().top;
  body.scrollTop = body.scrollHeight;
  const last = within(body)
    .getAllByText(/^Claim \d+:/)
    .at(-1);
  if (!last) throw new Error("The drawer body drew no claims.");
  await waitFor(() =>
    expect(last.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      body.getBoundingClientRect().bottom + 1,
    ),
  );
  await expect(save.getBoundingClientRect().top).toBe(footTop);
  await expect(save.getBoundingClientRect().bottom).toBeLessThanOrEqual(
    dialog.getBoundingClientRect().bottom,
  );
};

/** The reading drawer's three bands, each paying its own inset to the
 *  drawer's edge. */
export const Banded: Story = {
  render: () => <BandedDrawer wide />,
  play: bodyScrollsToItsEnd,
};

/** The standard drawer: the drawer's padding frames the three bands, and the
 *  body scrolls between the head and the foot. */
export const Standard: Story = {
  render: () => <BandedDrawer wide={false} />,
  play: bodyScrollsToItsEnd,
};

export const BandedDark: Story = { ...Banded, globals: { theme: "dark" } };

const holdsItsWidth = async () => {
  // browser: layout, the bands stay inside the drawer and it never scrolls sideways
  const dialog = await screen.findByRole("dialog", { name: "Map a claim" });
  await Promise.allSettled(
    document.getAnimations().map((motion) => motion.finished),
  );
  const body = dialog.querySelector<HTMLElement>(".drawer-body");
  if (!body) throw new Error("The drawer drew no body band.");
  await expect(dialog.scrollWidth).toBeLessThanOrEqual(dialog.clientWidth);
  // A stack pin that reaches the body band pulls it past both drawer edges.
  const band = body.getBoundingClientRect();
  const drawer = dialog.getBoundingClientRect();
  await expect(band.left).toBeGreaterThanOrEqual(drawer.left);
  await expect(band.right).toBeLessThanOrEqual(drawer.right);
};

/** A form in the reading drawer: the body band is the field stack and the
 *  foot band the action row, and the drawer never scrolls sideways. */
export const FormBands: Story = {
  render: () => <FormBandedDrawer />,
  play: holdsItsWidth,
};

function ThreeVerbDrawer() {
  const titleId = useId();
  return (
    <Modal open onClose={() => undefined} labelledBy={titleId} intent="drawer">
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          New contact
        </Heading>
      </DrawerHead>
      <DrawerBody className="form-stack">
        <Field label="Full name">
          {(control) => <TextInput {...control} />}
        </Field>
      </DrawerBody>
      <DrawerFoot className="actions">
        <Button variant="ghost">Cancel</Button>
        <Button variant="ghost">Create and add another</Button>
        <Button variant="primary">Create contact</Button>
      </DrawerFoot>
    </Modal>
  );
}

/** On a phone a foot of three verbs stacks them full-width, the confirm on top. */
export const ThreeVerbFootPhone: Story = {
  render: () => <ThreeVerbDrawer />,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async () => {
    // browser: layout, the three verbs stack full-width with the confirm on top
    const dialog = await screen.findByRole("dialog", { name: "New contact" });
    await Promise.allSettled(
      document.getAnimations().map((motion) => motion.finished),
    );
    const [cancel, another, confirm] = within(dialog)
      .getAllByRole("button")
      .filter((button) => button.closest(".drawer-foot"))
      .map((button) => button.getBoundingClientRect());
    if (!cancel || !another || !confirm)
      throw new Error("The foot drew no verbs.");
    await expect(confirm.bottom).toBeLessThanOrEqual(another.top);
    await expect(another.bottom).toBeLessThanOrEqual(cancel.top);
    await expect(confirm.width).toBe(cancel.width);
  },
};

/** On a wider screen the same foot keeps its one row. */
export const ThreeVerbFoot: Story = {
  render: () => <ThreeVerbDrawer />,
};
