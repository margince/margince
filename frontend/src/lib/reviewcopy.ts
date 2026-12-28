// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { dateTimeFormat } from "../format/formatters";
import { UTC_ZONE } from "../format/timezone";
import type { Locale } from "../i18n";
import type { HomeDealRow } from "./homedeals";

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
  function localDate(
    whole: string,
    year: string | undefined,
    month: number,
    day: string,
    prefix?: string,
  ) {
    const date = new Date(Date.UTC(Number(year ?? 2000), month, Number(day)));
    if (date.getUTCMonth() !== month) return whole;
    const local = dateTimeFormat(locale, {
      timeZone: UTC_ZONE,
      day: "numeric",
      month: locale === "de" ? "long" : "short",
      year: year ? "numeric" : undefined,
    }).format(date);
    return prefix ? prefix + " " + local : local;
  }
  const dated = text.replace(
    /\b([12]\d{3})-(0[1-9]|1[012])-(0[1-9]|[12]\d|3[01])\b/gu,
    (whole, year: string, month: string, day: string) =>
      localDate(whole, year, Number(month) - 1, day),
  );
  if (locale === "en") return dated;
  return dated.replace(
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
      return localDate(whole, year, month, day, prefix);
    },
  );
}

export function dealText({ sentence, source }: HomeDealRow, locale: Locale) {
  return sentence.made_by === "model" && sentence.text !== source.task_title
    ? reviewDates(sentence.text, locale)
    : sentence.text;
}

export function dealReviewWords(
  row: HomeDealRow,
  locale: Locale,
): string | undefined {
  const { sentence } = row;
  const text =
    sentence.made_by === "model"
      ? reviewCopy(sentence.text, undefined, row.company?.name)
      : sentence.text;
  if (!text) return row.source.task_title;
  // The live due time outlasts the relative date written in the brief.
  if (
    row.state === "scheduled" &&
    row.due &&
    row.source.kind === "meeting" &&
    row.sentence.made_by === "rule" &&
    !row.pause_ends_at
  )
    return undefined;
  // The dated source and Review chip already explain the action.
  if (
    row.state === "review" &&
    row.source.kind === "review" &&
    row.source.at &&
    row.source.activity_kind &&
    !row.pause_ends_at &&
    row.sentence.made_by === "rule"
  )
    return undefined;
  const task = row.source.task_title;
  if (task === text) return task;
  if (sentence.made_by === "model") {
    const local = reviewDates(text, locale);
    return !task || row.private_check ? local : `${task} · ${local}`;
  }
  if (!task) return text;
  return row.pause_ends_at ? `${task} · ${text}` : task;
}
