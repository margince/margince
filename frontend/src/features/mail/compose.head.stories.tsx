// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import {
  type PickableProject,
  ProjectPicker,
} from "../../design-system/projectpicker";
import { StoryProviders } from "../../testing/story-utils";
import { ReplyStandingNotice, SubjectTagSwitch } from "./compose.head";
import { SubjectRow } from "./composehead";

const KEY = "[N2P-1]";
const PROJECTS: PickableProject[] = [
  {
    project_id: "pr-9",
    name: "Netcare 2 project",
    key: "N2P-1",
    phase: "delivering",
  },
];
const LONG_SUBJECT =
  "Re: Angebot für die Erweiterung der Lagerverwaltung, zweite Ausbaustufe mit Schnittstelle zum ERP";
const NAMES: Record<string, string> = {
  "u-charlotte": "Charlotte Weber",
  "u-long": "Maximiliane Hohenstein-Wittelsbach von Brandenburg",
  "u-long-2": "Nguyễn Thị Phương Thảo Bảo Ngọc",
};
const nameOf = (_type: string, id: string) => NAMES[id];

function Head({
  initialSubject = "Re: Angebot",
  seats = [],
  offThread = false,
  owner,
}: Readonly<{
  initialSubject?: string;
  seats?: readonly string[];
  offThread?: boolean;
  owner?: string;
}>) {
  const [subject, setSubject] = useState(`${KEY} ${initialSubject}`);
  const [tagged, setTagged] = useState(true);
  // The catalog shows the switch and the field moving together; the tagging
  // rules themselves are composefiling's, and its tests hold them.
  const turn = (next: boolean) => {
    setTagged(next);
    setSubject((current) =>
      next ? `${KEY} ${current}` : current.replace(`${KEY} `, ""),
    );
  };
  return (
    <StoryProviders>
      <div className="form-stack">
        <ReplyStandingNotice
          seats={seats}
          offThread={offThread}
          owner={owner}
          nameOf={nameOf}
        />
        <SubjectRow
          subject={subject}
          onChange={setSubject}
          invalid={false}
          need="Enter a subject."
          aside={
            <ProjectPicker
              projects={PROJECTS}
              projectId="pr-9"
              onChange={() => {}}
              compact
            />
          }
          under={
            <SubjectTagSwitch
              filing={{ tagged, setTagged: turn }}
              disabled={false}
            />
          }
        />
      </div>
    </StoryProviders>
  );
}

// Nothing in the head is cut at its own edge or pushes the page sideways. A text
// field scrolls its value by design, so only the lines around it are measured.
async function expectNothingCut(canvasElement: HTMLElement) {
  await within(canvasElement).findByRole("switch", {
    name: /project key/,
  });
  for (const line of canvasElement.querySelectorAll<HTMLElement>(
    ".form-stack :is(p, label)",
  )) {
    // A visually hidden label is one pixel wide by design.
    if (line.clientWidth <= 1) continue;
    await expect(line.scrollWidth).toBeLessThanOrEqual(line.clientWidth + 1);
  }
  await expect(document.documentElement.scrollWidth).toBeLessThanOrEqual(
    document.documentElement.clientWidth,
  );
}

const meta: Meta = {
  title: "Patterns/Compose mail/Subject and reply notice",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

/** The key goes out by default; turning it off takes it out of the subject. */
export const KeySwitch: Story = {
  render: () => <Head />,
};

/** At phone width the switch takes its own line under a long subject. */
export const KeySwitchPhone: Story = {
  render: () => <Head initialSubject={LONG_SUBJECT} />,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, no line of the head is cut and the page does not scroll sideways
    await expectNothingCut(canvasElement);
  },
};

/** A colleague's mailbox took the thread; the reply goes to the To line. */
export const ColleagueMailbox: Story = {
  render: () => <Head seats={["u-charlotte"]} />,
};

/** The reader is not on the thread, and the deal owner is named. */
export const NotOnThread: Story = {
  render: () => (
    <Head seats={["u-charlotte"]} offThread owner="Charlotte Weber" />
  ),
};

/** Nobody's mailbox took it, so the off-thread fact stands on its own. */
export const NotOnThreadAlone: Story = {
  render: () => <Head offThread owner="Charlotte Weber" />,
};

/** A deal with no owner the roster can name says only the first fact. */
export const NotOnThreadOwnerUnknown: Story = {
  render: () => <Head seats={["u-charlotte"]} offThread />,
};

/** Long names in a phone-wide head: every line wraps, nothing is cut. */
export const LongNamesPhone: Story = {
  render: () => (
    <Head
      initialSubject={LONG_SUBJECT}
      seats={["u-long", "u-long-2"]}
      offThread
      owner={NAMES["u-long"]}
    />
  ),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, no line of the head is cut and the page does not scroll sideways
    await expectNothingCut(canvasElement);
  },
};
