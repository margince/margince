// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { SheetStory } from "./sheetstory";

// A front page's story at its three sizes. The lead alone carries a body, and
// its first paragraph opens on a drop cap.
const meta: Meta<typeof SheetStory> = {
  title: "Components/Text and data display/Sheet story",
  component: SheetStory,
  // The document's language decides where a long word may break.
  decorators: [
    (Story, context) => (
      <LocaleProvider
        initial={context.parameters.locale === "de" ? "de" : "en"}
      >
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof SheetStory>;

const open = <button type="button">Fleet renewal 2027</button>;

export const Lead: Story = {
  args: {
    size: "lead",
    mark: "act_now",
    kicker: "Act now · Brandt Logistik GmbH",
    headline: open,
    deck: "Mira asked for the revised offer before the board meets on Thursday.",
    byline: "Mira Brandt · email · 08:12",
    dateline: "Due today, 11:00 · €240,000",
    late: "2 hours late",
    body: (
      <>
        <p>
          The deal has stood in Negotiation since 2 December. Brandt answered
          every message within a day until last week, and the buying committee
          grew from two to four people after the pilot.
        </p>
        <p>
          The offer you sent on 9 December is still the last one they opened.
          Their procurement lead asked about a three-year term twice.
        </p>
      </>
    ),
    action: (
      <button type="button" className="quiet-link">
        Open task →
      </button>
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, the lead's first letter is set larger than its paragraph
    const body = canvasElement.querySelector(".sheet-story-body > p");
    if (!(body instanceof HTMLElement)) throw new Error("the lead has no body");
    const cap = getComputedStyle(body, "::first-letter");
    await expect(Number.parseFloat(cap.fontSize)).toBeGreaterThan(
      2 * Number.parseFloat(getComputedStyle(body).fontSize),
    );
    const deck = within(canvasElement).getByText(/revised offer/);
    await expect(getComputedStyle(deck, "::first-letter").fontSize).toBe(
      getComputedStyle(deck).fontSize,
    );
  },
};

export const Secondary: Story = {
  args: {
    size: "secondary",
    mark: "suggested",
    kicker: "Suggested · Hofmann & Söhne",
    headline: <button type="button">Warehouse sensors, phase two</button>,
    deck: "Margince drafted a follow-up after Jonas went quiet for nine days.",
    byline: "Margince · draft · 07:40",
    dateline: "€86,500",
    action: (
      <button type="button" className="quiet-link">
        Open draft →
      </button>
    ),
  },
};

export const Brief: Story = {
  args: {
    size: "brief",
    mark: "waiting",
    kicker: "Waiting · Kessler AG",
    headline: <button type="button">Support renewal</button>,
    deck: "Waiting on their signature since Friday.",
    dateline: "€12,000",
  },
};

export const LeadPhone: Story = {
  ...Lead,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const LeadDark: Story = { ...Lead, globals: { theme: "dark" } };

// German runs to long compounds: they break by the page's language, never out of
// the column.
export const GermanLongWords: Story = {
  parameters: { locale: "de" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: {
    size: "lead",
    mark: "act_now",
    kicker: "Jetzt handeln · Donaudampfschifffahrtsgesellschaft mbH",
    headline: (
      <button type="button">
        Rahmenvertragsverlängerungsverhandlung Fuhrparkerneuerung
      </button>
    ),
    deck: "Mira bittet vor der Aufsichtsratssitzung am Donnerstag um das überarbeitete Angebot.",
    byline: "Mira Brandt · E-Mail · 08:12",
    dateline: "Fällig heute, 11:00 · 240.000 €",
    late: "2 Stunden zu spät",
    body: "Der Deal steht seit dem 2. Dezember in der Verhandlung. Die Beschaffungsabteilung fragte zweimal nach einer Vertragslaufzeitverlängerung.",
  },
  play: async ({ canvasElement }) => {
    // browser: layout, no word of the headline passes the column's edge
    const headline = within(canvasElement).getByRole("heading", { level: 3 });
    const story = headline.closest("article");
    if (!story) throw new Error("the headline sits outside its story");
    await expect(headline.scrollWidth).toBeLessThanOrEqual(
      story.clientWidth + 1,
    );
  },
};
