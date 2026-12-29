// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import { TextInput } from "./atoms";
import { Field } from "./field";
import { Panel } from "./panel";
import {
  PageSaveBar,
  SavePageProvider,
  useSaveDraft,
  useSavePage,
} from "./savepage";
import { SettingList, SettingRow } from "./settingrow";

// A settings page saves through one bar at its foot, drawn only while some card
// holds a draft. Each card hands its draft over with `useSaveDraft`.

const meta: Meta<typeof PageSaveBar> = {
  title: "Components/Forms and input/Page save bar",
  component: PageSaveBar,
};
export default meta;
type Story = StoryObj<typeof PageSaveBar>;

type Outcome = "saves" | "hangs" | "refuses";

function settle(outcome: Outcome): Promise<void> {
  if (outcome === "hangs") return new Promise(() => undefined);
  if (outcome === "refuses") {
    return Promise.reject(new Error("The server refused the change."));
  }
  return Promise.resolve();
}

function DraftCard({
  title,
  label,
  saved: initial,
  typed,
  outcome = "saves",
}: Readonly<{
  title: string;
  label: string;
  saved: string;
  typed?: string;
  outcome?: Outcome;
}>) {
  const [saved, setSaved] = useState(initial);
  const [draft, setDraft] = useState(typed ?? initial);
  useSaveDraft({
    dirty: draft !== saved,
    save: async () => {
      await settle(outcome);
      setSaved(draft);
    },
    discard: () => setDraft(saved),
  });
  return (
    <Panel title={title}>
      <SettingList bleed="settings">
        <SettingRow
          label={label}
          control={(control) => (
            <TextInput
              {...control}
              className="settingrow-measure"
              value={draft}
              onChange={(event) => setDraft(event.target.value)}
            />
          )}
        />
      </SettingList>
    </Panel>
  );
}

function Page({
  typed,
  outcome,
  second,
}: Readonly<{ typed?: string; outcome?: Outcome; second?: string }>) {
  return (
    <SavePageProvider>
      <div className="settings-stack">
        <DraftCard
          title="Profile"
          label="Display name"
          saved="Jane Doe"
          typed={typed}
          outcome={outcome}
        />
        <DraftCard
          title="Signature"
          label="Job title"
          saved="Account Executive"
          typed={second}
        />
      </div>
      <PageSaveBar />
    </SavePageProvider>
  );
}

// Awaited, because a card registers its draft in an effect and the bar is
// drawn only once that has run. A synchronous read asks for the button in the
// paint before registration and finds a page with no bar on it.
const saveButton = (canvas: HTMLElement) =>
  within(canvas).findByRole("button", { name: "Save" });

/** Nothing is unsaved, so there is no bar at all. */
export const Clean: Story = {
  render: () => <Page />,
};

export const Dirty: Story = {
  render: () => <Page typed="Jane Smith" />,
};
export const DirtyDark: Story = { ...Dirty, globals: { theme: "dark" } };

/** Two cards with drafts: the one Save commits both. */
export const TwoCardsDirty: Story = {
  render: () => <Page typed="Jane Smith" second="Head of Sales" />,
};

/** While the save runs, Save is busy and Discard is held. */
export const Saving: Story = {
  render: () => <Page typed="Jane Smith" outcome="hangs" />,
  play: async ({ canvasElement }) => {
    // state: the save runs only after Save is pressed, and never settles
    await userEvent.click(await saveButton(canvasElement));
    await waitFor(() =>
      expect(
        within(canvasElement).getByRole("button", { name: "Discard" }),
      ).toBeDisabled(),
    );
  },
};

/** A refused save keeps the bar and the draft, and says why once. */
export const Failed: Story = {
  render: () => <Page typed="Jane Smith" outcome="refuses" />,
  play: async ({ canvasElement }) => {
    // state: the refusal comes back only after Save is pressed
    await userEvent.click(await saveButton(canvasElement));
    await within(canvasElement).findByRole("alert");
  },
};

export const Phone: Story = {
  ...Dirty,
  globals: { viewport: { value: "phone" } },
};

const ROWS = Array.from({ length: 14 }, (_, at) => `Field ${at + 1}`);

// A page taller than its scroller, so the bar pins over rows the reader edits.
function TallPage() {
  const [values, setValues] = useState<Readonly<Record<string, string>>>({});
  const [refused, setRefused] = useState<string>();
  useSaveDraft({
    dirty: Object.keys(values).length > 0,
    save: async () => {
      setRefused(Object.keys(values).at(-1));
      throw new Error("The server refused the change.");
    },
    discard: () => setValues({}),
  });
  const page = useSavePage();
  return (
    <Panel title="Profile">
      <SettingList bleed="settings">
        {ROWS.map((label) => (
          <SettingRow
            key={label}
            label={label}
            control={
              <Field
                label={label}
                labelHidden
                error={refused === label ? "Use a shorter name." : undefined}
              >
                {(field) => (
                  <TextInput
                    {...field}
                    value={values[label] ?? ""}
                    onChange={(event) =>
                      setValues({ ...values, [label]: event.target.value })
                    }
                    onKeyDown={(event) => {
                      if (event.key === "Enter") page?.commit();
                    }}
                  />
                )}
              </Field>
            }
          />
        ))}
      </SettingList>
    </Panel>
  );
}

const barOf = (canvas: HTMLElement) =>
  within(canvas).findByRole("region", { name: englishCopy["saveBar.unsaved"] });

async function expectClearOfBar(canvas: HTMLElement, field: HTMLElement) {
  const bar = await barOf(canvas);
  const box = field.closest(".field") ?? field;
  await waitFor(() =>
    expect(box.getBoundingClientRect().bottom).toBeLessThanOrEqual(
      bar.getBoundingClientRect().top,
    ),
  );
}

// The focused field and its error stay clear of the pinned bar.
export const FieldStaysClear: Story = {
  render: () => (
    <SavePageProvider>
      <div style={{ blockSize: "30rem", overflowY: "auto" }}>
        <TallPage />
        <PageSaveBar />
      </div>
    </SavePageProvider>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the bar appears, focus moves under it, and Enter is refused
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    const scroller = canvasElement.querySelector<HTMLElement>("[style]");
    if (!scroller) throw new Error("the page drew no scroller");
    const fold = () => scroller.getBoundingClientRect().bottom;
    const low = canvas
      .getAllByRole("textbox")
      .findLast((field) => field.getBoundingClientRect().bottom < fold());
    if (!low) throw new Error("no field stands above the fold");

    await user.click(low);
    await user.keyboard("Ada");
    await expectClearOfBar(canvasElement, low);

    await user.tab();
    const next = document.activeElement;
    if (!(next instanceof HTMLElement)) throw new Error("Tab focused nothing");
    await expect(next).not.toBe(low);
    await expectClearOfBar(canvasElement, next);

    await user.keyboard("Grace{Enter}");
    await canvas.findByText("Use a shorter name.");
    await expectClearOfBar(canvasElement, next);
  },
};

export const FieldStaysClearPhone: Story = {
  ...FieldStaysClear,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
