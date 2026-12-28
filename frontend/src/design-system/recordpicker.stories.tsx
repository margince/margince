import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId, useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Button, Field, Modal } from "./atoms";
import { Heading } from "./heading";
import { RecordPicker, type RecordPickerCandidate } from "./recordpicker";

const meta: Meta = {
  title: "Components/Forms and input/Record picker",
  component: RecordPicker,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const fixtureCandidates: RecordPickerCandidate[] = [
  { id: "company-1", name: "Brandt Automotive" },
  { id: "company-2", name: "Weber Logistics" },
  { id: "company-3", name: "Fischer & Wagner" },
];

function searchFixture(q: string): Promise<RecordPickerCandidate[]> {
  const needle = q.toLowerCase();
  return Promise.resolve(
    fixtureCandidates.filter((candidate) =>
      candidate.name.toLowerCase().includes(needle),
    ),
  );
}

function PickerDemo({ searchOnFocus = false }: { searchOnFocus?: boolean }) {
  const [selected, setSelected] = useState<RecordPickerCandidate | null>(null);
  return (
    <div style={{ maxWidth: 320 }}>
      <RecordPicker
        label="Search companies…"
        searchTargets={searchFixture}
        searchOnFocus={searchOnFocus}
        onPick={setSelected}
        selected={selected}
      />
      {selected && <p style={{ marginTop: 8 }}>Picked: {selected.name}</p>}
    </div>
  );
}

export const Default: Story = {
  render: () => <PickerDemo />,
};

export const LabelAndHelp: Story = {
  render: () => (
    <Field label="Parent company" hint="Choose an existing company.">
      {(control) => (
        <RecordPicker
          {...control}
          searchTargets={searchFixture}
          onPick={() => undefined}
        />
      )}
    </Field>
  ),
};

const READ_ONLY_MIDDLE: RecordPickerCandidate[] = [
  {
    id: "company-1",
    name: "Brandt Automotive",
    detail: "brandt.example",
    writable: true,
  },
  { id: "company-2", name: "Weber Logistics", writable: false },
  {
    id: "company-3",
    name: "Fischer & Wagner",
    detail: "fischer-wagner.example",
    writable: true,
  },
];
const searchReadOnlyMiddle = () => Promise.resolve(READ_ONLY_MIDDLE);

function UnavailableRowDemo() {
  const [selected, setSelected] = useState<RecordPickerCandidate | null>(null);
  return (
    <div style={{ maxWidth: 320 }}>
      <RecordPicker
        label="Search companies…"
        initialTerm="a"
        searchTargets={searchReadOnlyMiddle}
        unavailableReason={(candidate) =>
          candidate.writable === true
            ? undefined
            : "You can only read this record, so it cannot be kept."
        }
        selected={selected}
        onPick={setSelected}
      />
    </div>
  );
}

export const UnavailableRow: Story = { render: () => <UnavailableRowDemo /> };

export const DefaultsOnFocus: Story = {
  render: () => <PickerDemo searchOnFocus />,
  play: async ({ canvasElement }) => {
    // state: the defaults list only on the focus of the search box
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("combobox"));
    await canvas.findByRole("option", { name: "Brandt Automotive" });
  },
};
export const DefaultsOnFocusDark: Story = {
  ...DefaultsOnFocus,
  globals: { theme: "dark" },
};

export const KeyboardPicked: Story = {
  render: () => <UnavailableRowDemo />,
  play: async ({ canvasElement }) => {
    // browser: keys, the arrows pass a refused row and Enter picks the active one
    const canvas = within(canvasElement);
    await canvas.findByRole("listbox");
    const field = canvas.getByRole("combobox");
    await userEvent.click(field);
    await userEvent.keyboard("{ArrowDown}{ArrowDown}");
    await waitFor(() =>
      expect(field).toHaveAttribute(
        "aria-activedescendant",
        canvas.getByRole("option", { name: /Fischer & Wagner/ }).id,
      ),
    );
    await userEvent.keyboard("{Enter}");
    await canvas.findByText("Fischer & Wagner");
    await expect(field).toHaveFocus();
    await expect(canvas.queryByRole("listbox")).toBeNull();
  },
};

const LONG_LIST: RecordPickerCandidate[] = Array.from(
  { length: 20 },
  (_, index) => ({
    id: `contact-${index + 1}`,
    name:
      index % 5 === 1
        ? "Maximiliane von Hohenstein-Brandenburg zu Oberwiesenthal"
        : `Colleague ${index + 1}`,
    detail:
      index % 5 === 1
        ? "Brandt Automotive Antriebstechnik und Fahrzeugbau GmbH & Co. KG · maximiliane.von.hohenstein-brandenburg@antriebstechnik.brandt-automotive.example"
        : `Brandt Automotive · colleague${index + 1}@brandt.example`,
  }),
);
const searchLongList = () => Promise.resolve(LONG_LIST);

function LongListDemo() {
  return (
    <div style={{ maxWidth: 320 }}>
      <RecordPicker
        label="Search contacts…"
        initialTerm="a"
        searchTargets={searchLongList}
        selected={LONG_LIST[1]}
        onPick={() => undefined}
      />
    </div>
  );
}

// Long names and addresses wrap in full, and the row the arrows are on stays in view.
export const LongListAndText: Story = {
  render: () => <LongListDemo />,
  play: async ({ canvasElement }) => {
    // browser: layout, End scrolls the last row into view and no row runs wide
    const canvas = within(canvasElement);
    await canvas.findByRole("listbox");
    await userEvent.click(canvas.getByRole("combobox"));
    await userEvent.keyboard("{End}");
    const last = canvas.getByRole("option", { name: /^Colleague 20/ });
    await waitFor(() =>
      expect(last.getBoundingClientRect().bottom).toBeLessThanOrEqual(
        window.innerHeight,
      ),
    );
    for (const row of canvas.getAllByRole("option")) {
      await expect(row.scrollWidth).toBeLessThanOrEqual(row.clientWidth);
    }
  },
};
export const LongListAndTextPhone: Story = {
  ...LongListAndText,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function ModalDemo() {
  const titleId = useId();
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<RecordPickerCandidate | null>(null);
  return (
    <>
      <Button onClick={() => setOpen(true)}>Set company</Button>
      <Modal
        intent="form"
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
      >
        <Heading size="large" id={titleId} className="t-h2 modal-title">
          Set company
        </Heading>
        <Field label="Company" required>
          {(control) => (
            <RecordPicker
              {...control}
              searchTargets={searchFixture}
              selected={selected}
              onPick={setSelected}
            />
          )}
        </Field>
      </Modal>
    </>
  );
}

async function listInDialog(canvasElement: HTMLElement) {
  const page = within(canvasElement.ownerDocument.body);
  await userEvent.click(page.getByRole("button", { name: "Set company" }));
  const field = await page.findByRole("combobox", { name: "Company" });
  await userEvent.type(field, "e");
  await page.findByRole("listbox", { name: "Company" });
  await userEvent.keyboard("{ArrowDown}");
  return { page, field };
}

export const InADialog: Story = {
  render: () => <ModalDemo />,
  play: async ({ canvasElement }) => {
    // state: the list and its active row follow only typing and an arrow
    await listInDialog(canvasElement);
  },
};
export const InADialogDark: Story = {
  ...InADialog,
  globals: { theme: "dark" },
};

export const EscapeInADialog: Story = {
  render: () => <ModalDemo />,
  play: async ({ canvasElement }) => {
    // browser: keys, Escape puts the list away first and closes the dialog next
    const { page, field } = await listInDialog(canvasElement);
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(page.queryByRole("listbox")).toBeNull());
    await expect(page.getByRole("dialog")).toBeVisible();
    await expect(field).toHaveValue("e");
    await userEvent.keyboard("{ArrowDown}{Enter}");
    await page.findByText("Brandt Automotive");
    await userEvent.keyboard("{Escape}");
    await waitFor(() =>
      expect(page.getByRole("button", { name: "Set company" })).toHaveFocus(),
    );
  },
};
