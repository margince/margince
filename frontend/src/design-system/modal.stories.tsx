import type { Meta, StoryObj } from "@storybook/react-vite";
import { type ReactNode, useId, useState } from "react";
import { expect, screen, userEvent, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { navigateReplacing } from "../lib/router";
import { useShortcutDispatcher } from "../lib/shortcuts";
import { replaceDial } from "../lib/urlstate";
import {
  Button,
  Field,
  Modal,
  SectionHeader,
  Textarea,
  TextInput,
} from "./atoms";
import { DrawerBody, DrawerFoot, DrawerHead } from "./drawerbands";
import { Heading } from "./heading";
import type { DrawerSpan, ModalIntent } from "./modal";

// fe-uat (frontend/scripts/fe-uat.mjs) maps modal.tsx → modal.stories.tsx and
// fails a change to modal.tsx whose stories here do not render clean.
//
// Every one of these opens ON MOUNT, because a dialog rendered closed
// screenshots as an empty canvas. The trigger stays so the reader can reopen it
// after dismissing, which is also the only way to see the surface arrive.
const meta: Meta = {
  title: "Components/Overlays and layering/Modal",
  component: Modal,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

// The record a dialog opens over, so the scrim has a page to darken and a
// drawer has a page to sit beside.
function Behind({ onOpen }: Readonly<{ onOpen: () => void }>) {
  return (
    <>
      <SectionHeader title="Globex GmbH" />
      <p className="t-body">
        Anna Brandt replied on Tuesday and is waiting on pricing. Nobody has
        written since.
      </p>
      <Button variant="primary" onClick={onOpen}>
        Open
      </Button>
    </>
  );
}

function IntentDemo({
  intent,
  title,
  verb,
  danger = false,
  closeReason,
  children,
}: Readonly<{
  intent: ModalIntent;
  title: string;
  verb: string;
  danger?: boolean;
  closeReason?: string;
  children: ReactNode;
}>) {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent={intent}
        closeReason={closeReason}
      >
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          {title}
        </Heading>
        <div className="form-stack">{children}</div>
        <div className="actions">
          <Button onClick={() => setOpen(false)}>Cancel</Button>
          <Button
            variant={danger ? "danger" : "primary"}
            onClick={() => setOpen(false)}
          >
            {verb}
          </Button>
        </div>
      </Modal>
    </>
  );
}

const opens = (name: string) => async () => {
  // state: the demo's own state opens the dialog, no arg does
  const dialog = within(await screen.findByRole("dialog", { name }));
  await dialog.findByRole("button", { name: "Close" });
};

/** A yes/no before something irreversible: 440px, and a card on a phone. */
export const Confirm: Story = {
  render: () => (
    <IntentDemo
      intent="confirm"
      title="Merge these companies?"
      verb="Merge"
      danger
    >
      <p className="t-caption">
        Globex GmbH keeps its record; the duplicate's activities, deals and
        contacts move onto it. This cannot be undone.
      </p>
    </IntentDemo>
  ),
  play: opens("Merge these companies?"),
};

/** A close control that explains itself stays inside the box, under the button. */
export const CloseReason: Story = {
  render: () => (
    <IntentDemo
      intent="form"
      title="Your recovery codes"
      verb="Done"
      closeReason="Save the codes, then choose Done."
    >
      <p className="t-body">
        Each code works once if you lose your phone. Keep them somewhere safe.
      </p>
      <p className="t-body">
        The first code on the list is the one to try when you are locked out.
      </p>
    </IntentDemo>
  ),
  play: opens("Your recovery codes"),
};

export const PhoneCloseReason: Story = {
  ...CloseReason,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function ContactFields({ more = false }: Readonly<{ more?: boolean }>) {
  const names = more
    ? ["First name", "Last name", "Email", "Phone", "Job title", "Company"]
    : ["First name", "Last name", "Email", "Phone"];
  return (
    <>
      {names.map((label) => (
        <Field key={label} label={label}>
          {(control) => <TextInput {...control} />}
        </Field>
      ))}
      <Field label="Note" hint="Read by whoever picks the account up next.">
        {(control) => <Textarea {...control} />}
      </Field>
    </>
  );
}

/** A short form a reader fills and leaves: 600px, a sheet on a phone. */
export const Form: Story = {
  render: () => (
    <IntentDemo intent="form" title="New contact at Globex" verb="Save contact">
      <ContactFields />
    </IntentDemo>
  ),
  play: opens("New contact at Globex"),
};

function DiscardQuestionDemo({
  unsavedBody,
}: Readonly<{ unsavedBody?: string }>) {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="form"
        unsaved
        unsavedBody={unsavedBody}
      >
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          New contact at Globex
        </Heading>
        <div className="form-stack">
          <ContactFields />
        </div>
      </Modal>
    </>
  );
}

const closes = (name: string) => async () => {
  // state: the question opens only on a close attempt, no arg reaches it
  const dialog = within(await screen.findByRole("dialog", { name }));
  await userEvent.click(await dialog.findByRole("button", { name: "Close" }));
  await screen.findByRole("dialog", { name: englishCopy["unsaved.title"] });
};

/** A draft with no wording of its own: the way back is "Keep editing". */
export const DiscardQuestion: Story = {
  render: () => <DiscardQuestionDemo />,
  play: closes("New contact at Globex"),
};

/** A caller that names what closing loses: the way back is "Cancel". */
export const DiscardQuestionWithBody: Story = {
  render: () => (
    <DiscardQuestionDemo unsavedBody="Closing discards the contact you started." />
  ),
  play: closes("New contact at Globex"),
};

function CommitDemo() {
  useShortcutDispatcher();
  const [saved, setSaved] = useState(false);
  const titleId = useId();
  const formId = useId();
  return (
    <>
      <p className="t-body">{saved ? "Saved" : "Not saved yet"}</p>
      <Modal open onClose={() => undefined} labelledBy={titleId} intent="form">
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          Rename Globex
        </Heading>
        <form
          id={formId}
          className="form-stack"
          onSubmit={(event) => {
            event.preventDefault();
            setSaved(true);
          }}
        >
          <Field label="Name">
            {(control) => <TextInput {...control} defaultValue="Globex" />}
          </Field>
        </form>
        <div className="actions">
          <Button onClick={() => undefined}>Cancel</Button>
          <Button variant="primary" type="submit" form={formId}>
            Save
          </Button>
        </div>
      </Modal>
    </>
  );
}

/** Cmd/Ctrl+Enter from a field presses the form's submit. */
export const FormSubmitsOnCommit: Story = {
  render: () => <CommitDemo />,
};

function PageChangeDemo() {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="form"
      >
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          Filter Globex deals
        </Heading>
        <div className="actions">
          <Button onClick={() => replaceDial("stage", "won")}>
            Show won deals
          </Button>
          <Button
            variant="primary"
            onClick={() => navigateReplacing({ screen: "contacts" })}
          >
            Go to contacts
          </Button>
        </div>
      </Modal>
    </>
  );
}

/** A dial of the page keeps the dialog; another page closes it. */
export const ClosesWithPage: Story = {
  render: () => <PageChangeDemo />,
};

/** Only the body scrolls; the title and the action row stay pinned. */
export const FormLongerThanTheScreen: Story = {
  render: () => (
    <IntentDemo intent="form" title="Edit Anna Brandt" verb="Save changes">
      <ContactFields more />
      <Field label="Assistant">{(control) => <TextInput {...control} />}</Field>
      <Field label="Background">{(control) => <Textarea {...control} />}</Field>
    </IntentDemo>
  ),
  play: async () => {
    // browser: layout, the action row stays inside the box while the body scrolls
    const dialog = await screen.findByRole("dialog", {
      name: "Edit Anna Brandt",
    });
    const save = within(dialog).getByRole("button", { name: "Save changes" });
    await expect(save.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      dialog.getBoundingClientRect().bottom,
    );
  },
};

/** Work beside the record: 560px on the trailing edge. */
export const Drawer: Story = {
  render: () => (
    <IntentDemo intent="drawer" title="Log a call with Anna" verb="Log call">
      <Field label="Outcome">{(control) => <TextInput {...control} />}</Field>
      <Field label="What was said">
        {(control) => <Textarea {...control} />}
      </Field>
    </IntentDemo>
  ),
  play: opens("Log a call with Anna"),
};

function FitDemo() {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="drawer"
        fit
      >
        <DrawerHead>
          <Heading size="large" id={titleId} className="t-h2">
            Why Anna Brandt needs attention
          </Heading>
        </DrawerHead>
        <DrawerBody>
          <p className="t-body">You wrote last, three days ago.</p>
          <p className="t-body">Send the pricing she asked for.</p>
        </DrawerBody>
      </Modal>
    </>
  );
}

/** A drawer with little to say ends below its content, not at the screen's
 * foot; a longer one is capped and scrolls like any drawer. */
export const DrawerFit: Story = {
  render: () => <FitDemo />,
  play: async () => {
    // browser: layout, a fitted drawer is shorter than half the window
    const dialog = await screen.findByRole("dialog", {
      name: "Why Anna Brandt needs attention",
    });
    await expect(dialog.getBoundingClientRect().height).toBeLessThan(
      window.innerHeight / 2,
    );
  },
};

function ReadingDemo({ expanded }: Readonly<{ expanded?: boolean }>) {
  const [open, setOpen] = useState(true);
  const [span, setSpan] = useState<DrawerSpan>("window");
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="drawer-reading"
        span={expanded ? span : undefined}
        onSpanChange={expanded ? setSpan : undefined}
      >
        <DrawerHead>
          <Heading size="large" id={titleId} className="t-h2">
            Before the room with Anna Brandt
          </Heading>
          <p className="t-caption">Tuesday 14:00 · 40 minutes · Munich</p>
        </DrawerHead>
        <DrawerBody>
          {[
            "The objective: leave with a signed pilot scope.",
            "The risk: procurement has not seen the security pack.",
            "The response: send it Monday, named to Anna's counsel.",
            "The close plan: pilot in March, rollout in June, review in September.",
          ].map((line) => (
            <p key={line} className="t-body">
              {line}
            </p>
          ))}
        </DrawerBody>
        <DrawerFoot>
          <Button onClick={() => setOpen(false)}>Discard</Button>
          <Button variant="primary" onClick={() => setOpen(false)}>
            Send the brief
          </Button>
        </DrawerFoot>
      </Modal>
    </>
  );
}

/** Something read at length beside the record: 880px, banded. */
export const DrawerReading: Story = {
  render: () => <ReadingDemo />,
  play: opens("Before the room with Anna Brandt"),
};

/** The same drawer, expandable and opened at the window less its gutter.
 * Collapse, beside the X, takes it back to 880px. */
export const DrawerReadingExpanded: Story = {
  render: () => <ReadingDemo expanded />,
};

function FullDemo() {
  const [open, setOpen] = useState(true);
  const titleId = useId();
  return (
    <>
      <Behind onOpen={() => setOpen(true)} />
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="full"
      >
        <div className="file-preview">
          <div className="file-preview-head">
            <Heading
              size="large"
              id={titleId}
              className="t-h3 file-preview-name"
            >
              Globex master services agreement.pdf
            </Heading>
          </div>
          <div className="file-preview-stage">
            <p className="t-body">
              1. Scope. The supplier provides the services described in each
              order form signed by both parties.
            </p>
          </div>
        </div>
      </Modal>
    </>
  );
}

/** A stored file read at the size of the screen, framed by the scrim. */
export const Full: Story = {
  render: () => <FullDemo />,
  play: opens("Globex master services agreement.pdf"),
};

/** Captured at 390px by `uat-phone`: a confirm stays a card, every other
 * intent becomes the sheet. */
export const PhoneConfirm: Story = {
  ...Confirm,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const PhoneForm: Story = {
  ...Form,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const SENTENCE =
  "The filter stays on for everyone in the team until somebody takes it off again.";

/** Text straight under a one-line title starts below the X, which is taller
 * than the title under a thumb. */
export const PhoneTextUnderTitle: Story = {
  render: () => (
    <IntentDemo intent="form" title="Share this filter" verb="Share">
      <p className="t-caption">{SENTENCE}</p>
    </IntentDemo>
  ),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async () => {
    // browser: layout, the sentence and the X do not intersect
    const dialog = within(
      await screen.findByRole("dialog", { name: "Share this filter" }),
    );
    const close = await dialog.findByRole("button", { name: "Close" });
    const sentence = dialog.getByText(SENTENCE);
    await expect(sentence.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      close.getBoundingClientRect().bottom,
    );
  },
};

/** A phone draws every drawer as the full sheet, so it offers no Collapse. */
export const PhoneDrawerReadingExpanded: Story = {
  render: () => <ReadingDemo expanded />,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async () => {
    // browser: css-visibility, the phone sheet hides Collapse
    const dialog = await screen.findByRole("dialog", {
      name: "Before the room with Anna Brandt",
    });
    await expect(
      within(dialog).queryByRole("button", { name: "Collapse" }),
    ).toBeNull();
  },
};
