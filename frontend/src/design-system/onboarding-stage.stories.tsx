// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { de } from "../i18n/de";
import { AiRuntimeChip } from "./airuntimechip";
import { Button, Field, TextInput } from "./atoms";
import { OnboardingStage } from "./onboarding-stage";

// The room, in the three states that are decisions rather than content: unlit
// because no model is bound yet, lit because one is, and top-anchored because
// what stands in it is going to grow while somebody reads it.
//
// Worth flipping the Theme control on each. The Core goes opaque on paper and
// emissive on a dark ground, and the room's two washes are alpha tints that
// have to read on both.
const meta: Meta<typeof OnboardingStage> = {
  title: "Components/Layout and structure/Onboarding stage",
  component: OnboardingStage,
  parameters: { layout: "fullscreen" },
};
export default meta;

type Story = StoryObj<typeof OnboardingStage>;

// The one screen in the product whose room is dark: nothing has been bound, so
// there is nothing an agent has done for the indigo to be about.
export const Unlit: Story = {
  args: {
    lit: false,
    coreStateLabel: "Core · idle",
    progress: { steps: ["The model", "Platform"], at: 0 },
    eyebrow: "First run · 1 of 2",
    title: "Choose a model provider",
    sub: "Margince provides no inference of its own, so it works through your vendor account.",
    children: <Button variant="primary">Continue</Button>,
  },
};

// A model is bound. The room carries it from here on, and it means that and
// nothing else.
export const Lit: Story = {
  args: {
    lit: true,
    coreStateLabel: "Core · idle",
    progress: { steps: ["The model", "Platform"], at: 1 },
    eyebrow: "First run · 2 of 2",
    title: "Connect a Google app",
    sub: "Mailboxes are connected through a Google OAuth app you own, so mail is read with your company’s own credentials.",
    children: <Button variant="primary">Continue</Button>,
  },
};

// A phone, where the band's end slot takes a row of its own under the mark.
export const OnAPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: { ...Lit.args, coreStateLabel: "Core · reading input" },
};

// A room short against its own text: a phone on its side here, and any phone
// read at large text. The Core folds away so the question keeps the height, and
// its state stays in words on the band.
export const OnAShortPhone: Story = {
  globals: { viewport: { value: "phoneOnItsSide" } },
  tags: ["uat-phone-on-its-side"],
  args: OnAPhone.args,
};

// The longest end slot a laptop meets: the German runtime chip outgrows its
// third at 1024px, so the slot wraps after the state in words and the chip
// keeps the theme toggle beside it. Pinned to that width here, as fe-uat pins
// every non-phone story, so the play fails at a width where nothing wraps
// rather than passing on a band that never had to.
export const AGermanChipAtALaptopWidth: Story = {
  parameters: {
    viewport: {
      options: {
        laptop: {
          name: "Laptop (1024px)",
          styles: { width: "1024px", height: "720px" },
        },
      },
    },
  },
  globals: { viewport: { value: "laptop" } },
  args: {
    ...Lit.args,
    coreStateLabel: de["ob.core.warning"],
    aside: (
      <AiRuntimeChip
        configured="deepseek-chat"
        locale="de"
        labels={{
          configured: de["ob.ai.configured"],
          used: de["ob.ai.modelsUsed"],
          route: de["ob.ai.route"],
          calls: de["ob.ai.calls"],
          tokens: de["ob.ai.tokens"],
          latency: de["ob.ai.latency"],
          estimatedCost: de["ob.ai.estimatedCost"],
          partial: de["ob.ai.partialEstimate"],
          awaiting: de["ob.ai.awaitingModel"],
          unavailable: de["ob.ai.notAvailableYet"],
          chip: de["ob.ai.runtimeChip"],
          answering: de["ob.ai.answeringNow"],
          scope: de["ob.ai.runScope"],
        }}
      />
    ),
  },
  play: async ({ canvasElement }) => {
    // browser: layout, the tools sit below the core state and the toggle stays inside the band
    const toggle = await within(canvasElement).findByRole("button", {
      name: /theme/i,
    });
    const band = canvasElement.querySelector(".ob-stage-band");
    const state = canvasElement.querySelector(".ob-stage-corestate");
    const tools = canvasElement.querySelector(".ob-stage-tools");
    if (band === null || state === null || tools === null) {
      throw new Error("the band drew without its state or its tools");
    }
    await expect(tools.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      state.getBoundingClientRect().bottom,
    );
    await expect(toggle.getBoundingClientRect().right).toBeLessThanOrEqual(
      band.getBoundingClientRect().right,
    );
  },
};

// The read theatre's anchor. A surface that gains a tile per page cannot be
// centred: the column would re-centre on every arrival and carry the line
// somebody is reading upward while they read it.
export const GrowingAndTopAnchored: Story = {
  args: {
    lit: true,
    anchor: "start",
    coreState: "ingest",
    coreFeed: true,
    coreProgress: 0.4,
    // The orb steps back once the reader has work of their own to watch. Same
    // element, same place, less room.
    coreScale: "work",
    coreStateLabel: "Core · reading input",
    title: "Reading gradion.com",
    sub: "Following the pages that say what this company does.",
    children: <p className="t-body">Nine pages read, four still to reach.</p>,
  },
};

// A question longer than the room it is asked in, which is the state the rail
// exists for. The BOARD scrolls; the band above it and the rail below it do
// not, so Continue is on screen from wherever the reader is in the form — and
// the card itself is capped to the window rather than growing past it, which is
// what makes that true. Before the cap the room simply grew and the page
// scrolled, and the verb sat at the bottom of a card several screens tall.
//
// Worth checking at a SHORT preview height as well as a tall one: at a height
// the form fits into there is nothing to scroll and the story shows the
// ordinary case instead of the one it is here for.
export const ABoardLongerThanTheRoom: Story = {
  args: {
    lit: true,
    coreScale: "work",
    anchor: "start",
    coreStateLabel: "Core · idle",
    title: "Tell me about the work",
    sub: "Nothing here is guessed. Every line you leave empty stays empty.",
    hint: "Answers are saved as you go; leaving is safe.",
    actions: <Button variant="primary">Continue</Button>,
    children: (
      <>
        {[
          "Products and services",
          "Who do you sell it to?",
          "What does a good customer look like?",
          "Where do most of them come from?",
          "What do you charge for?",
          "Who do you lose deals to?",
          "How long does a deal usually take?",
          "What has to be true before you send an offer?",
        ].map((question) => (
          <Field key={question} label={question}>
            {(control) => <TextInput {...control} />}
          </Field>
        ))}
      </>
    ),
  },
};

// No eyebrow and no band, because not every flow numbers itself — the gate does
// not, and inventing a step counter for it would be copy nobody wrote. The band
// disappears entirely rather than drawing an empty rule: a frame with nothing in
// it is chrome describing itself.
export const WithoutAnEyebrow: Story = {
  args: {
    lit: true,
    title: "Where does your company live on the web?",
    sub: "One address is enough. Everything after this starts from what is on it.",
    children: <Button variant="primary">Read the site</Button>,
  },
};
