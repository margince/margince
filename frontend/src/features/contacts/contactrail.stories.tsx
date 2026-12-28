// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { groupedPhone } from "../../format/contacturi";
import { en as englishCopy } from "../../i18n/en";
import { ContactRail } from "./contactrail";
import "./contact360.css";
import { listsMe, shortlist } from "../../testing/lists.fixtures";
import {
  callMessengersRoute,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";

// The contact rail, and specifically the states a permission produces — which
// the live stack cannot show at all: every seeded demo contact carries full
// RBAC, so `sections_omitted` is always empty there and a withheld reading
// never draws.
//
// The PAIR is the whole gallery. A rail whose relationship sections were
// withheld and a rail belonging to a contact nobody has ever written to must
// not look alike: the first is a fact about the reader's grants, the second a
// fact about the relationship, and the rail's four short verdicts —
// "One-sided", "Never", "No inbound", "Thin" — belong to the second only. Read
// the two stories side by side; if they read the same, the rail is lying to
// somebody.
//
// Check both themes. The Overall reading is the only one drawn in the verdict
// colour, and a withheld reading has to lose that colour in dark as well as in
// light — every tone here is a `color-mix()` of a token and the dark palette
// lifts the accents, so the one surface that must NOT look like a verdict is
// the one worth re-checking after the theme switch.

type View = components["schemas"]["Contact360"];

const meta: Meta = {
  title: "Records/Contact 360/Rail grants",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const page = { has_more: false, next_cursor: null };

// The readings are distances to NOW, so the fixtures state an age rather than a
// date: a pinned date drifts into "412 days" and stops showing the reading this
// gallery is about.
function daysAgo(days: number): string {
  return new Date(Date.now() - days * 86_400_000).toISOString();
}

const contact: components["schemas"]["Contact"] = {
  id: "p-1",
  full_name: "Dana Buyer",
  visibility: "owner",
  first_name: "Dana",
  last_name: "Buyer",
  title: "Head of Fleet",
  social: { linkedin: "https://linkedin.com/in/danabuyer" },
  address: { city: "Munich", country: "DE" },
  primary_email: "dana@brandt.example",
  emails: [
    {
      id: "pe-1",
      contact_id: "p-1",
      email: "dana@brandt.example",
      email_type: "work",
      is_primary: true,
      position: 0,
      source: "manual",
      captured_by: "human:u-1",
    },
  ],
  phones: [
    {
      id: "pp-1",
      contact_id: "p-1",
      phone: "+493012345678",
      phone_type: "work",
      is_primary: true,
      position: 0,
      source: "manual",
      captured_by: "human:u-1",
    },
  ],
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
};

const guard: components["schemas"]["ContactConsentGuard"] = {
  contact_id: "p-1",
  entries: [
    {
      purpose_key: "business_correspondence",
      purpose_class: "business_correspondence",
      channel: "email",
      verdict: "allowed",
      reason: "She wrote to you three days ago.",
      reason_code: "qualifying_event",
    },
    {
      purpose_key: "phone_outreach",
      purpose_class: "phone_outreach",
      channel: "phone",
      verdict: "unknown",
      reason: "No consent recorded.",
      reason_code: "no_consent",
    },
  ],
};

// The one open deal the contact is seated on, as both the deal and the first of
// related_deals, which the contract says it is.
const fleetRetrofit: components["schemas"]["Contact360CommercialDeal"] = {
  deal_id: "d-1",
  title: "Fleet retrofit",
  amount_minor: 9_500_000,
  currency: "EUR",
};

// A reader holding every grant, on a relationship with something on it: they
// wrote three days ago, we wrote five days before that, a colleague knows them,
// and there is an open deal with a meeting booked against it.
const granted: View = {
  as_of: "2026-08-18T09:00:00Z",
  contact,
  sections_omitted: [],
  last_inbound_at: daysAgo(3),
  last_outbound_at: daysAgo(8),
  network: {
    colleagues: [
      {
        user_id: "u-2",
        display_name: "Sam Rivera",
        strength: 0.7,
        strength_bucket: "strong",
        interactions_90d: 6,
        last_at: daysAgo(3),
        inbound_90d: 3,
        outbound_90d: 3,
      },
    ],
  },
  employments: {
    data: [
      {
        relationship_id: "rel-1",
        company_id: "o-1",
        company_name: "Brandt Automotive GmbH",
        role: "Head of Fleet",
        is_current_primary: true,
        started_at: "2022-03-01T00:00:00Z",
        ended_at: null,
      },
    ],
    page,
  },
  activities: {
    data: [
      {
        occurred_precision: "instant",
        offers_email: false,
        id: "a-1",
        kind: "email",
        direction: "inbound",
        subject: "Re: retrofit timeline",
        occurred_at: daysAgo(3),
        source: "gmail",
        captured_by: "connector:gmail",
        created_at: daysAgo(3),
        updated_at: daysAgo(3),
        is_done: false,
      },
    ],
    page,
  },
  commercial: {
    role: "champion",
    related_deals: [
      { deal: fleetRetrofit, basis: "stakeholder", role: "champion" },
    ],
    committee: [
      { contact_id: "p-2", full_name: "Ines Klaas", role: "economic_buyer" },
    ],
    deal: fleetRetrofit,
  },
  next_meeting: {
    activity_id: "a-2",
    starts_at: daysAgo(-4),
    occurred_precision: "instant",
    subject: "Fleet retrofit walkthrough",
  },
};

// The same reader, on a contact nobody here has ever corresponded with. Every
// section came back and every one of them is empty — the ONLY state entitled to
// the rail's negative verdicts, and the comparison every story below is read
// against.
const emptyButGranted: View = {
  as_of: granted.as_of,
  contact,
  sections_omitted: [],
  last_inbound_at: null,
  last_outbound_at: null,
  network: { colleagues: [] },
  employments: { data: [], page },
  activities: { data: [], page },
  commercial: { committee: [], related_deals: [] },
};

// A reader whose grants cover the record and its employers but none of the
// relationship: the four governed sections are absent, and the list beside them
// is the only thing that separates this from the record above.
const relationshipWithheld: View = {
  ...granted,
  last_inbound_at: undefined,
  last_outbound_at: undefined,
  activities: undefined,
  commercial: undefined,
  next_meeting: undefined,
  sections_omitted: ["last_touch", "activities", "commercial", "next_meeting"],
};

// The narrowest read this page serves: the contact's own fields and nothing
// else. Every section that could carry a verdict says it is withheld, which is
// the state a rail returning `null` on a denial would have drawn as a contact
// with an empty life.
const everythingWithheld: View = {
  as_of: granted.as_of,
  contact,
  sections_omitted: [
    "last_touch",
    "activities",
    "commercial",
    "next_meeting",
    "network",
    "employments",
  ],
};

// A deal this reader may see, single-threaded, with a calendar they may not.
// One signal is derivable and one is not, so the section states that it is
// showing part of the list — a single signal otherwise reads as the whole
// finding.
const signalsPartlyDerivable: View = {
  ...granted,
  commercial: {
    role: "champion",
    committee: [],
    related_deals: [
      { deal: fleetRetrofit, basis: "stakeholder", role: "champion" },
    ],
    deal: fleetRetrofit,
  },
  next_meeting: undefined,
  sections_omitted: ["next_meeting"],
};

// The rail sits in a 320px column in the record page's grid, and its readings
// are laid out for that width: shown any wider, the label and its verdict drift
// apart and the section stops reading as a glance.
function rail(
  view: View,
  entries = guard.entries,
  me = meRoute({ contact: ["read", "update"] }),
) {
  installFetchStub({
    // The rail draws capability-gated verbs, so the session has to be routed.
    // An unrouted probe denies every grant and every story shows the read-only rail.
    "GET /me": me,
    "GET /installation/settings": callMessengersRoute(),
    [`GET /records/contact/${view.contact.id}/lists`]: () =>
      jsonResponse({ data: [shortlist] }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 320 }}>
        <ContactRail
          view={view}
          consent={{
            guard: { ...guard, entries },
            loading: false,
            failed: false,
          }}
          writeRefusalId="write-refused"
        />
      </div>
    </StoryProviders>
  );
}

export const EverySectionGranted: Story = {
  name: "Granted, with a live relationship",
  render: () => rail(granted),
};

// A source a reviewer confirmed: the Source section stays and says what was
// confirmed, when it was obtained, and who confirmed it.
export const SourceConfirmed: Story = {
  name: "Source confirmed",
  render: () =>
    rail({
      ...granted,
      privacy_source_reviews: [],
      privacy_confirmed_source: {
        case_id: "case-source",
        source_kind: "in_person_permission",
        source_obtained_at: "2026-11-15T12:00:00Z",
        confirmed_at: "2026-11-16T12:00:00Z",
        confirmed_by: {
          actor_type: "human",
          actor_id: "human:u-admin",
          actor_name: "Demo Admin",
        },
      },
    }),
};

// On one Shortlist, for a seat that may change lists: the chip, Add to
// Shortlist and the way to every list.
export const Lists: Story = {
  name: "Lists, with Add to Shortlist",
  render: () =>
    rail(
      granted,
      guard.entries,
      listsMe(true, [], {
        allow: {
          contact: ["read", "update"],
          list: ["read", "create", "update"],
        },
      }),
    ),
};

export const GrantedAndEmpty: Story = {
  name: "Granted, and genuinely empty",
  render: () => rail(emptyButGranted),
};

export const RelationshipWithheld: Story = {
  name: "Relationship sections withheld",
  render: () => rail(relationshipWithheld),
};

export const EverythingWithheld: Story = {
  name: "Every relationship section withheld",
  render: () => rail(everythingWithheld),
};

export const SignalsPartlyDerivable: Story = {
  name: "Signals only partly derivable",
  render: () => rail(signalsPartlyDerivable),
};

// A workspace whose purposes carry no correspondence class. Email has nothing
// of its own to report and says so, while the grant that does exist keeps its
// own name: a marketing permission drawn against the transport is one the
// composer would then refuse.
export const NoCorrespondencePurpose: Story = {
  name: "Marketing granted, correspondence undefined",
  render: () =>
    rail(granted, [
      {
        purpose_key: "newsletter",
        purpose_label: "Newsletter",
        purpose_class: "marketing",
        channel: "email",
        verdict: "allowed",
        reason: "They opted in on 3 March.",
        reason_code: "consent_confirmed",
      },
    ]),
};

const boughtPhone: View = {
  ...granted,
  contact: {
    ...contact,
    bought_fields: [
      {
        target: "phone:pp-1",
        provider: "surfe",
        applied_at: "2026-06-02T12:00:00Z",
        paid: true,
        trigger: "manual",
      },
    ],
  },
};

// The number and its chat marks share one line; the bought mark sits under
// the number with its kind.
export const BoughtPhone: Story = {
  name: "Bought phone number",
  render: () => rail(boughtPhone),
  play: async ({ canvasElement }) => {
    // browser: layout, the chat marks stay on the number's line and the bought mark sits under it
    const canvas = within(canvasElement);
    await canvas.findAllByRole("link", { name: /^Open chat in / });
    const number = canvas.getByRole("link", {
      name: groupedPhone("+493012345678"),
    });
    const row = number.closest(".recorddetails-reachrow");
    const mark = row?.querySelector(".recorddetails-reachmeta .evmark");
    const chats = row?.querySelector(".callaction-chats");
    if (!mark || !chats) {
      throw new Error("the phone row lost its bought mark or its chat marks");
    }
    const box = number.getBoundingClientRect();
    await expect(mark.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      box.bottom - 0.5,
    );
    await expect(chats.getBoundingClientRect().top).toBeLessThan(box.bottom);
    await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
      document.documentElement.clientWidth,
    );
  },
};

export const BoughtPhonePhone: Story = {
  ...BoughtPhone,
  name: "Bought phone number, phone",
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const LONG_ADDRESS =
  "sebastian.sachsinger.procurement@straight-logistics-holding.de";

// A long address stays inside the narrow Reach column.
export const LongAddress: Story = {
  name: "Long address, phone",
  render: () =>
    rail({
      ...granted,
      contact: {
        ...contact,
        primary_email: LONG_ADDRESS,
        emails: contact.emails?.map((row) => ({ ...row, email: LONG_ADDRESS })),
      },
    }),
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, a long address stays inside its Reach row
    const link = await within(canvasElement).findByRole("link", {
      name: LONG_ADDRESS,
    });
    const row = link.closest(".recorddetails-reachrow");
    if (!row) {
      throw new Error("the address left its Reach row");
    }
    await expect(link.getBoundingClientRect().right).toBeLessThanOrEqual(
      row.getBoundingClientRect().right,
    );
  },
};

const editable: View = {
  ...granted,
  contact: { ...contact, owner_id: "u-1", writable: true },
};

// Each section that holds a field this reader may change ends its label line
// in Edit, and Escape hands focus back to it.
export const SectionEdits: Story = {
  name: "Section edits",
  render: () => rail(editable),
  play: async ({ canvasElement }) => {
    // browser: portal-focus, Escape on the More details dialog hands focus back to its Edit button
    const user = userEvent.setup();
    const details = await waitFor(() => {
      const summary = document.querySelector<HTMLElement>(
        ".recorddetails-disclosure > summary",
      );
      if (!summary) throw new Error("The details toggle has not arrived.");
      return summary;
    });
    if (details?.getAttribute("aria-expanded") === "false")
      await user.click(details);
    const about = await within(canvasElement).findByRole("button", {
      name: "Edit More details",
    });
    about.focus();
    await user.keyboard("{Enter}");
    const dialog = await screen.findByRole("dialog", {
      name: englishCopy["record.details.more"],
    });
    await waitFor(() => expect(dialog).toBeVisible());
    await user.keyboard("{Escape}");
    await waitFor(() => expect(about).toHaveFocus());
  },
};

export const SectionEditsDark: Story = {
  ...SectionEdits,
  name: "Section edits, dark",
  globals: { theme: "dark" },
};

export const SectionEditsPhone: Story = {
  ...SectionEdits,
  name: "Section edits, phone",
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A reader without the write grant reads every section and is offered no Edit.
export const SectionEditsReadOnly: Story = {
  name: "Section edits, read only",
  render: () => rail(editable, guard.entries, meRoute({ contact: ["read"] })),
};
