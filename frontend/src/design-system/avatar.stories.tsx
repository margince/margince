// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { CSSProperties } from "react";
import { PORTRAIT, WHITE_PORTRAIT } from "../testing/seatphotos";
import { Avatar } from "./atoms";
import { AVATAR_KINDS, type AvatarKind, avatarShapeOf } from "./avatarfallback";
import { CellStack } from "./cellstack";
import { Heading } from "./heading";

// Most records never get a photo or a logo. A reader learns them by the tone,
// the outline and the initials, so many records stand side by side here.
const meta: Meta<typeof Avatar> = {
  title: "Components/Images and icons/Avatar",
  component: Avatar,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof Avatar>;

type Sample = Readonly<{
  name: string;
  kind?: AvatarKind;
  meta: string;
}>;

// The seeded records first, then invented ones: shared initials, an address-only
// reader, one word, and a script with no case to split on.
const SAMPLES: readonly Sample[] = [
  { name: "Alice Müller", meta: "Head of Purchasing · Demo GmbH" },
  { name: "Bob Schmidt", meta: "Operations · Demo GmbH" },
  { name: "Carol Wagner", meta: "CFO · Demo GmbH" },
  { name: "Demo GmbH", kind: "company", meta: "Wholesale · Berlin" },
  { name: "Demo Admin", meta: "Workspace owner" },
  {
    name: "Brandt Automotive GmbH",
    kind: "company",
    meta: "Automotive · Hamburg",
  },
  { name: "Anna Schulz", meta: "Buyer · Nordwind Energie" },
  { name: "Andreas Sommer", meta: "Plant manager · Voltaq" },
  { name: "Aylin Sahin", meta: "Procurement · Kessler Bau" },
  { name: "Maximilian Weber", meta: "Managing director" },
  { name: "Mia Wolf", meta: "Office manager" },
  { name: "Priya Nair", meta: "Chief Procurement Officer" },
  { name: "Jonas Becker", meta: "Sales engineer" },
  { name: "Lena Hoffmann", meta: "Controller" },
  { name: "Tomás García", meta: "Logistics lead" },
  { name: "Chloé Dubois", meta: "Legal counsel" },
  { name: "Oluwaseun Adeyemi", meta: "IT lead" },
  { name: "jane.doe@example.com", meta: "Known only by an address" },
  { name: "Madonna", meta: "One word" },
  { name: "李小龍", meta: "No case to split on" },
  { name: "Ana-Sofía Ruiz", meta: "Hyphenated given name" },
  { name: "van der Berg", meta: "Lower-case particle" },
  { name: "Dr. Sofia Meier", meta: "A title before the name" },
  { name: "Dipl.-Ing. Max Bauer", meta: "A joined title" },
  { name: "Dr. Weiss", meta: "A title and a surname" },
  { name: "Dr. Oetker", kind: "company", meta: "A title in the brand" },
  { name: "Dara O'Brien", meta: "An apostrophe in the name" },
  { name: "Müller", meta: "One word with a diacritic" },
  { name: "李", meta: "A single glyph" },
  { name: "Voltaq Systems", kind: "company", meta: "Industrial IoT · Munich" },
  { name: "Nordwind Energie AG", kind: "company", meta: "Utilities · Kiel" },
  { name: "Kessler Bau GmbH", kind: "company", meta: "Construction · Leipzig" },
  { name: "Kessler Bank", kind: "company", meta: "Finance · Frankfurt" },
  { name: "Helios Solar", kind: "company", meta: "Energy · Freiburg" },
  { name: "Atlas Logistik", kind: "company", meta: "Freight · Bremen" },
  {
    name: "Bergmann & Söhne",
    kind: "company",
    meta: "Family business · Essen",
  },
  { name: "Quantum Pharma", kind: "company", meta: "Life sciences · Basel" },
  {
    name: "Internationale Fahrzeugtechnik",
    kind: "company",
    meta: "Automotive",
  },
  { name: "Mühlenwerk", kind: "company", meta: "Food · Ulm" },
  { name: "Orbit Media", kind: "company", meta: "Agency · Cologne" },
  {
    name: "Silberstein Consulting",
    kind: "company",
    meta: "Advisory · Vienna",
  },
  { name: "Tanaka Robotics", kind: "company", meta: "Automation · Osaka" },
  {
    name: "Zeller Maschinenbau",
    kind: "company",
    meta: "Machinery · Stuttgart",
  },
  {
    name: "Grünwald Immobilien",
    kind: "company",
    meta: "Real estate · Munich",
  },
  { name: "Polar Data", kind: "company", meta: "Software · Oslo" },
  { name: "Riverside Foods", kind: "company", meta: "Retail · Dublin" },
  { name: "Emerald Health", kind: "company", meta: "Care · Zurich" },
];

const SIZES = ["sm", "md", "lg", "xl"] as const;

const column: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "var(--space-6)",
};
const wall: CSSProperties = {
  display: "flex",
  flexWrap: "wrap",
  gap: "var(--space-2)",
  alignItems: "center",
};
const list: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(auto-fill, minmax(280px, 1fr))",
  gap: "var(--space-3) var(--space-6)",
};
const header: CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: "var(--space-4)",
};

// Each sample's record id, which is what a real chip is keyed on.
const idOf = (sample: Sample) => `record-${SAMPLES.indexOf(sample) + 1}`;

export const Gallery: Story = {
  render: () => (
    <div style={column}>
      {SIZES.map((size) => (
        <section key={size} style={column}>
          <span className="t-label">Every record at {size}</span>
          <div style={wall}>
            {SAMPLES.map((sample) => (
              <Avatar
                key={sample.name}
                name={sample.name}
                identity={idOf(sample)}
                kind={sample.kind}
                size={size}
              />
            ))}
          </div>
        </section>
      ))}
      <section style={column}>
        <span className="t-label">In a list row</span>
        <div style={list}>
          {SAMPLES.map((sample) => (
            <span key={sample.name} className="avatar-row">
              <Avatar
                name={sample.name}
                identity={idOf(sample)}
                kind={sample.kind}
              />
              <CellStack>
                <span className="t-name">{sample.name}</span>
                <span className="t-caption">{sample.meta}</span>
              </CellStack>
            </span>
          ))}
        </div>
      </section>
      <section style={column}>
        <span className="t-label">In a record header</span>
        {SAMPLES.slice(0, 6).map((sample) => (
          <div key={sample.name} style={header}>
            <Avatar
              name={sample.name}
              identity={idOf(sample)}
              kind={sample.kind}
              size="xl"
            />
            <CellStack>
              <Heading size="large">{sample.name}</Heading>
              <span className="t-caption">{sample.meta}</span>
            </CellStack>
          </div>
        ))}
      </section>
      <section style={column}>
        <span className="t-label">
          A logo draws no tone: a square mark and a wide wordmark sit inside the
          company's square, and only a logo that fails falls back to the tone
        </span>
        <div style={wall}>
          <Avatar
            name="Northwind Handel"
            identity="record-logo-square"
            kind="company"
            size="xl"
            src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'%3E%3Crect x='8' y='8' width='48' height='48' rx='10' fill='%230b7a53'/%3E%3C/svg%3E"
          />
          <Avatar
            name="Northwind Handel"
            identity="record-logo-wide"
            kind="company"
            size="xl"
            src="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 160 40'%3E%3Crect width='160' height='40' rx='6' fill='%230e7490'/%3E%3C/svg%3E"
          />
          <Avatar
            name="Northwind Handel"
            identity="record-logo-broken"
            kind="company"
            size="xl"
            src="data:image/png;base64,AAAA"
          />
        </div>
      </section>
    </div>
  ),
};

// The kind is the outline and the tone stays the record's. One name drawn as
// every kind keeps its colour, so only the outline tells them apart.
const KIND_NAMES = [
  "Mia Wolf",
  "Internationale Fahrzeugtechnik",
  "Ana-Sofía Ruiz",
];

export const Kinds: Story = {
  render: () => (
    <div style={column}>
      {AVATAR_KINDS.map((kind) => (
        <section key={kind} style={column}>
          <span className="t-label">
            {kind}: {avatarShapeOf(kind)}
          </span>
          <div style={wall}>
            {KIND_NAMES.flatMap((name) =>
              SIZES.map((size) => (
                <Avatar
                  key={`${name}-${size}`}
                  name={name}
                  identity={`kind-${name}`}
                  kind={kind}
                  size={size}
                />
              )),
            )}
          </div>
        </section>
      ))}
    </div>
  ),
};

export const KindsDark: Story = {
  ...Kinds,
  globals: { theme: "dark" },
};

// Keyed on the record id, so a rename does not move the tone.
export const KeyedOnTheRecord: Story = {
  render: () => (
    <div style={wall}>
      <Avatar identity="company_7f3" name="Voltaq Systems" />
      <Avatar identity="company_7f3" name="Voltaq Systems GmbH" size="md" />
    </div>
  ),
};

// The white picture is the case for the control-edge ring: without it the chip has no edge.
export const SeatPhoto: Story = {
  render: () => (
    <div style={column}>
      {[PORTRAIT, WHITE_PORTRAIT].map((photo) => (
        <div key={photo} style={wall}>
          {SIZES.map((size) => (
            <Avatar
              key={size}
              name="Lena Hoffmann"
              identity={photo === PORTRAIT ? "seat-lena" : "seat-lena-white"}
              photo={photo}
              size={size}
            />
          ))}
        </div>
      ))}
      <div style={wall}>
        <Avatar
          name="Lena Hoffmann"
          identity="seat-broken"
          photo="data:image/png;base64,AAAA"
          size="xl"
        />
      </div>
    </div>
  ),
};

export const SeatPhotoDark: Story = {
  ...SeatPhoto,
  globals: { theme: "dark" },
};

// Every kind's outline at the sizes a chip is drawn: the scale's rungs and the
// smaller marks a dense row brings. Partners are companies, so they are square.
const OUTLINE_SAMPLES: readonly { kind: AvatarKind; name: string }[] = [
  { kind: "human", name: "Mareike Kessler" },
  { kind: "lead", name: "Lena Fischer" },
  { kind: "company", name: "Contentsquare" },
  { kind: "deal", name: "Contentsquare Rollout" },
  { kind: "project", name: "Contentsquare Onboarding" },
];

const OUTLINE_SIZES = [16, 20, 24, 32, 40, 96] as const;

const outlineSheet = [
  ...OUTLINE_SIZES.map(
    (px) =>
      `[data-px="${px}"] > .avatar { inline-size: ${px}px; block-size: ${px}px; }`,
  ),
  '[data-px="96"] > .avatar { font: var(--fontHeadingLarge) }',
].join("\n");

const outlineRow: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "180px repeat(6, 104px)",
  alignItems: "center",
};

const SQUARE_LOGO =
  "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'%3E%3Crect width='64' height='64' rx='12' fill='%230b7a53'/%3E%3C/svg%3E";

export const Outlines: Story = {
  render: () => (
    <div style={column}>
      <style>{outlineSheet}</style>
      {OUTLINE_SAMPLES.map(({ kind, name }) => (
        <div key={kind} style={outlineRow}>
          <span className="t-label">
            {kind}: {avatarShapeOf(kind)}
          </span>
          {OUTLINE_SIZES.map((px) => (
            <span key={px} data-px={px} style={wall}>
              <Avatar name={name} identity={`outline-${kind}`} kind={kind} />
            </span>
          ))}
        </div>
      ))}
      <section style={column}>
        <span className="t-label">Mixed, as a list row draws them</span>
        <div style={column}>
          {OUTLINE_SAMPLES.map(({ kind, name }) => (
            <span key={kind} className="avatar-row">
              <Avatar name={name} identity={`outline-${kind}`} kind={kind} />
              <CellStack>
                <span className="t-name">{name}</span>
                <span className="t-caption">{kind}</span>
              </CellStack>
            </span>
          ))}
        </div>
      </section>
      <section style={column}>
        <span className="t-label">
          A company badge keeps its square and ring on every outline; a logo
          keeps to the middle of a plus or hexagon
        </span>
        <div style={wall}>
          {OUTLINE_SAMPLES.map(({ kind, name }) => (
            <Avatar
              key={kind}
              name={name}
              identity={`outline-${kind}`}
              kind={kind}
              badge={kind === "company" ? null : SQUARE_LOGO}
              size="xl"
            />
          ))}
          {(["deal", "project"] as const).map((kind) => (
            <Avatar
              key={`logo-${kind}`}
              name="Northwind Handel"
              identity={`outline-logo-${kind}`}
              kind={kind}
              src={SQUARE_LOGO}
              size="xl"
            />
          ))}
        </div>
      </section>
    </div>
  ),
};

export const OutlinesDark: Story = {
  ...Outlines,
  globals: { theme: "dark" },
};
