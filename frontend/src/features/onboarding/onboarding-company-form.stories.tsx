// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { translate } from "../../i18n";
import { StoryProviders } from "../../testing/story-utils";
import {
  type CompanyDraft,
  type CompanyFieldName,
  EMPTY_DRAFT,
  MAX_SELECTED_FACTS,
} from "./onboarding";
import { CompanyStep } from "./onboarding-company-form";
import { draftWithLegalEntity } from "./onboarding-conversation/company-proposal";
import "./onboarding.css";

// The reviewable company form: the field groups at the house rhythm, the
// origin line above them, and the collapsed fact list under them.
//
// The two lines these stories exist for are the ones a reader believes without
// checking. The origin line states WHERE the values came from — a read of the
// company's own pages, or the reader's own typing — and the facts summary is
// the kicker over a hundred evidence cards nobody has opened. Both are the
// smallest text on the surface, so both are rendered here at their real size
// rather than inside the conversational shell that hosts them.
//
// Dates in the read are fixed: `make fe-clock-drift` runs at +200 days.

type CompanySiteRead = components["schemas"]["CompanySiteRead"];
type CompanySiteReadFact = components["schemas"]["CompanySiteReadFact"];

// A draft the read filled in, so the grounded adornments beside the labels are
// present rather than an empty form's absence. Built from the screen's own
// empty form: a story that spells the whole shape stops compiling the day the
// company gains a field, and says nothing about the story either way.
const grounded: CompanyDraft = {
  values: {
    ...EMPTY_DRAFT.values,
    display_name: "Brandt Automotive",
    website: "https://brandt-automotive.example",
    legal_name: "Brandt Automotive GmbH",
    registered_address: "Werkstraße 14, 70565 Stuttgart",
    industry: "Automotive tier-one supply",
    offer_summary:
      "Retrofit lines for assembly plants, sold as a programme rather than a machine.",
    icp: "Tier-one suppliers running two or more plants on ageing lines.",
  },
  grounded: {
    legal_name: {
      field: "legal_name",
      value: "Brandt Automotive GmbH",
      evidence_snippet: "Brandt Automotive GmbH · HRB 21 447 Stuttgart",
      source_kind: "url",
      source_url: "https://brandt-automotive.example/impressum",
      confidence: 0.94,
    },
  },
  edited: new Set<CompanyFieldName>(["icp"]),
};

const FACTS: readonly CompanySiteReadFact[] = [
  {
    category: "company",
    field: "founded_year",
    value_key: "company:founded_year:1998",
    value: "Founded 1998",
    evidence_snippet: "Family-owned in Stuttgart since 1998.",
    evidence_url: "https://brandt-automotive.example/about",
    confidence: 0.91,
  },
  {
    category: "offering",
    field: "service",
    value_key: "offering:service:retrofit",
    value: "Assembly-line retrofit programmes",
    evidence_snippet: "We retrofit ageing lines without stopping production.",
    evidence_url: "https://brandt-automotive.example/retrofit",
    confidence: 0.88,
  },
];

// The read as the API serves it. `pages_read` is the count the origin line
// says out loud, and it is the server's number — the pages array a story
// carries is not it.
function read(facts: readonly CompanySiteReadFact[]): CompanySiteRead {
  return {
    id: "11111111-1111-4111-8111-111111111111",
    target_kind: "onboarding",
    root_url: "https://brandt-automotive.example",
    status: "ready",
    status_code: null,
    status_detail: null,
    next_attempt_at: null,
    pages_read: 14,
    pages: [],
    profile_fields: [],
    facts: [...facts],
    comparisons: [],
    contacts: [],
    warnings: [],
    draft_version: 1,
    proposal_hash: "hash",
    created_at: "2026-07-01T09:00:00Z",
    updated_at: "2026-07-01T09:05:00Z",
  };
}

const meta: Meta<typeof CompanyStep> = {
  title: "Onboarding/Company form",
  component: CompanyStep,
};
export default meta;
type Story = StoryObj<typeof CompanyStep>;

function form(
  draft: CompanyDraft,
  site: CompanySiteRead | null,
  locale?: "de",
) {
  return () => (
    <StoryProviders locale={locale}>
      <CompanyStep
        draft={draft}
        setField={() => {}}
        onPickEntity={() => {}}
        read={site}
        missingRequired={[]}
        selectedFactKeys={FACTS.map((fact) => fact.value_key)}
        setSelectedFactKeys={() => {}}
        onFieldBlur={() => {}}
      />
    </StoryProviders>
  );
}

/** After a read: the origin line names how many pages it was grounded in, and
 *  the fact list's kicker sits over the selected-of-total count. */
export const GroundedInARead: Story = {
  render: form(grounded, read(FACTS)),
};

/** A read grounded in a single page: the origin line in the singular. */
export const GroundedInOnePage: Story = {
  render: form(grounded, { ...read(FACTS), pages_read: 1 }),
};

/** No site to read, so the reader typed it. The origin line changes what it
 *  claims — human assertions, not evidence — and the fact list is absent
 *  because there was nothing to find. */
export const TypedByHand: Story = {
  render: form({ ...grounded, grounded: {} }, null),
};

/** The German form, where the origin sentence runs a third longer and has to
 *  stay one readable line above the fields. */
export const German: Story = {
  render: form(grounded, read(FACTS), "de"),
};

/** The same two lines in the dark theme: both sit on the muted role, which is
 *  where the dark accent lift shows first. */
export const GroundedInAReadDark: Story = {
  globals: { theme: "dark" },
  render: form(grounded, read(FACTS)),
};

/** At 390px the field rhythm stacks and the facts summary's two halves — the
 *  kicker and the count — must not collide. */
export const Phone: Story = {
  tags: ["uat-phone"],
  render: form(grounded, read(FACTS)),
};

type LegalEntity = components["schemas"]["CompanySiteReadLegalEntity"];

// The first two share a registered name and stand on two pages, so only the
// address and the numbers tell them apart.
const ENTITIES: LegalEntity[] = [
  {
    name: "Brandt Automotive GmbH",
    registered_address: "Werkstraße 14, 70565 Stuttgart",
    register_number: "HRB 21 447 Stuttgart",
    vat_number: "DE 811 204 337",
    source_url: "https://brandt-automotive.example/impressum",
  },
  {
    name: "Brandt Automotive GmbH",
    registered_address: "Hafenkai 3, 20457 Hamburg",
    register_number: "HRB 98 120 Hamburg",
    source_url: "https://brandt-automotive.example/hamburg/impressum",
  },
  {
    name: "Brandt Nutzfahrzeugkomponentenvertriebsgesellschaft mbH & Co. KG",
    registered_address:
      "Industriegebiet Untertürkheim-Obertürkheim, Gebäude 14b, 70327 Stuttgart",
    source_url: "https://brandt-automotive.example/impressum",
  },
];

/** The form with both pickers lent the state the review act owns. */
function LiveForm({
  site,
  draft: initial,
  selected,
  locale,
}: Readonly<{
  site: CompanySiteRead;
  draft: CompanyDraft;
  selected: readonly string[];
  locale?: "de";
}>) {
  const [draft, setDraft] = useState(initial);
  const [keys, setKeys] = useState([...selected]);
  return (
    <StoryProviders locale={locale}>
      <CompanyStep
        draft={draft}
        setField={() => {}}
        onPickEntity={(entity) => setDraft(draftWithLegalEntity(draft, entity))}
        read={site}
        missingRequired={[]}
        selectedFactKeys={keys}
        setSelectedFactKeys={setKeys}
        onFieldBlur={() => {}}
      />
    </StoryProviders>
  );
}

const severalEntities: CompanySiteRead = {
  ...read([]),
  legal_entities: ENTITIES,
};

/** A notice that names three companies: the question comes first, and no plate
 *  is picked until the reader picks one. */
export const LegalEntityUnanswered: Story = {
  render: () => (
    <LiveForm site={severalEntities} draft={EMPTY_DRAFT} selected={[]} />
  ),
};

/** The same question answered: one plate stands picked, though a second one
 *  carries the same registered name. */
export const LegalEntityPicked: Story = {
  render: () => (
    <LiveForm site={severalEntities} draft={grounded} selected={[]} />
  ),
};
export const LegalEntityPickedDark: Story = {
  ...LegalEntityPicked,
  globals: { theme: "dark" },
};

/** Three plates in German at 390px: the longest name wraps inside its plate. */
export const LegalEntityPhone: Story = {
  tags: ["uat-phone"],
  render: () => (
    <LiveForm
      site={severalEntities}
      draft={grounded}
      selected={[]}
      locale="de"
    />
  ),
};

const LONG_FACTS: readonly CompanySiteReadFact[] = [
  ...FACTS,
  {
    category: "offering",
    field: "service",
    value_key: "offering:service:donau",
    value:
      "Nutzfahrzeugkomponenteninstandhaltungsdienstleistungsrahmenvertrag für Zulieferbetriebe",
    evidence_snippet:
      "Mehr dazu unter https://brandt-automotive.example/leistungen/nutzfahrzeugkomponenteninstandhaltung-und-ersatzteilversorgung.",
    evidence_url: "https://brandt-automotive.example/leistungen",
    confidence: 0.82,
  },
];

const openFacts =
  (locale: "en" | "de"): Story["play"] =>
  async ({ canvasElement }) => {
    // state: the fact list opens only on its summary, so no arg reaches it
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByText(translate(locale, "ob.factsTitle"), {
        selector: "summary *",
      }),
    );
  };

/** The fact list opened: each plate names the kind of fact, the fact and the
 *  words it was read from. */
export const FactsOpen: Story = {
  render: () => (
    <LiveForm
      site={read(LONG_FACTS)}
      draft={grounded}
      selected={["company:founded_year:1998"]}
    />
  ),
  play: openFacts("en"),
};
export const FactsOpenDark: Story = {
  ...FactsOpen,
  globals: { theme: "dark" },
};
export const FactsOpenPhone: Story = {
  tags: ["uat-phone"],
  render: () => (
    <LiveForm
      site={read(LONG_FACTS)}
      draft={grounded}
      selected={["company:founded_year:1998"]}
      locale="de"
    />
  ),
  play: openFacts("de"),
};

const OVER_THE_CAP: readonly CompanySiteReadFact[] = Array.from(
  { length: MAX_SELECTED_FACTS + 2 },
  (_, index) => ({
    category: "market",
    field: "named_customer",
    value_key: `market:named_customer:${index}`,
    value: `Assembly plant ${index + 1}`,
    evidence_snippet: `Reference customer, plant ${index + 1}.`,
    evidence_url: "https://brandt-automotive.example/references",
    confidence: 0.9,
  }),
);

/** The most facts a company can keep: the notice says so, and the unpicked
 *  plates at the end are refused until one is dropped. */
export const FactsAtTheCap: Story = {
  render: () => (
    <LiveForm
      site={read(OVER_THE_CAP)}
      draft={grounded}
      selected={OVER_THE_CAP.slice(0, MAX_SELECTED_FACTS).map(
        (fact) => fact.value_key,
      )}
    />
  ),
  play: openFacts("en"),
};
