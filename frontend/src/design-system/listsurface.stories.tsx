import type { Meta, StoryObj } from "@storybook/react-vite";
import { Phone, Plus } from "lucide-react";
import { useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import {
  expectAppliedFiltersOneLine,
  LONG_FILTER_CHIPS,
  LONG_FILTER_VALUES,
  WIDE,
} from "../testing/appliedfilterchecks";
import { Button } from "./atoms";
import { IconAction } from "./iconaction";
import { Menu, useCloseOnEscape } from "./listmenu";
import {
  CountLine,
  countSays,
  ListSurface,
  type ListView,
} from "./listsurface";

// The surface's header when its sentence is longer than the row: German runs
// the count a third longer than English, and a list with six saved views and
// two verbs leaves it no room. The count is the one item that gives way — it
// moves down with the verbs, and on a line too short for it, ellipsizes — so
// every tab and every verb stays inside the card at any width.

const meta: Meta = {
  title: "Components/Text and data display/List surface",
  component: ListSurface,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="de">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const VIEWS: readonly ListView[] = [
  { label: "Alle" },
  { label: "Meine" },
  { label: "Kunden" },
  { label: "Interessenten" },
  { label: "Partner" },
  { label: "Lieferanten" },
];

function GermanSurface() {
  const [active, setActive] = useState(0);
  const [query, setQuery] = useState("");
  return (
    <ListSurface
      title="Unternehmen"
      views={VIEWS}
      activeView={active}
      onViewChange={setActive}
      count={
        <CountLine
          first={1}
          last={25}
          total={1312}
          more
          sortedBy="Zuletzt aktualisiert"
        />
      }
      action={
        <>
          <Button>Partner</Button>
          <Button>
            <Plus aria-hidden="true" />
            Neues Unternehmen
          </Button>
        </>
      }
      search={{ value: query, onChange: setQuery }}
    >
      <p>Zeilen</p>
    </ListSurface>
  );
}

// A seat refused the create. The refused verb keeps the head's one row, and
// the reason sits on the line under the head as the verb's description.
function RefusedSurface() {
  const refusalId = "list-surface-refusal";
  return (
    <ListSurface
      title="Unternehmen"
      views={VIEWS}
      count={<CountLine first={1} last={25} total={1312} />}
      refusal={{
        id: refusalId,
        text: "Du hast einen Leseplatz. Frage einen Admin nach einem vollen Platz.",
      }}
      action={
        <Button reasonId={refusalId}>
          <Plus aria-hidden="true" />
          Neues Unternehmen
        </Button>
      }
    >
      <p>Zeilen</p>
    </ListSurface>
  );
}

export const RefusedAction: Story = {
  name: "Refused action, reason under the head",
  parameters: WIDE,
  globals: { viewport: { value: "wide" } },
  tags: ["uat-wide"],
  render: () => <RefusedSurface />,
};

// Tabs wider than the head scroll sideways, and the end that hides some fades.
export const ViewTabsFadePhone: Story = {
  name: "View tabs fade where they are cut, phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <GermanSurface />,
  play: async ({ canvasElement }) => {
    // browser: layout, the rail's cut end is measured from its scroll
    await within(canvasElement).findByRole("button", { name: "Alle" });
    const rail = canvasElement.querySelector(".lt-views");
    await waitFor(() => expect(rail).toHaveClass("is-clipped-end"));
    await expect(rail).not.toHaveClass("is-clipped-start");
  },
};

// A tab that opens another page instead of narrowing the list trails an arrow,
// never lights, and says where it goes in its name.
const LINKED_VIEWS: readonly ListView[] = [
  { label: "Alle" },
  { label: "Meine" },
  {
    id: "v-vip",
    label: "VIP in Berlin",
    link: {
      href: "#/filters/contacts/v-vip",
      name: "VIP in Berlin, öffnet in Filter und Ansichten",
    },
  },
];

function LinkTabSurface() {
  const [active, setActive] = useState(0);
  return (
    <ListSurface
      title="Kontakte"
      views={LINKED_VIEWS}
      activeView={active}
      onViewChange={setActive}
      count={<CountLine first={1} last={25} total={86} />}
    >
      <p>Zeilen</p>
    </ListSurface>
  );
}

export const LinkTab: Story = {
  name: "View tab that opens another page",
  render: () => <LinkTabSurface />,
};

export const LinkTabDark: Story = {
  name: "View tab that opens another page, dark",
  globals: { theme: "dark" },
  render: () => <LinkTabSurface />,
};

// The verbs and the tab rail lie inside the card: neither is clipped or pushed
// past its edge to keep the sentence on the first line. Below 1100px the verbs
// are one overflow menu and a rail with more tabs than room scrolls sideways.
async function nothingPushedOut({
  canvasElement,
}: {
  canvasElement: HTMLElement;
}) {
  // browser: layout, the verbs and the tab rail stay inside the card
  await within(canvasElement).findByRole("button", { name: "Alle" });
  const card = canvasElement.querySelector(".lt");
  if (!(card instanceof HTMLElement)) {
    throw new Error("the list surface did not render");
  }
  const edge = card.getBoundingClientRect();
  const held = card.querySelectorAll(".lt-views, .lt-actions > *");
  await expect(held.length).toBeGreaterThan(1);
  for (const item of held) {
    const box = item.getBoundingClientRect();
    await expect(box.left).toBeGreaterThanOrEqual(edge.left);
    await expect(box.right).toBeLessThanOrEqual(edge.right);
  }
}

// A desktop window with a narrow column: the sentence cannot share the tabs'
// line, so it moves down beside the verbs.
export const GermanCountNarrow: Story = {
  name: "German count, narrow column",
  render: () => (
    <div style={{ maxWidth: "40rem" }}>
      <GermanSurface />
    </div>
  ),
  play: nothingPushedOut,
};

// Narrower than the sentence itself: it ellipsizes on its own line, and the
// truncation tip on hover or focus carries the whole of it.
export const GermanCountTruncated: Story = {
  name: "German count, truncated",
  render: () => (
    <div style={{ maxWidth: "26rem" }}>
      <GermanSurface />
    </div>
  ),
  play: nothingPushedOut,
};

// A phone: the count takes a line of its own under the tabs and wraps there.
export const GermanCountPhone: Story = {
  name: "German count, phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <GermanSurface />,
  play: nothingPushedOut,
};

// A list whose count comes back with each search. The story's own buttons
// answer it, so a play can measure the pending moment.
function SearchedSurface() {
  const [query, setQuery] = useState("");
  const [pending, setPending] = useState(true);
  const [rows, setRows] = useState(0);
  const answer = (found: number) => {
    setRows(found);
    setPending(false);
  };
  return (
    <>
      <ListSurface
        title="Leads"
        views={VIEWS}
        count={
          pending || !countSays(rows) ? undefined : (
            <CountLine first={1} last={rows} total={rows} />
          )
        }
        holdCount={pending || (query !== "" && rows === 0)}
        action={<Button>Neuer Lead</Button>}
        search={{
          value: query,
          onChange: (next) => {
            setQuery(next);
            setPending(true);
          },
        }}
      >
        <p>Zeilen</p>
      </ListSurface>
      <Button onClick={() => answer(25)}>25 Zeilen</Button>
      <Button onClick={() => answer(0)}>Keine Zeilen</Button>
    </>
  );
}

function toolbarTop(canvasElement: HTMLElement): number {
  const tools = canvasElement.querySelector(".lt-tools");
  if (!(tools instanceof HTMLElement)) {
    throw new Error("the list surface drew no toolbar");
  }
  return tools.getBoundingClientRect().top;
}

// On a phone the count has its own line. A search, even one narrowed to no
// rows, keeps that line; only a list with nothing at all drops it.
export const CountHoldsItsLinePhone: Story = {
  name: "Count holds its line, phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <SearchedSurface />,
  play: async ({ canvasElement }) => {
    // browser: layout, the toolbar holds its top while the count changes
    const canvas = within(canvasElement);
    await canvas.findByRole("button", { name: "Alle" });
    const some = canvas.getByRole("button", { name: "25 Zeilen" });
    const none = canvas.getByRole("button", { name: "Keine Zeilen" });
    const search = canvas.getByRole("searchbox");
    const loading = toolbarTop(canvasElement);
    await userEvent.click(some);
    await canvas.findByText("1-25 von 25");
    await expect(toolbarTop(canvasElement)).toBe(loading);

    await userEvent.type(search, "a");
    await waitFor(() =>
      expect(canvasElement.querySelector(".lt-count")).toBeEmptyDOMElement(),
    );
    await expect(toolbarTop(canvasElement)).toBe(loading);
    await userEvent.click(some);
    await canvas.findByText("1-25 von 25");
    await expect(toolbarTop(canvasElement)).toBe(loading);

    await userEvent.type(search, "zzqx");
    await userEvent.click(none);
    await expect(
      canvasElement.querySelector(".lt-count"),
    ).toBeEmptyDOMElement();
    await expect(toolbarTop(canvasElement)).toBe(loading);
    await userEvent.type(search, "y");
    await userEvent.click(none);
    await expect(toolbarTop(canvasElement)).toBe(loading);

    await userEvent.clear(search);
    await userEvent.click(none);
    await waitFor(() =>
      expect(canvasElement.querySelector(".lt-count")).toBeNull(),
    );
    await expect(toolbarTop(canvasElement)).toBeLessThan(loading);
  },
};

function SortMenuBesideAVerb() {
  const [open, setOpen] = useState<string | null>("sort");
  useCloseOnEscape(open, () => setOpen(null));
  return (
    <div style={{ display: "flex", gap: "var(--space-3)" }}>
      <span className="lt-menu-wrap">
        <Button
          aria-expanded={open !== null}
          onClick={() => setOpen(open === null ? "sort" : null)}
        >
          Sort
        </Button>
        <Menu open={open !== null} head="Sort by">
          <Button variant="ghost">Name</Button>
          <Button variant="ghost">Last updated</Button>
        </Menu>
      </span>
      <IconAction label="Call" icon={<Phone aria-hidden="true" />} />
    </div>
  );
}

export const MenuUnderATip: Story = {
  name: "Menu under a tip",
  render: () => <SortMenuBesideAVerb />,
};

// Applied filters longer than a phone's line: they stay one line, which
// scrolls sideways inside the card, and the page itself never does.
export const LongAppliedFilterPhone: Story = {
  name: "Long applied filter, phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => <LongFilters />,
  play: async ({ canvasElement }) => {
    // browser: layout, the applied filters scroll inside the card on a phone
    const line = await waitFor(() => {
      const found = canvasElement.querySelector(".lt-applied-rows");
      if (!(found instanceof HTMLElement)) {
        throw new Error("the applied filters drew no line");
      }
      return found;
    });
    const card = canvasElement.querySelector(".lt");
    if (!(card instanceof HTMLElement)) {
      throw new Error("the list surface did not render");
    }
    await expect(line.scrollWidth).toBeGreaterThan(line.clientWidth);
    await expect(line.getBoundingClientRect().right).toBeLessThanOrEqual(
      card.getBoundingClientRect().right,
    );
    await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
      document.documentElement.clientWidth,
    );
  },
};

// The same filters on a desktop line: each stays one line at the control height.
export const LongAppliedFilterWide: Story = {
  name: "Long applied filter, wide",
  parameters: WIDE,
  globals: { viewport: { value: "wide" } },
  tags: ["uat-wide"],
  render: () => <LongFilters />,
  play: async ({ canvasElement }) => {
    // browser: layout, each applied filter stays on one line
    await expectAppliedFiltersOneLine(canvasElement);
  },
};

function LongFilters() {
  return (
    <ListSurface
      title="Leads"
      chips={LONG_FILTER_CHIPS}
      chosen={LONG_FILTER_VALUES}
      onChipChange={() => undefined}
    >
      <p>Zeilen</p>
    </ListSurface>
  );
}

// On a phone the head's verbs fold into one menu, each led by its glyph.
export const HeadVerbsFoldIntoAMenuPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => (
    <ListSurface
      title="Unternehmen"
      count={<CountLine first={1} last={25} total={1312} />}
      action={
        <>
          <Button action="open">Partner</Button>
          <Button action="create">Neues Unternehmen</Button>
        </>
      }
    >
      <p>Zeilen</p>
    </ListSurface>
  ),
  play: async ({ canvasElement }) => {
    // state: the folded verbs show only once the head's menu is pressed
    const trigger = await waitFor(() => {
      const found = canvasElement.querySelector<HTMLElement>(
        ".lt-actions .overflow-menu > button",
      );
      if (!found) throw new Error("the head has not folded its verbs yet");
      return found;
    });
    await userEvent.click(trigger);
    const panel = document.getElementById(
      trigger.getAttribute("aria-controls") ?? "",
    );
    await waitFor(() =>
      expect(
        [...(panel?.querySelectorAll(".btn > .action-glyph") ?? [])].map(
          (glyph) => glyph.getAttribute("data-action"),
        ),
      ).toEqual(["open", "create"]),
    );
  },
};

// The head's filled verb stands outside the menu the other verbs fold into.
// So it stays in reach where the head is too narrow for them all.
export const PrimaryActionWhereTheHeadFolds: Story = {
  parameters: {
    layout: "fullscreen",
    viewport: {
      options: {
        laptop: {
          name: "Laptop (1024px)",
          styles: { width: "1024px", height: "768px" },
        },
      },
    },
  },
  globals: { viewport: { value: "laptop" } },
  render: () => (
    <ListSurface
      title="Firmen"
      count={<CountLine first={1} last={12} total={12} />}
      action={<Button action="open">Importieren</Button>}
      primaryAction={
        <Button variant="primary">
          <Plus aria-hidden="true" />
          Neue Firma
        </Button>
      }
    >
      <p>Zeilen</p>
    </ListSurface>
  ),
};

// On a phone the filled verb shares the name's line, so the tabs keep theirs.
export const PrimaryVerbOnTheNamesLinePhone: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => (
    <ListSurface
      title="Kontakte"
      views={[
        { label: "Alle" },
        { label: "Meine" },
        { label: "Für mich freigegeben" },
      ]}
      activeView={0}
      onViewChange={() => undefined}
      count={<CountLine first={1} last={5} total={5} />}
      action={<Button action="open">Importieren</Button>}
      primaryAction={
        <Button variant="primary">
          <Plus aria-hidden="true" />
          Neuer Kontakt
        </Button>
      }
    >
      <p>Zeilen</p>
    </ListSurface>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the verb's line and the rail's cut are measured
    const canvas = within(canvasElement);
    const verb = await canvas.findByRole("button", { name: "Neuer Kontakt" });
    const name = canvas.getByRole("heading", { name: "Kontakte" });
    const rail = canvasElement.querySelector(".lt-views");
    await waitFor(() =>
      expect(
        Math.abs(
          verb.getBoundingClientRect().top - name.getBoundingClientRect().top,
        ),
      ).toBeLessThan(name.getBoundingClientRect().height),
    );
    await expect(rail).not.toHaveClass("is-clipped-end");
  },
};
