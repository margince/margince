// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { dateTimeFormat } from "../format/formatters";
import { UTC_ZONE } from "../format/timezone";
import type { Locale } from "../i18n";

// Drop only complete stock lines from older reviews. A qualification or a date can change an instruction.
const internal = [
  /^(?:no (?:inbound |incoming )?messages (?:yet|available|found)|lead (?:is )?in (?:the )?(?:state|status) [a-z_]+|establish contact and assess needs)\.?$/iu,
  /^(?:(?:bislang )?keine (?:eingehenden )?nachrichten vorhanden(?:; )?)?(?:lead (?:befindet sich |ist )?im status [a-z_]+)?\.?$/iu,
  /^verbindung herstellen und bedarf prüfen\.?$/iu,
  /^(?:chưa có tin nhắn|không có tin nhắn nào|lead (?:đang )?ở trạng thái [a-z_]+|liên hệ và xác định nhu cầu)\.?$/iu,
];

function keep(line: string) {
  return !internal.some((pattern) => pattern.test(line));
}

// Matching the company keeps an instruction like "Check with Alex" intact.
export function decisionTitle(
  text: string,
  company?: string,
  subject = company,
) {
  const prefix = `Check ${company} whether to `;
  if (!company || !text.startsWith(prefix)) return text;
  const [choice, ...reason] = text.slice(prefix.length).split("\n");
  if (!choice?.includes(" or ") || /[.!?]/u.test(choice)) return text;
  return [`${subject} — should we ${choice}?`, ...reason].join("\n");
}

export function reviewCopy(
  text?: string | null,
  name?: string,
  company?: string,
) {
  const copy = text?.trim();
  if (!copy) return;
  const prefix = name && copy.startsWith(`${name} — `) ? `${name} — ` : "";
  const kept = copy
    .slice(prefix.length)
    .split("\n")
    .flatMap((line) => {
      const parts = line.split(/(?<=[.!?])\s+(?=\p{Lu})/u);
      if (!line || parts.every(keep)) return [line];
      const visible = parts.filter(keep).join(" ");
      return visible ? [visible] : [];
    })
    .join("\n")
    .trim();
  if (!kept) return;
  const title = decisionTitle(kept, company, prefix ? name : company);
  return title === kept ? prefix + kept : title;
}

const months = "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec".split(" ");

// Use only on review prose. A month without a year needs a date cue to avoid changing names.
export function reviewDates(text: string, locale: Locale) {
  if (locale === "en") return text;
  return text.replace(
    /\b(?:(am|dem|bis zum|zum|vom) )?([1-9]|[12]\d|3[01])(?:\.(?! [A-Z][a-z]{2}\.))? ([A-Z][a-z]{2})(?: ([12]\d{3}))?\b/gu,
    (
      whole,
      prefix: string | undefined,
      day: string,
      short: string,
      year: string | undefined,
    ) => {
      if (!year && (!prefix || locale !== "de")) return whole;
      const month = months.indexOf(short);
      if (month < 0) return whole;
      const date = new Date(Date.UTC(Number(year ?? 2000), month, Number(day)));
      if (date.getUTCMonth() !== month) return whole;
      const local = dateTimeFormat(locale, {
        timeZone: UTC_ZONE,
        day: "numeric",
        month: locale === "de" ? "long" : "short",
        year: year ? "numeric" : undefined,
      }).format(date);
      return prefix ? prefix + " " + local : local;
    },
  );
}
