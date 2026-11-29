import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { JurisdictionReading } from "./settings.jurisdiction";

// Settings → Governance → Jurisdiction. The reading is rendered directly. Every
// state worth looking at is a state of the jurisdiction, and a stubbed query
// would put the fetch on trial instead of the page.

type Jurisdiction = components["schemas"]["InstallationJurisdiction"];

const SIX_YEARS = {
  name: "commercial_correspondence",
  keep: "P6Y",
  from_year_end: true,
};

const AVAILABLE: Jurisdiction["available"] = [
  {
    code: "de",
    unit_name: "eu",
    unit_version: "1.0.0",
    description:
      "German jurisdiction pack: the statutory retention floors and the outbound-messaging rules.",
    correspondence_floor: SIX_YEARS,
  },
  {
    code: "vn",
    unit_name: "apac",
    unit_version: "1.0.0",
    description: "Vietnamese jurisdiction pack: the advertising-email rules.",
  },
];

const GDPR_DEADLINES: Jurisdiction["deadlines"] = (
  ["access", "rectify", "erasure"] as const
).map((kind) => ({ kind, rule: "gdpr", period: "P1M" }));

const UNSET: Jurisdiction = {
  selected: null,
  available: AVAILABLE,
  floor: {
    known: true,
    class: "commercial_correspondence",
    keep: "P6Y",
    from_year_end: true,
    packs: ["de", "vn"],
  },
  deadlines: GDPR_DEADLINES,
  documents: [],
};

const GERMANY: Jurisdiction = {
  ...UNSET,
  selected: "de",
  unit: AVAILABLE[0],
  retention_classes: [
    SIX_YEARS,
    { name: "accounting_records", keep: "P8Y", from_year_end: true },
  ],
  messaging: { version: 1, instruments: [] },
  documents: [
    {
      id: "mitarbeiterinformation",
      title: "Information for staff on mail capture",
      language: "de",
      audience: "employee",
      kind: "template",
      media_type: "text/markdown",
      size_bytes: 18_240,
    },
  ],
};

const VIETNAM_CARRIED: Jurisdiction = {
  ...UNSET,
  selected: "vn",
  unit: AVAILABLE[1],
  retention_classes: [],
  floor: {
    known: false,
    from_year_end: false,
    packs: ["de", "vn"],
    carried: {
      class: "commercial_correspondence",
      keep: "P6Y",
      from_year_end: true,
      before: "2026-10-02T09:00:00Z",
      binds_until: "2033-01-01T00:00:00Z",
    },
  },
  messaging: {
    version: 2,
    instruments: [
      { name: "Decree 91/2020/ND-CP", effective_from: "2020-10-01" },
    ],
  },
};

const TWO_ENTITIES = {
  data: [
    {
      id: "le-home",
      is_default: true,
      display_name: "Gradion GmbH",
      address: {},
      member_count: 4,
      version: 1,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    },
    {
      id: "le-vn",
      is_default: false,
      display_name: "Gradion Vietnam",
      country: "vn",
      jurisdiction: "vn",
      address: {},
      member_count: 3,
      version: 1,
      created_at: "2026-01-01T00:00:00Z",
      updated_at: "2026-01-01T00:00:00Z",
    },
  ],
};

const NO_ENTITIES = { data: [] };

function story(
  jurisdiction: Jurisdiction,
  actions: GrantSpec["installation_settings"] = ["read", "update"],
  entities: object = NO_ENTITIES,
) {
  return () => {
    stubWithSession(
      { "GET /legal-entities": () => jsonResponse(entities) },
      { installation_settings: actions },
    );
    return (
      <StoryProviders>
        <JurisdictionReading jurisdiction={jurisdiction} />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof JurisdictionReading> = {
  title: "Settings/Compliance/Jurisdiction/Page",
  component: JurisdictionReading,
};
export default meta;
type Story = StoryObj<typeof JurisdictionReading>;

/** No jurisdiction set: the GDPR baseline and the strictest compiled-in floor. */
export const NotSet: Story = { render: story(UNSET) };
export const NotSetDark: Story = { ...NotSet, globals: { theme: "dark" } };

/** Germany, with its retention classes, rule set and one document. */
export const Germany: Story = { render: story(GERMANY) };
export const GermanyDark: Story = { ...Germany, globals: { theme: "dark" } };

/** Two legal entities: each company's country is listed under the selection. */
export const TwoEntities: Story = {
  render: story(GERMANY, ["read", "update"], TWO_ENTITIES),
};
export const TwoEntitiesDark: Story = {
  ...TwoEntities,
  globals: { theme: "dark" },
};

/** Vietnam after a change from unset: no floor of its own, the old one carried. */
export const CarriedFloor: Story = { render: story(VIETNAM_CARRIED) };
export const CarriedFloorDark: Story = {
  ...CarriedFloor,
  globals: { theme: "dark" },
};

/** A seat that may read the selection and not change it: no Change verb. */
export const ReadOnly: Story = { render: story(UNSET, ["read"]) };

/** The change asks for the new jurisdiction in its dialog, then lists what it
 * changes before the confirm is pressed. */
export const ChangeDialog: Story = {
  render: story(UNSET),
  play: async ({ canvasElement }) => {
    // state: the confirm lists its changes only after a new jurisdiction is picked in the dialog.
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", {
        name: englishCopy["jurisdiction.change.label"],
      }),
    );
    await userEvent.click(
      await body.findByRole("combobox", {
        name: englishCopy["jurisdiction.card.title"],
      }),
    );
    await userEvent.click(await body.findByRole("option", { name: "Vietnam" }));
    await body.findByText(/becomes no floor/);
  },
};

/** At a phone width the value and its verb drop under the description. */
export const NotSetPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(UNSET),
};
