// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { FileUp } from "lucide-react";
import { useState } from "react";
import { expect, fireEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Field } from "./atoms";
import { FileDropzone, FileDropzoneControl } from "./filedropzone";

const meta: Meta = {
  title: "Components/Forms and input/File dropzone",
  component: FileDropzone,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "480px" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj;

/** Nothing chosen yet: the zone is asking, and says what it will accept. */
export const Empty: Story = {
  render: () => (
    <FileDropzone
      label="Document"
      hint="PDF, Word or plain text, up to 25 MB."
      emptyLabel="Drop a file here, or click to choose one"
      onPick={() => {}}
    />
  ),
};

/** A zone tall enough to stand as a panel carries a mark above its prompt. */
export const WithIcon: Story = {
  render: () => (
    <Field label="Writing samples">
      {(control) => (
        <FileDropzoneControl
          control={control}
          emptyLabel="Drop files here, or click to choose"
          icon={FileUp}
          multiple
          onPick={() => {}}
        />
      )}
    </Field>
  ),
};

/** A panel that names its picker in link ink and says what it takes inside the zone. */
export const WithIconChooseAndHint: Story = {
  render: () => (
    <Field label="Writing samples" labelHidden>
      {(control) => (
        <FileDropzoneControl
          control={control}
          emptyLabel="Drop writing samples here"
          choose="or choose files"
          hint="PDF, Word or plain text"
          icon={FileUp}
          multiple
          onPick={() => {}}
        />
      )}
    </Field>
  ),
};

/** A file chosen: the label becomes the answer, so it takes the content colour
 * rather than staying placeholder grey. */
export const Chosen: Story = {
  render: () => (
    <FileDropzone
      label="Document"
      hint="PDF, Word or plain text, up to 25 MB."
      emptyLabel="Drop a file here, or click to choose one"
      file={new File(["order form"], "order_form.txt", { type: "text/plain" })}
      onPick={() => {}}
    />
  ),
};

/** Disabled while the form's write is out: no click, no drop, no hover state. */
export const Disabled: Story = {
  render: () => (
    <FileDropzone
      label="Document"
      emptyLabel="Drop a file here, or click to choose one"
      onPick={() => {}}
      disabled
    />
  ),
};
export const DisabledDark: Story = {
  ...Disabled,
  globals: { theme: "dark" },
};

/** Holding a file over the zone. The state is driven rather than posed: `over`
 * is the component's own, and a prop that forced it would be API existing only
 * for this story. It needs to be SEEN because the jsdom test can only prove the
 * class is toggled — the screen-local zone this replaced toggled the same class
 * with no rule behind it anywhere, and no test at that level could tell. */
export const Dragover: Story = {
  render: () => (
    <FileDropzone
      label="Document"
      hint="PDF, Word or plain text, up to 25 MB."
      emptyLabel="Drop a file here, or click to choose one"
      onPick={() => {}}
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: drag, a real DataTransfer held over the zone
    const canvas = within(canvasElement);
    // The drag handlers live on the input, which covers the whole zone.
    //
    // A real `DataTransfer`, not an object shaped like one: jsdom accepts the
    // plain object and a browser refuses to construct the DragEvent from it, so
    // the object-literal spelling passed the unit test and failed the render
    // gate. Empty on purpose — the state under review is "something is being
    // held over the zone", not what it is.
    const input = await canvas.findByLabelText("Document");
    await fireEvent.dragOver(input, { dataTransfer: new DataTransfer() });
    await waitFor(() => expect(input.parentElement).toHaveClass("dragover"));
  },
};

/** Live, so the hover and focus rings can be judged against the dragover state
 * they share a border colour with. */
export const Interactive: Story = {
  render: function Interactive() {
    const [file, setFile] = useState<File | undefined>();
    return (
      <FileDropzone
        label="Document"
        hint="Choosing a second file replaces the first."
        emptyLabel="Drop a file here, or click to choose one"
        file={file}
        onPick={setFile}
      />
    );
  },
};
