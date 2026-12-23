import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { isLocale, type Locale, translate } from "../../i18n";
import { en } from "../../i18n/en";
import {
  callMessengersRoute,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactDetails, useContactAboutSections } from "./contactdetails";

function storyLocale(parameters: Record<string, unknown>): Locale | undefined {
  const asked = parameters.locale;
  return typeof asked === "string" && isLocale(asked) ? asked : undefined;
}

const routes = {
  "GET /me": meRoute({ contact: ["read", "update"] }, { seat: "full" }),
  "GET /users": () => jsonResponse({ data: [] }),
  "GET /installation/settings": callMessengersRoute(),
};

const meta: Meta<typeof ContactDetails> = {
  title: "Records/Contact 360/Details",
  component: ContactDetails,
  decorators: [
    (Story, { parameters }) => {
      return (
        <StoryProviders locale={storyLocale(parameters)}>
          <Story />
        </StoryProviders>
      );
    },
  ],
  beforeEach: () => installFetchStub(routes),
};
export default meta;
type Story = StoryObj<typeof ContactDetails>;
const fixture: components["schemas"]["Contact"] = {
  id: "c1",
  full_name: "Dana Buyer",
  title: "Director",
  writable: true,
  version: 1,
  visibility: "workspace",
  emails: [],
  phones: [],
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};
export const Editable: Story = {
  args: {
    contact: fixture,
  },
};
export const ReadOnly: Story = {
  args: {
    contact: {
      ...fixture,
      id: "c1",
      full_name: "Dana Buyer",
      writable: false,
    },
  },
};

// A contact a purchase filled: the title, profile link, one address and one
// number carry the "bought" mark beside them, the typed address does not, and
// the location and departments the provider sold stand in their own row.
const boughtFixture: components["schemas"]["Contact"] = {
  ...fixture,
  title: "Head of Revenue",
  social: { linkedin: "https://www.linkedin.com/in/dana" },
  primary_email: "dana@bought.example",
  emails: [
    {
      id: "e-bought",
      email: "dana@bought.example",
      email_type: "work",
      is_primary: true,
      position: 0,
      source: "surfe",
      captured_by: "connector:surfe",
    },
    {
      id: "e-typed",
      email: "dana@typed.example",
      email_type: "personal",
      is_primary: false,
      position: 1,
      source: "manual",
      captured_by: "human:u1",
    },
  ],
  bought_fields: [
    {
      target: "title",
      provider: "surfe",
      applied_at: "2026-06-02T12:00:00Z",
      paid: true,
      trigger: "manual",
    },
    {
      target: "linkedin",
      provider: "surfe",
      applied_at: "2026-06-02T12:00:00Z",
      paid: true,
      trigger: "manual",
    },
    {
      target: "email:e-bought",
      provider: "surfe",
      applied_at: "2026-06-02T12:00:00Z",
      paid: true,
      trigger: "manual",
    },
  ],
};
const boughtProfiles: components["schemas"]["ContactProviderProfile"][] = [
  {
    provider: "surfe",
    state: "completed",
    categories_not_requested: [],
    emails: [],
    mobile_phones: [],
    job_history: [],
    departments: ["Sales"],
    seniorities: [],
    location: "Munich, Germany",
    attributes: [
      {
        kind: "location",
        value: "Munich, Germany",
        retrieved_at: "2026-06-02T12:00:00Z",
      },
      {
        kind: "department",
        value: "Sales",
        retrieved_at: "2026-03-02T12:00:00Z",
      },
    ],
  },
];
export const BoughtValues: Story = {
  args: { contact: boughtFixture, profiles: boughtProfiles },
};
export const BoughtValuesDark: Story = {
  args: { contact: boughtFixture, profiles: boughtProfiles },
  globals: { theme: "dark" },
};

const longAddress = (local: string) =>
  `${local}@very-long-company-domain-example.com`;
const manual = { source: "manual", captured_by: "human:u1" };
const longFixture: components["schemas"]["Contact"] = {
  ...fixture,
  primary_email: longAddress("alexandra.konstantinopoulou"),
  emails: [
    {
      ...manual,
      id: "e-1",
      email: longAddress("alexandra.konstantinopoulou"),
      email_type: "work",
      is_primary: true,
      position: 0,
    },
    {
      ...manual,
      id: "e-2",
      email: longAddress("alexandra.k.private.mailbox"),
      email_type: "personal",
      is_primary: false,
      position: 1,
    },
    {
      ...manual,
      id: "e-3",
      email: longAddress("a.konstantinopoulou.assistant"),
      email_type: "other",
      is_primary: false,
      position: 2,
    },
    {
      ...manual,
      id: "e-4",
      email: longAddress("konstantinopoulou.alexandra"),
      email_type: "work",
      is_primary: false,
      position: 3,
    },
  ],
  phones: [
    {
      ...manual,
      id: "p-1",
      phone: "+4915112345678",
      phone_type: "mobile",
      is_primary: true,
      position: 0,
    },
  ],
  bought_fields: [
    {
      target: "email:e-1",
      provider: "surfe",
      applied_at: "2026-06-02T12:00:00Z",
      paid: true,
      trigger: "manual",
    },
  ],
};

// Indexes into the card's handles: the four addresses, then the number.
type Placement = Readonly<{
  kindsBeneath: readonly number[];
  marksBeneath: readonly number[];
}>;
const allBeside: Placement = { kindsBeneath: [], marksBeneath: [] };

function maxContentWidth(element: HTMLElement): number {
  const probe = element.cloneNode(true);
  if (!(probe instanceof HTMLElement)) {
    throw new Error("a cloned element is no longer an element");
  }
  probe.style.position = "absolute";
  probe.style.width = "max-content";
  probe.style.maxWidth = "none";
  probe.style.whiteSpace = "nowrap";
  element.after(probe);
  const width = probe.getBoundingClientRect().width;
  probe.remove();
  return width;
}

async function expectHandlePlaced(
  handle: HTMLElement,
  index: number,
  placement: Placement,
  floor: number,
) {
  const address = handle.firstElementChild;
  const kind = handle.querySelector<HTMLElement>(":scope > .t-caption");
  if (!(address instanceof HTMLElement) || !kind) {
    throw new Error("a handle lost its address or its kind");
  }
  const lines = document.createRange();
  lines.selectNodeContents(kind);
  await expect(lines.getClientRects()).toHaveLength(1);
  const box = address.getBoundingClientRect();
  const gap = Number.parseFloat(getComputedStyle(handle).columnGap);
  const kindBox = kind.getBoundingClientRect();
  const mark = handle
    .querySelector(":scope > .evmark")
    ?.getBoundingClientRect();
  if (placement.kindsBeneath.includes(index)) {
    await expect(kindBox.top).toBeGreaterThanOrEqual(box.bottom - 0.5);
    await expect(kindBox.left).toBeCloseTo(box.left, 0);
  } else {
    await expect(kindBox.top).toBeLessThan(box.bottom);
    await expect(kindBox.left - box.right).toBeCloseTo(gap, 0);
    await expect(box.width).toBeGreaterThanOrEqual(
      Math.min(floor, maxContentWidth(address)) - 0.5,
    );
  }
  if (mark && placement.marksBeneath.includes(index)) {
    await expect(mark.top).toBeGreaterThanOrEqual(box.bottom - 0.5);
  } else if (mark) {
    await expect(mark.top).toBeLessThan(box.bottom);
    await expect(mark.left - kindBox.right).toBeCloseTo(gap, 0);
  }
  const dropped = [kindBox, mark]
    .flatMap((piece) => (piece ? [piece.top] : []))
    .filter((top) => top >= box.bottom - 0.5);
  const next = handle.nextElementSibling;
  if (dropped.length > 0 && next?.classList.contains("fieldgrid-handle")) {
    await expect(Math.min(...dropped) - box.bottom).toBeLessThan(
      next.getBoundingClientRect().top - handle.getBoundingClientRect().bottom,
    );
  }
}

// The edit button shows once the session answers, and narrows its row's handles.
async function editButtonShown(canvasElement: HTMLElement, locale: Locale) {
  await within(canvasElement).findByRole("button", {
    name: translate(locale, "field.editPhones"),
  });
}

async function expectHandlesInColumn(
  canvasElement: HTMLElement,
  placement: Placement,
  locale: Locale = "en",
) {
  await editButtonShown(canvasElement, locale);
  await within(canvasElement).findByText(
    longAddress("alexandra.konstantinopoulou"),
  );
  const handles = [
    ...canvasElement.querySelectorAll<HTMLElement>(".fieldgrid-handle"),
  ];
  await expect(handles).toHaveLength(5);
  for (const handle of handles) {
    const column = handle.closest(".fieldgrid-value");
    await expect(handle.getBoundingClientRect().right).toBeLessThanOrEqual(
      (column?.getBoundingClientRect().right ?? 0) + 0.5,
    );
  }
  const floor =
    5 * Number.parseFloat(getComputedStyle(document.documentElement).fontSize);
  for (const [index, handle] of handles.entries()) {
    await expectHandlePlaced(handle, index, placement, floor);
  }
  const [firstHandle] = handles;
  const first = firstHandle?.firstElementChild?.getBoundingClientRect();
  const firstKind = firstHandle
    ?.querySelector(".t-caption")
    ?.getBoundingClientRect();
  await expect(first?.height).toBeGreaterThan((firstKind?.height ?? 0) * 1.5);
}

export const LongAddresses: Story = {
  args: { contact: longFixture },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 396 }}>
        <Story />
      </div>
    ),
  ],
  play: ({ canvasElement }) => {
    // browser: layout, handles stay on their own lines and inside the column
    return expectHandlesInColumn(canvasElement, allBeside);
  },
};
export const LongAddressesDark: Story = {
  ...LongAddresses,
  globals: { theme: "dark" },
};
export const LongAddressesPhone: Story = {
  args: { contact: longFixture },
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, handles stay on their own lines and inside the column
    await expectHandlesInColumn(canvasElement, allBeside);
    await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
      document.documentElement.clientWidth,
    );
  },
};
// Too narrow for any German kind beside a 5rem address: every kind drops.
export const LongAddressesNarrowGerman: Story = {
  args: { contact: longFixture },
  parameters: { locale: "de" },
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 300 }}>
        <Story />
      </div>
    ),
  ],
  play: ({ canvasElement, parameters }) => {
    // browser: layout, handles stay on their own lines and inside the column
    return expectHandlesInColumn(
      canvasElement,
      { kindsBeneath: [0, 1, 2, 3, 4], marksBeneath: [0] },
      storyLocale(parameters),
    );
  },
};
// Every kind stays beside its address; the bought one's mark drops beneath it.
export const LongAddressesGerman: Story = {
  ...LongAddressesNarrowGerman,
  decorators: [
    (Story) => (
      <div style={{ maxWidth: 376 }}>
        <Story />
      </div>
    ),
  ],
  play: ({ canvasElement, parameters }) => {
    // browser: layout, handles stay on their own lines and inside the column
    return expectHandlesInColumn(
      canvasElement,
      { kindsBeneath: [], marksBeneath: [0] },
      storyLocale(parameters),
    );
  },
};

const twoNumbers: components["schemas"]["Contact"] = {
  ...fixture,
  phones: [
    {
      ...manual,
      id: "p-1",
      phone: "+493012345678",
      phone_type: "mobile",
      is_primary: true,
      position: 0,
    },
    {
      ...manual,
      id: "p-2",
      phone: "+849123456789012",
      phone_type: "work",
      is_primary: false,
      position: 1,
    },
  ],
};

async function expectHandlesStacked(canvasElement: HTMLElement) {
  const [first, second] =
    canvasElement.querySelectorAll<HTMLElement>(".fieldgrid-handle");
  if (!first?.parentElement || !second) {
    throw new Error("the card lost one of its two handles");
  }
  const gap = Number.parseFloat(getComputedStyle(first.parentElement).rowGap);
  await expect(gap).toBeGreaterThan(0);
  await expect(
    second.getBoundingClientRect().top - first.getBoundingClientRect().bottom,
  ).toBeCloseTo(gap, 0);
}

// Each number keeps one line, its kind beside it or (with no room) under it,
// and its chat marks after both.
async function expectNumbersOnOneLine(
  canvasElement: HTMLElement,
  locale: Locale = "en",
) {
  await editButtonShown(canvasElement, locale);
  await within(canvasElement).findAllByRole("link", {
    name: translate(locale, "callAction.openChat", { app: "WhatsApp" }),
  });
  const handles = [
    ...canvasElement.querySelectorAll<HTMLElement>(".fieldgrid-handle"),
  ].filter((handle) => handle.querySelector(".callaction-chats"));
  await expect(handles).toHaveLength(2);
  await expectHandlesStacked(canvasElement);
  for (const handle of handles) {
    const number = handle.querySelector<HTMLElement>("a[href^='tel:']");
    const kind = handle.querySelector<HTMLElement>(":scope > .t-caption");
    const chats = handle.querySelector<HTMLElement>(".callaction-chats");
    if (!number || !kind || !chats) {
      throw new Error("a phone handle lost its number, kind or chat marks");
    }
    const line = document.createRange();
    line.selectNodeContents(number);
    await expect(line.getClientRects()).toHaveLength(1);
    await expect(chats.getBoundingClientRect().right).toBeLessThanOrEqual(
      document.documentElement.clientWidth,
    );
  }
  await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
    document.documentElement.clientWidth,
  );
}

export const TwoNumbers: Story = {
  args: { contact: twoNumbers },
  play: ({ canvasElement, parameters }) => {
    // browser: layout, each number keeps one line with its chat marks inside the page
    return expectNumbersOnOneLine(canvasElement, storyLocale(parameters));
  },
};
export const TwoNumbersPhone: Story = {
  ...TwoNumbers,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const TwoNumbersPhoneGerman: Story = {
  ...TwoNumbersPhone,
  parameters: { layout: "fullscreen", locale: "de" },
};
export const TwoNumbersPhoneVietnamese: Story = {
  ...TwoNumbersPhone,
  parameters: { layout: "fullscreen", locale: "vi" },
};

// A value in every row that wraps, so a row that loses its button's room shows.
const everyRowFilled: components["schemas"]["Contact"] = {
  ...boughtFixture,
  phones: twoNumbers.phones,
  address: {
    street: "Brandenburgische Straße 118",
    city: "Berlin",
    country: "DE",
  },
};
let answerSave: (() => void) | undefined;

function rowHeights(canvasElement: HTMLElement) {
  return [
    ...canvasElement.querySelectorAll<HTMLElement>(".fieldgrid-value"),
  ].map((row) => ({
    row: row.previousElementSibling?.textContent,
    height: row.getBoundingClientRect().height,
  }));
}

// The edit buttons go while another field saves; no row may move.
export const BoughtValuesWhileSaving: Story = {
  args: { contact: everyRowFilled, profiles: boughtProfiles },
  beforeEach: () =>
    installFetchStub({
      ...routes,
      "PATCH /contacts/c1": () =>
        new Promise<Response>((resolve) => {
          answerSave = () => resolve(jsonResponse(everyRowFilled));
        }),
    }),
  play: async ({ canvasElement }) => {
    // browser: layout, every row keeps its height while the job title saves and after
    const user = userEvent.setup();
    const canvas = within(canvasElement);
    const emails = { name: translate("en", "field.editEmails") };
    const editEmails = await canvas.findByRole("button", emails);
    await canvas.findAllByRole("link", {
      name: translate("en", "callAction.openChat", { app: "WhatsApp" }),
    });
    const atRest = rowHeights(canvasElement);
    await expect(atRest.length).toBeGreaterThan(0);
    await user.click(
      canvas.getByRole("button", {
        name: new RegExp(
          `^${translate("en", "inlineChoice.change", { field: translate("en", "create.contactTitle") })}`,
        ),
      }),
    );
    await user.type(await screen.findByRole("textbox"), "{End} East{Enter}");
    await waitFor(() => expect(editEmails).not.toBeInTheDocument());
    await expectHandlesStacked(canvasElement);
    await expect(rowHeights(canvasElement)).toEqual(atRest);
    answerSave?.();
    await canvas.findByRole("button", emails);
    await expect(rowHeights(canvasElement)).toEqual(atRest);
  },
};
export const BoughtValuesWhileSavingPhone: Story = {
  ...BoughtValuesWhileSaving,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

function LeftColumn({
  contact,
}: Readonly<{ contact: components["schemas"]["Contact"] }>) {
  const about = useContactAboutSections({
    as_of: "2026-09-01T00:00:00Z",
    sections_omitted: [],
    contact,
    employments: { data: [], page: { has_more: false } },
  });
  return (
    <div style={{ maxWidth: 320 }}>
      <RecordDetails sections={about.sections} />
      {about.element}
    </div>
  );
}

// The left column's address sits under More details and changes in its dialog.
export const AddressSection: Story = {
  args: {
    contact: {
      ...fixture,
      address: { street: "Invalidenstraße 1", city: "Berlin", country: "DE" },
    },
  },
  render: (args) => <LeftColumn contact={args.contact} />,
  play: async ({ canvasElement }) => {
    // state: the dialog opens from the More details Edit button, which no prop presses
    const user = userEvent.setup();
    await user.click(
      await within(canvasElement).findByRole("button", {
        name: "Edit More details",
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["record.details.more"],
    });
    await waitFor(() => expect(dialog).toBeVisible());
    await expect(
      within(dialog).getByRole("textbox", { name: "City" }),
    ).toHaveValue("Berlin");
  },
};
export const AddressSectionDark: Story = {
  ...AddressSection,
  globals: { theme: "dark" },
};

const untagged: components["schemas"]["Contact"] = {
  ...fixture,
  tags: [],
  employer: { company_id: "co-1", company_name: "Brandt Logistics GmbH" },
};
const heldTag = { tag_id: "t-1", name: "Trade fair", color: "teal" };

function stubTags(contactTags?: () => Response) {
  let tagged = false;
  installFetchStub({
    "GET /me": meRoute(
      {
        contact: ["read", "update"],
        company: ["read", "update"],
        tag: ["read"],
      },
      { seat: "full" },
    ),
    "GET /users": () => jsonResponse({ data: [] }),
    "GET /installation/settings": callMessengersRoute(),
    "GET /tags": () =>
      jsonResponse({
        data: [
          { id: heldTag.tag_id, name: heldTag.name, color: heldTag.color },
        ],
        page: { has_more: false, next_cursor: null },
      }),
    "GET /records/contact/c1/tags": () =>
      contactTags?.() ??
      jsonResponse({
        data: tagged
          ? [
              {
                ...heldTag,
                archived: false,
                assigned_at: "2026-01-02T00:00:00Z",
              },
            ]
          : [],
        withheld: false,
      }),
    "GET /records/company/co-1/tags": () =>
      jsonResponse({ data: [], withheld: false }),
    "GET /companies/co-1": () =>
      jsonResponse({
        id: "co-1",
        name: "Brandt Logistics GmbH",
        writable: true,
      }),
    "POST /tags/t-1/apply": () => {
      tagged = true;
      return new Response(null, { status: 204 });
    },
  });
}

async function openTagsRow(
  user: ReturnType<typeof userEvent.setup>,
  canvasElement: HTMLElement,
) {
  await user.click(
    await within(canvasElement).findByRole("button", {
      name: translate("en", "record.details.editSection", {
        section: en["record.details.more"],
      }),
    }),
  );
  const dialog = await screen.findByRole("dialog", {
    name: en["record.details.more"],
  });
  await waitFor(() => expect(dialog).toBeVisible());
  return within(dialog).findByRole("button", {
    name: translate("en", "inlineChoice.change", {
      field: en["tags.panelTitle"],
    }),
  });
}

async function openTagsDrawer(
  user: ReturnType<typeof userEvent.setup>,
  canvasElement: HTMLElement,
) {
  await user.click(await openTagsRow(user, canvasElement));
  return screen.findByRole("dialog", { name: en["tags.panelTitle"] });
}

// An untagged contact draws no Tags row, so the dialog holds its Change Tags.
export const UntaggedDialog: Story = {
  args: { contact: untagged },
  beforeEach: () => stubTags(),
  render: (args) => <LeftColumn contact={args.contact} />,
  play: async ({ canvasElement }) => {
    // state: the dialog opens from the More details Edit button, which no prop presses
    const change = await openTagsRow(userEvent.setup(), canvasElement);
    change.scrollIntoView({ block: "center" });
  },
};
export const UntaggedDialogPhone: Story = {
  ...UntaggedDialog,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The first tag goes on in the drawer, which then offers it to the company.
export const FirstTag: Story = {
  args: { contact: untagged },
  beforeEach: () => stubTags(),
  render: (args) => <LeftColumn contact={args.contact} />,
  play: async ({ canvasElement }) => {
    // state: the drawer opens and the tag lands on presses
    const user = userEvent.setup();
    const drawer = await openTagsDrawer(user, canvasElement);
    await user.click(
      await within(drawer).findByRole("button", { name: en["tags.add"] }),
    );
    await user.click(await screen.findByRole("option", { name: heldTag.name }));
    await within(drawer).findByRole("link", { name: heldTag.name });
    await within(drawer).findByText(
      translate("en", "tags.offerCompanyTitle", {
        company: "Brandt Logistics GmbH",
        tag: heldTag.name,
      }),
    );
  },
};
export const FirstTagPhone: Story = {
  ...FirstTag,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const FirstTagDark: Story = {
  ...FirstTag,
  globals: { theme: "dark" },
};

export const TagsNotRead: Story = {
  args: { contact: untagged },
  beforeEach: () =>
    stubTags(() => jsonResponse({ title: "Unavailable", status: 503 }, 503)),
  render: (args) => <LeftColumn contact={args.contact} />,
  play: async ({ canvasElement }) => {
    // state: the read fails only once a press opens the drawer
    const drawer = await openTagsDrawer(userEvent.setup(), canvasElement);
    await within(drawer).findByRole("button", { name: en["state.retry"] });
  },
};

export const BusinessMessagingIdentities: Story = {
  args: {
    contact: {
      ...fixture,
      channel_identities: [
        {
          provider: "telegram",
          customer_id: "9007199254740993123",
          username: "demo_buyer",
        },
        { provider: "whatsapp", customer_id: "491701234567" },
        {
          provider: "whatsapp",
          customer_id: "DE.1473427314327882",
          account_scope: "90071450001",
        },
        {
          provider: "zalo_oa",
          customer_id: "9007199254740993123",
          account_scope: "904305001",
        },
      ],
    },
  },
  render: (args) => <LeftColumn contact={args.contact} />,
};
