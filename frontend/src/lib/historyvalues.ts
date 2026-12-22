import {
  formatActivityWhen,
  type OccurredPrecision,
} from "../format/activitywhen";
import { isRealCalendarDay } from "../format/calendarday";
import { EMAIL_TYPE_LABEL, PHONE_TYPE_LABEL } from "../format/contactchannels";
import {
  formatDateAbbrev,
  formatDateTime,
  formatMoneyOrAbsent,
} from "../format/format";
import { INDUSTRY_FIELD, industryWords } from "../format/industry";
import { sizeBandRange } from "../format/sizeband";
import { type Locale, translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { historyValueLabel } from "./historyvaluelabels";
import { isUuid } from "./uuid";

// A history value read the way the rest of the record page reads it.
//
// The audit spine projects every value as a string, including the integer
// minor-unit count money is stored in, an ISO instant, a jsonb array, a bare
// id, and a storage path. Printed as stored, none of those says what it
// MEANS: a deal moving from 2500000 to 4150000 reads as millions beside tiles
// that show the same figure as €25,000.00 — and a value the reader misreads by
// a hundredfold is the one thing that must not sit next to a button that puts
// changes back; `2026-08-26T02:12:07.551698Z` is a moment a reader has to
// parse by hand; `01a03bd4-...` names nothing they recognise; and
// `dataset:margince-demo-database/datasets/v1/logos/akeneo.com.png` buries the
// one part of it — the file — under a path nobody asked to read. Each rule
// below turns one stored shape into the claim it is actually making; anything
// the rules do not recognise is returned exactly as stored, which is the safe
// default for a value this function cannot explain.
//
// Money is checked FIRST and unconditionally: a `*_minor` column is money
// whatever else it happens to look like. The scale is the CURRENCY's and
// never a constant — `formatMoneyOrAbsent` resolves it through
// `format/minorunits.ts`, which mirrors the server's ISO 4217 table, so a
// currency with no minor unit keeps its digits instead of losing two of them.

// A column holding an integer minor-unit amount, by the suffix the contract
// spells it with. A rule rather than a list: a money column added upstream is
// formatted the day it appears, where a list would render the new one raw.
export function isMinorUnitField(field: string): boolean {
  return field.endsWith("_minor");
}

// RFC 3339 with either tail the backend actually emits — fractional seconds
// and/or a zone offset ("...+07:00", "...551698Z"). Anchored at BOTH ends so a
// value that merely CONTAINS a date-shaped run (a path segment, a free-text
// note) is never mistaken for a timestamp; checked before the path rule below
// for the same reason, since a timestamp's offset ("+07:00") is exactly the
// kind of trailing run a looser path pattern could also claim.
const ISO_TIMESTAMP =
  /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:?\d{2})$/;

// A path or URI: at least one "/" separating two non-blank segments. Checked
// after the timestamp rule (its offset can carry digits and colons but never
// a slash) so a value never matches both.
// The head excludes "/" so the slash this matches is the FIRST one. That is
// the same accept set — the tail may still hold slashes of its own — reached
// without the head and the tail competing for every slash in between, which is
// quadratic on a long path-shaped value.
const PATH_LIKE = /^[^\s/]*\/\S+$/;

/** A JSON array, or `undefined` when the value does not parse as one. */
function asJsonArray(value: string): unknown[] | undefined {
  // A value that fails to parse, or parses to something other than an array,
  // is simply not a JSON array — a branch this function takes, not an error
  // condition to report. Every other stored shape (plain strings, uuids)
  // reaches JSON.parse too, and throwing here would make it exceptional for
  // the common case instead of the rare one.
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch {
    return undefined;
  }
  return Array.isArray(parsed) ? parsed : undefined;
}

// An activity's time takes the precision stored beside it in the same image.
// An image that carries no precision holds an instant.
export function precisionOf(
  image: Readonly<Record<string, unknown>>,
  field: string,
): OccurredPrecision | undefined {
  if (field !== "occurred_at") {
    return undefined;
  }
  // The image is untyped jsonb, so each spelling is read back by name.
  switch (image.occurred_precision) {
    case "day":
      return "day";
    default:
      return "instant";
  }
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function channelKind(
  labels: Readonly<Record<string, MessageKey>>,
  kind: unknown,
  locale: Locale,
): string | undefined {
  if (typeof kind !== "string" || !Object.hasOwn(labels, kind)) {
    return undefined;
  }
  const key = labels[kind];
  return key === undefined ? undefined : translate(locale, key);
}

function withKind(value: string, kind: string | undefined): string {
  return kind === undefined ? value : `${value} (${kind})`;
}

// One entry of a stored list. Phones, emails and domains are stored as rows,
// and a row read through String() prints "[object Object]". Older contact rows
// spell the keys as the Go input did (`Phone`, `PhoneType`), and audit_log
// keeps them as written.
function listItem(item: unknown, locale: Locale): string {
  if (!isPlainObject(item)) {
    return String(item);
  }
  const phone = item.phone ?? item.Phone;
  if (typeof phone === "string") {
    return withKind(
      phone,
      channelKind(PHONE_TYPE_LABEL, item.phone_type ?? item.PhoneType, locale),
    );
  }
  const email = item.email ?? item.Email;
  if (typeof email === "string") {
    return withKind(
      email,
      channelKind(EMAIL_TYPE_LABEL, item.email_type ?? item.EmailType, locale),
    );
  }
  if (typeof item.domain === "string") {
    return item.domain;
  }
  return JSON.stringify(item);
}

// A contact's links by platform, as the addresses they hold. A platform the
// image names with no link was removed, so a map of only those holds none.
function socialLinks(value: string): string | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch {
    return value;
  }
  if (!isPlainObject(parsed)) {
    return value;
  }
  const links = Object.values(parsed).filter(
    (link): link is string => typeof link === "string" && link !== "",
  );
  return links.length === 0 ? null : links.join(", ");
}

// A stored list or link map in words, or `undefined` for a value of neither shape.
function jsonValue(
  field: string,
  value: string,
  locale: Locale,
): string | null | undefined {
  if (field === "social") {
    return socialLinks(value);
  }
  const items = asJsonArray(value);
  if (items === undefined) {
    return undefined;
  }
  return items.length === 0
    ? translate(locale, "history.emptyList")
    : items.map((item) => listItem(item, locale)).join(", ");
}

// Currency/locale/zone/name-resolution for turning a stored history value
// into what it means.
export type HistoryValueCtx = Readonly<{
  // The record's ISO currency, which is what gives a minor-unit column its
  // scale. Absent on a record type that holds no money — the formatter says
  // so rather than printing a bare integer under a currency it was never
  // denominated in.
  currency: string | null | undefined;
  locale: Locale;
  zone: string;
  // Resolves a uuid to the name a reader recognises. A caller that has not
  // wired a lookup yet leaves this unset, and the uuid renders untouched
  // rather than half-explained — a SHORTENED uuid is a value the reader can no
  // longer check against the record it came from.
  nameOf?: (id: string) => string | undefined;
}>;

// The rendered value, or null for a value the record does not hold — the diff
// draws its own "created" and "cleared" wording for that and must keep being
// able to tell the two apart from a value that happens to be empty text.
export function historyValue(
  field: string,
  value: string | null | undefined,
  ctx: HistoryValueCtx,
  // An activity time's precision, from the image the value was read out of.
  precision?: OccurredPrecision,
): string | null {
  if (value === null || value === undefined) {
    return null;
  }
  const label = historyValueLabel(field, value, ctx.locale);
  if (label !== undefined) {
    return label;
  }
  if (isMinorUnitField(field)) {
    const minor = Number(value);
    // A minor-unit column whose value is not an integer is not an amount this
    // function can scale, and inventing a reading for it would be a worse
    // answer than the one the spine recorded.
    if (!Number.isInteger(minor)) {
      return value;
    }
    return formatMoneyOrAbsent(minor, ctx.currency, ctx.locale);
  }
  const asOnRecord = recordWords(field, value, ctx.locale);
  if (asOnRecord !== undefined) {
    return asOnRecord;
  }
  const dated = historyDate(field, value, ctx, precision);
  if (dated !== undefined) {
    return dated;
  }
  const structured = jsonValue(field, value, ctx.locale);
  if (structured !== undefined) {
    return structured;
  }
  // A partner stage is stored by its key, which only the stage list can name.
  if (field === "relationship_stage") {
    return ctx.nameOf?.(value) ?? value;
  }
  if (isUuid(value)) {
    // Left EXACTLY as stored when the resolver cannot name it — a shortened
    // uuid is a value the reader can no longer check against the record.
    return ctx.nameOf?.(value) ?? value;
  }
  if (PATH_LIKE.test(value)) {
    return value.split("/").at(-1) ?? value;
  }
  return value;
}

// A value the record page words through its own formatter, so History agrees.
function recordWords(
  field: string,
  value: string,
  locale: Locale,
): string | undefined {
  if (field === INDUSTRY_FIELD) {
    return industryWords((key) => translate(locale, key), value);
  }
  return field === "size_band" ? sizeBandRange(value, locale) : undefined;
}

// The columns a record update writes as a calendar day: the contract's
// `format: date` fields. historyvalues.test.ts derives them from the contract.
const CALENDAR_DAY_FIELDS: ReadonlySet<string> = new Set([
  "ended_at",
  "expected_close_date",
  "fx_rate_date",
  "started_at",
  "target_end_date",
  "wait_until",
  "work_starts_on",
]);

// An instant or a `format: date` column, dated as the record page dates it;
// undefined for a value that is neither. Text shaped like a day stays text.
function historyDate(
  field: string,
  value: string,
  ctx: HistoryValueCtx,
  precision: OccurredPrecision | undefined,
): string | undefined {
  if (ISO_TIMESTAMP.test(value)) {
    return historyMoment(value, ctx, precision);
  }
  return CALENDAR_DAY_FIELDS.has(field) && isRealCalendarDay(value)
    ? formatDateAbbrev(value, ctx.locale, ctx.zone)
    : undefined;
}

// A timestamp on the record's clock. An activity time with a known precision
// goes through the owner, which draws no clock for a `day` entry.
function historyMoment(
  value: string,
  { locale, zone }: HistoryValueCtx,
  precision: OccurredPrecision | undefined,
): string {
  return precision
    ? formatActivityWhen(value, precision, locale, zone)
    : formatDateTime(value, locale, zone);
}
