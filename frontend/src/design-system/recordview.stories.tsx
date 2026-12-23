// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { CalendarPlus, Ellipsis, Mail, NotebookPen } from "lucide-react";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { en } from "../i18n/en";
import { Badge, Button } from "./atoms";
import { Panel, PanelBody } from "./panel";
import { RecordDetails } from "./recorddetails";
import { RecordView } from "./recordview";
import type { TimelineEntry } from "./timelineentry";

const emailEntry: TimelineEntry = {
  id: "a1",
  kind: "email",
  title: "Re: Q3 renewal terms",
  atIso: "2026-07-01T09:12:00Z",
  atPrecision: "instant",
  provenance: { kind: "human", self: true },
};
const meetingEntry: TimelineEntry = {
  id: "a2",
  kind: "meeting",
  title: "Discovery call",
  atIso: "2026-06-24T14:00:00Z",
  atPrecision: "instant",
  provenance: { kind: "agent", agent: "capture" },
};
const noteEntry: TimelineEntry = {
  id: "a3",
  kind: "note",
  title: "Left a voicemail",
  atIso: "2026-06-20T16:30:00Z",
  atPrecision: "instant",
  provenance: { kind: "human", self: true },
};

// Not `Meta<…>`: with a bare StoryObj it lets a story drop the required identity.
const meta = {
  title: "Components/Layout and structure/Record view",
  component: RecordView,
} satisfies Meta<typeof RecordView>;
export default meta;

type Story = StoryObj<typeof meta>;

// The head draws each verb as its glyph in a round face, named for a screen reader.
const verbs = (
  <>
    <Button iconOnly aria-label="Write email" onClick={() => {}}>
      <Mail aria-hidden="true" />
    </Button>
    <Button iconOnly aria-label="Log activity" onClick={() => {}}>
      <NotebookPen aria-hidden="true" />
    </Button>
    <Button iconOnly aria-label="Add task" onClick={() => {}}>
      <CalendarPlus aria-hidden="true" />
    </Button>
    <Button iconOnly aria-label="More actions" onClick={() => {}}>
      <Ellipsis aria-hidden="true" />
    </Button>
  </>
);

const details = (
  <RecordDetails
    sections={[
      {
        key: "about",
        label: "About",
        rows: [
          { key: "domain", term: "Domain", value: "brandt.example" },
          { key: "industry", term: "Industry", value: "Automotive" },
          { key: "legal", term: "Legal name", value: "Add…", empty: true },
        ],
      },
      {
        key: "registration",
        label: "Registration",
        rows: [
          { key: "source", term: "Source", value: "Typed by a person" },
          { key: "vat", term: "VAT ID", value: "Add…", empty: true },
        ],
      },
      {
        key: "ownership",
        tier: "team",
        label: "Ownership",
        rows: [{ key: "owner", term: "Owner", value: "Lena Fischer" }],
      },
    ]}
  />
);

// The record every page draws. Its facts share one line under the name, and
// the best way in is the quiet line under the pills.
export const Default: Story = {
  args: {
    name: "Brandt Automotive GmbH",
    identity: "o-1",
    zone: "Europe/Berlin",
    nameBadge: (
      <>
        <span>Automotive</span>
        <a className="entity-link" href="#/companies/o-1">
          brandt.example
        </a>
      </>
    ),
    pulse: (
      <>
        <Badge tone="success">Customer</Badge>
        <Badge>Shared</Badge>
      </>
    ),
    meta: (
      <span>
        Best route{" "}
        <a className="entity-link" href="#/contacts/c-1">
          Anna Brandt
        </a>
        , of 3 contacts here
      </span>
    ),
    actions: verbs,
    aside: details,
    tabs: <span>Overview · History · Contacts</span>,
    overviewOpen: true,
    children: (
      <Panel title="Next">
        <PanelBody>The open tab's feed.</PanelBody>
      </Panel>
    ),
  },
};

// The details draw only the fields that hold a value: an empty one has no row
// and no count to open it with.
export const DetailsHideEmptyFields: Story = {
  args: Default.args,
  play: async ({ canvasElement }) => {
    // state: the filled rows show and the empty ones are not drawn
    const canvas = within(canvasElement);
    await canvas.findByText("Domain");
    await expect(canvas.queryByText("VAT ID")).toBeNull();
    await expect(canvas.queryByText("Legal name")).toBeNull();
  },
};

// The story under the open tab, with a row action each entry may carry.
export const WithTimeline: Story = {
  args: {
    name: "Acme GmbH",
    identity: "o-acme",
    subtitle: "Enterprise · Munich",
    zone: "Europe/Berlin",
    timeline: [
      {
        ...emailEntry,
        actions: <Button onClick={() => {}}>Reply</Button>,
      },
      {
        ...meetingEntry,
        actions: <Button onClick={() => {}}>Relink</Button>,
      },
      noteEntry,
    ],
  },
};

// A long German name wraps under the mark for up to three lines and is cut
// after that. A worded verb with no glyph keeps its words in the row.
export const LongGermanName: Story = {
  args: {
    ...Default.args,
    name: "Brandt Automobilzulieferer und Sondermaschinenbau Gesellschaft mit beschränkter Haftung",
    actions: (
      <>
        <Button onClick={() => {}}>Aktivität erfassen</Button>
        <Button onClick={() => {}}>Aufgabe erstellen</Button>
        <Button iconOnly aria-label="Weitere Aktionen" onClick={() => {}}>
          <Ellipsis aria-hidden="true" />
        </Button>
      </>
    ),
  },
};

// A record with nothing but its name: the head stands alone, and no empty
// details section is drawn under it.
export const Bare: Story = {
  args: {
    name: "New company",
    identity: "o-new",
    zone: "Europe/Berlin",
    children: <p>Nothing logged yet.</p>,
  },
};

// The move a lead's page names is its one filled verb, the full width under
// the round verbs.
export const WithPrimaryVerb: Story = {
  args: {
    ...Default.args,
    actions: (
      <>
        <Button variant="primary" onClick={() => {}}>
          Qualify
        </Button>
        {verbs}
      </>
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the filled verb sits under the round verbs
    const primary = within(canvasElement).getByRole("button", {
      name: "Qualify",
    });
    const round = within(canvasElement).getByRole("button", {
      name: "Write email",
    });
    await expect(
      primary.getBoundingClientRect().top >=
        round.getBoundingClientRect().bottom,
    ).toBe(true);
  },
};

// A full-width column under 900px of row lays the profile out as a row: the
// mark, the lines beside it, the verbs at the end.
export const Wide: Story = {
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 820 }}>
        <Story />
      </div>
    ),
  ],
  args: { ...Default.args },
  play: async ({ canvasElement }) => {
    // browser: layout, the name stands beside the mark and the verbs after it
    await within(canvasElement).findByText("The open tab's feed.");
    const box = (selector: string) => {
      const found = canvasElement.querySelector(selector);
      if (!found) throw new Error(`no ${selector}`);
      return found.getBoundingClientRect();
    };
    const mark = box(".record-split-head .avatar");
    const name = box(".record-split-name");
    const verbRow = box(".record-split-verbs");
    await expect(name.left >= mark.right).toBe(true);
    await expect(verbRow.left >= name.left).toBe(true);
  },
};

// Under 900px of row the details card folds above the feed and takes the full
// width; framed at 390px, where the fold is the layout.
export const Narrow: Story = {
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 390 }}>
        <Story />
      </div>
    ),
  ],
  args: { ...Default.args },
};

// At 390px the head, the tabs and the feed take the phone inset. The head is
// centred, with the mark above the name.
export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: { ...Default.args },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, the phone insets equal the --space-3 token and the head centres its parts
    await within(canvasElement).findByText("The open tab's feed.");
    const phoneInset = getComputedStyle(document.documentElement)
      .getPropertyValue("--space-3")
      .trim();
    for (const part of [
      ".record-split-head",
      ".record-split-tabs",
      ".record-split-feed",
    ]) {
      const box = canvasElement.querySelector(part);
      if (!(box instanceof HTMLElement)) throw new Error(`no ${part}`);
      await expect(getComputedStyle(box).paddingLeft, part).toBe(phoneInset);
      await expect(getComputedStyle(box).paddingRight, part).toBe(phoneInset);
    }
    const centre = (selector: string) => {
      const box = canvasElement
        .querySelector(selector)
        ?.getBoundingClientRect();
      if (!box) throw new Error(`no ${selector}`);
      return box.left + box.width / 2;
    };
    const head = centre(".record-split-head");
    for (const part of [
      ".avatar",
      ".record-split-name",
      ".record-split-pills",
    ]) {
      await expect(Math.abs(centre(part) - head), part).toBeLessThan(1);
    }
    const mark = canvasElement
      .querySelector(".avatar")
      ?.getBoundingClientRect();
    const name = canvasElement
      .querySelector(".record-split-name")
      ?.getBoundingClientRect();
    await expect((mark?.bottom ?? 0) <= (name?.top ?? 0)).toBe(true);
  },
};

const foldedArgs = {
  ...Default.args,
  overviewOpen: false,
  rename: {
    label: "Company name",
    value: "Brandt Automotive GmbH",
    canEdit: true,
    onSave: async () => undefined,
  },
  latest: <Button onClick={() => {}}>New email</Button>,
};

// On a phone every tab but Overview folds the head: a small mark, the name and
// its line, the verbs, then the newest unanswered mail.
export const PhoneFolded: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: foldedArgs,
  play: async ({ canvasElement }) => {
    // browser: layout, the mark, the name and the chevron share a row, the verbs are under them
    const canvas = within(canvasElement);
    const box = (element: Element | null) => {
      if (!element) throw new Error("a part of the folded head is missing");
      return element.getBoundingClientRect();
    };
    const mark = box(canvasElement.querySelector(".record-split-head .avatar"));
    const name = box(canvas.getByRole("heading", { level: 1 }));
    const chevron = box(
      canvas.getByRole("button", { name: en["record.head.details"] }),
    );
    const verb = box(canvas.getByRole("button", { name: "Write email" }));
    await expect(name.left).toBeGreaterThanOrEqual(mark.right);
    await expect(name.top).toBeLessThan(mark.bottom);
    await expect(name.right).toBeLessThanOrEqual(chevron.left);
    await expect(verb.top).toBeGreaterThanOrEqual(mark.bottom);
  },
};

// The chevron opens the whole head and keeps its place, in line with the
// Details chevron, so the next press closes it.
export const PhoneOpened: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: foldedArgs,
  play: async ({ canvasElement }) => {
    // browser: layout, the head's chevron stands over the Details chevron and stays there when the head opens
    const user = userEvent.setup();
    const glyph = (control: Element) => {
      const drawn = control.querySelector(".expander-chevron");
      if (!drawn) throw new Error("a chevron is missing");
      return drawn.getBoundingClientRect();
    };
    const chevron = within(canvasElement).getByRole("button", {
      name: en["record.head.details"],
    });
    const edges = () => {
      const card = chevron.closest(".record-split-head");
      if (!card) throw new Error("the chevron stands outside the head");
      const { left, top, right } = card.getBoundingClientRect();
      return { left, top, right };
    };
    const before = glyph(chevron);
    const folded = edges();
    await user.click(chevron);
    await expect(chevron).toHaveAttribute("aria-expanded", "true");
    await expect(edges()).toEqual(folded);
    const fold = within(canvasElement)
      .getByText(en["record.details.title"])
      .closest("summary, button");
    if (!fold) throw new Error("the Details panel does not fold");
    // The glyph turns, so its box is square to the page again only at rest.
    await waitFor(() => {
      const after = glyph(chevron);
      for (const side of ["top", "right", "bottom", "left"] as const) {
        expect(Math.abs(after[side] - before[side]), side).toBeLessThan(0.5);
      }
      expect(Math.abs(after.right - glyph(fold).right)).toBeLessThan(0.5);
    });
  },
};

// The name is an edit pill like any details value: a press opens the rename
// dialog, titled by the field.
export const Renamable: Story = {
  args: {
    ...Default.args,
    rename: {
      label: "Company name",
      value: "Brandt Automotive GmbH",
      canEdit: true,
      onSave: async () => undefined,
    },
  },
  play: async ({ canvasElement }) => {
    // state: the name dialog opens only on the press of the heading's button
    const user = userEvent.setup();
    const heading = within(canvasElement).getByRole("heading", { level: 1 });
    await user.click(
      within(heading).getByRole("button", { name: /^Change Company name/ }),
    );
    await screen.findByRole("dialog", { name: "Company name" });
  },
};

// Another field of the record saves: the name keeps its box, without the button.
export const RenamePaused: Story = {
  args: {
    ...Default.args,
    rename: {
      label: "Company name",
      value: "Brandt Automotive GmbH",
      canEdit: true,
      paused: true,
      onSave: async () => undefined,
    },
  },
};

const LONG_NAME =
  "Brandt Automobilzulieferer, Sondermaschinenbau und Industrieautomation Gesellschaft mit beschränkter Haftung und Compagnie Kommanditgesellschaft für Antriebstechnik, Robotik und Wartung";

// A renamable name past three lines is cut at the third, as a plain one is.
export const RenamableLongName: Story = {
  args: {
    ...Default.args,
    name: LONG_NAME,
    rename: {
      label: "Company name",
      value: LONG_NAME,
      canEdit: true,
      onSave: async () => undefined,
    },
  },
};
