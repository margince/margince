// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type {
  ExtensionDescriptor,
  ExtensionHomeChangeDescriptor,
} from "@composition/extensions";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { ExtensionHomeSection } from "../../lib/extensionhome";
import { findExtension } from "../../lib/extensions";

type Translate = ReturnType<typeof useT>;

const SECTION_WORDS: Readonly<Record<ExtensionHomeSection, MessageKey>> = {
  meetings: "extAccess.home.section.meetings",
  win: "extAccess.home.section.win",
  work_queue: "extAccess.home.section.work_queue",
  pipeline: "extAccess.home.section.pipeline",
  leads: "extAccess.home.section.leads",
  other_work: "extAccess.home.section.other_work",
};

// A section this build has no word for shows as its own name, so a change is
// never hidden from the admin.
function sectionWord(name: string | undefined, t: Translate): string {
  const key = Object.entries(SECTION_WORDS).find(([id]) => id === name)?.[1];
  return key ? t(key) : (name ?? "");
}

function changeSentence(
  change: ExtensionHomeChangeDescriptor,
  t: Translate,
): string {
  const section = sectionWord(change.section, t);
  const after = change.after ? sectionWord(change.after, t) : "";
  switch (change.action) {
    case "hide":
      return t("extAccess.home.hide", { section });
    case "move":
      return after
        ? t("extAccess.home.moveAfter", { section, after })
        : t("extAccess.home.moveFirst", { section });
    default:
      return after
        ? t("extAccess.home.addAfter", { after })
        : t("extAccess.home.addFirst");
  }
}

/** Whether a unit tailors Home at all. */
export function tailorsHome(name: string): boolean {
  return findExtension(name)?.home !== undefined;
}

/**
 * Each change a unit makes to Home, in words, with the reason its author gave.
 * It reads the registry the SPA composed, which the same declarations built.
 */
export function UnitHomeChanges({
  unit,
}: Readonly<{ unit: ExtensionDescriptor }>) {
  const t = useT();
  const home = unit.home;
  const sentences = [
    ...(home?.replace
      ? [
          {
            key: "replace",
            text: t("extAccess.home.replace"),
            reason: home.replace.reason,
          },
        ]
      : []),
    ...(home?.changes ?? []).map((change, i) => ({
      key: `${change.action}:${i}`,
      text: changeSentence(change, t),
      reason: change.reason,
    })),
  ];
  return (
    <ul className="ext-brings-list">
      {sentences.map(({ key, text, reason }) => (
        <li key={key}>
          <strong>{text}</strong>
          {` — ${reason}`}
        </li>
      ))}
    </ul>
  );
}

/** The Home row of a unit's "brings" list, for a unit that tailors Home. */
export function homeFacts(name: string, t: Translate) {
  const unit = findExtension(name);
  return unit?.home
    ? [
        {
          key: "home",
          term: t("extAccess.brings.home"),
          value: <UnitHomeChanges unit={unit} />,
        },
      ]
    : [];
}
