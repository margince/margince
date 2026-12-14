// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useState } from "react";
import { Button, Field, Radio } from "../../design-system/atoms";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import type { ListChip } from "../../design-system/listsurface";
import { MoneyInput } from "../../design-system/moneyinput";
import { countryOptions } from "../../format/assignedcountries";
import {
  currencyOptions,
  type LeadingCurrencies,
} from "../../format/currencychoices";
import { formatDate, formatMoney } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import {
  BEFORE_TODAY,
  CLOSE_DAY_DIAL,
  encodeRange,
  parseDayRange,
  parseMinorRange,
  THIS_MONTH,
  THIS_QUARTER,
  VALUE_DIAL,
} from "../../lib/dealranges";

// The deal list's commercial dials: when a deal closes, what it is worth, what
// it is priced in, and where its company is. The two ranges are typed rather
// than picked, so each draws its own value step (`ListChip.editor`).

type Pick = (value: string, label: string) => void;

type RangeWords = Readonly<{
  t: Translator;
  locale: Locale;
  /** The zone the record's calendar days are shown in. */
  zone: string;
}>;

/** The words an applied close-day value reads as, or undefined for none. */
export function closeDayName(
  value: string | undefined,
  { t, locale, zone }: RangeWords,
): string | undefined {
  const word = closeDayWords(t).find((each) => each.value === value);
  if (word) return word.label;
  const range = parseDayRange(value);
  if (!range) return undefined;
  const day = (iso: string) => formatDate(iso, locale, zone);
  return boundsName(
    range.from && day(range.from),
    range.to && day(range.to),
    t,
  );
}

/** The words an applied value range reads as, in the base currency. */
export function valueName(
  value: string | undefined,
  currency: string,
  { t, locale }: RangeWords,
): string | undefined {
  const range = parseMinorRange(value);
  if (!range) return undefined;
  const money = (minor: number) => formatMoney(minor, currency, locale);
  return boundsName(
    range.min === undefined ? undefined : money(range.min),
    range.max === undefined ? undefined : money(range.max),
    t,
  );
}

function boundsName(
  low: string | undefined,
  high: string | undefined,
  t: Translator,
): string | undefined {
  if (low && high) return `${low} – ${high}`;
  if (low) return t("deals.rangeFrom", { value: low });
  return high && t("deals.rangeTo", { value: high });
}

// The close days a reader picks by name: each means the same days relative to
// today however long a saved view keeps it.
function closeDayWords(t: Translator) {
  return [
    { value: THIS_MONTH, label: t("reporting.this_month") },
    { value: THIS_QUARTER, label: t("reporting.this_quarter") },
    { value: BEFORE_TODAY, label: t("deals.closeBeforeToday") },
  ];
}

/** The value step's "any" entry, which is also how the dial is cleared. */
function AnyValue({
  group,
  value,
  label,
  onPick,
}: Readonly<{ group: string; value: string; label: string; onPick: Pick }>) {
  return (
    <Radio
      className="lt-mi"
      name={group}
      checked={!value}
      label={label}
      onChange={() => onPick("", label)}
    />
  );
}

function CloseDayEditor({
  value,
  onPick,
  anyLabel,
  words,
}: Readonly<{
  value: string;
  onPick: Pick;
  anyLabel: string;
  words: RangeWords;
}>) {
  const { t } = words;
  const group = useId();
  const typed = parseDayRange(value);
  const [from, setFrom] = useState(isoOrBlank(typed?.from));
  const [to, setTo] = useState(isoOrBlank(typed?.to));
  const draft = encodeRange(from, to);
  return (
    <>
      <AnyValue group={group} value={value} label={anyLabel} onPick={onPick} />
      {closeDayWords(t).map((word) => (
        <Radio
          key={word.value}
          className="lt-mi"
          name={group}
          checked={value === word.value}
          label={word.label}
          onChange={() => onPick(word.value, word.label)}
        />
      ))}
      <div className="lt-frange">
        <Field label={t("reporting.fromDate")}>
          {(field) => (
            <DateInput
              {...field}
              value={from}
              onChange={(event) => setFrom(event.target.value)}
            />
          )}
        </Field>
        <Field label={t("reporting.throughDate")}>
          {(field) => (
            <DateInput
              {...field}
              value={to}
              onChange={(event) => setTo(event.target.value)}
            />
          )}
        </Field>
        <ApplyRange
          draft={draft}
          admitted={parseDayRange(draft) !== undefined}
          name={() => closeDayName(draft, words) ?? draft}
          onPick={onPick}
          t={t}
        />
      </div>
    </>
  );
}

function ValueRangeEditor({
  value,
  currency,
  onPick,
  anyLabel,
  words,
}: Readonly<{
  value: string;
  currency: string;
  onPick: Pick;
  anyLabel: string;
  words: RangeWords;
}>) {
  const { t } = words;
  const group = useId();
  const typed = parseMinorRange(value);
  const [min, setMin] = useState(typed?.min);
  const [max, setMax] = useState(typed?.max);
  // A bound whose text is refused keeps its last amount; Apply waits for it.
  const [minRefused, setMinRefused] = useState(false);
  const [maxRefused, setMaxRefused] = useState(false);
  const draft = encodeRange(
    min === undefined ? "" : String(min),
    max === undefined ? "" : String(max),
  );
  const bound = (
    label: string,
    minor: number | undefined,
    set: (next: number | undefined) => void,
    setRefused: (refused: boolean) => void,
  ) => (
    <MoneyInput
      aria-label={label}
      valueMinor={minor ?? 0}
      currency={currency}
      blankWhenZero={minor === undefined}
      onChangeMinor={(next) => set(Number.isNaN(next) ? undefined : next)}
      onClear={() => set(undefined)}
      onRefusedChange={setRefused}
    />
  );
  return (
    <>
      <AnyValue group={group} value={value} label={anyLabel} onPick={onPick} />
      <div className="lt-frange">
        {bound(
          t("deals.valueAtLeast", { currency }),
          min,
          setMin,
          setMinRefused,
        )}
        {bound(
          t("deals.valueAtMost", { currency }),
          max,
          setMax,
          setMaxRefused,
        )}
        <ApplyRange
          draft={draft}
          admitted={
            parseMinorRange(draft) !== undefined && !minRefused && !maxRefused
          }
          name={() => valueName(draft, currency, words) ?? draft}
          onPick={onPick}
          t={t}
        />
      </div>
    </>
  );
}

// Refused, with the reason under it, while the two ends say nothing or run
// backwards: the server refuses a backwards range, and nothing says nothing.
function ApplyRange({
  draft,
  admitted,
  name,
  onPick,
  t,
}: Readonly<{
  draft: string;
  admitted: boolean;
  name: () => string;
  onPick: Pick;
  t: Translator;
}>) {
  const reason = draft ? "deals.rangeBackwards" : "deals.rangeEmpty";
  return (
    <Button
      variant="primary"
      reason={admitted ? undefined : t(reason)}
      onClick={() => onPick(draft, name())}
    >
      {t("deals.rangeApply")}
    </Button>
  );
}

/** The commercial dials as filter chips, less those `withheldRangeDials` names. */
export function dealRangeChips({
  words,
  filters,
  baseCurrency,
  withheld,
  leading,
}: Readonly<{
  words: RangeWords;
  filters: Readonly<Record<string, string>>;
  baseCurrency: string | undefined;
  withheld: ReadonlySet<string>;
  leading: LeadingCurrencies;
}>): ListChip[] {
  const { t, locale } = words;
  const closeAny = t("deals.filterCloseDateAll");
  const chips: ListChip[] = [
    {
      key: CLOSE_DAY_DIAL,
      label: t("deals.filterCloseDate"),
      allLabel: closeAny,
      options: [],
      editor: (value, pick) => (
        <CloseDayEditor
          value={value}
          onPick={pick}
          anyLabel={closeAny}
          words={words}
        />
      ),
      appliedName: closeDayName(filters[CLOSE_DAY_DIAL], words),
    },
  ];
  if (baseCurrency && !withheld.has(VALUE_DIAL)) {
    const valueAny = t("deals.filterValueAll");
    chips.push({
      key: VALUE_DIAL,
      label: t("deals.filterValue"),
      allLabel: valueAny,
      options: [],
      editor: (value, pick) => (
        <ValueRangeEditor
          value={value}
          currency={baseCurrency}
          onPick={pick}
          anyLabel={valueAny}
          words={words}
        />
      ),
      appliedName: valueName(filters[VALUE_DIAL], baseCurrency, words),
    });
  }
  if (!withheld.has("currency")) {
    chips.push({
      key: "currency",
      label: t("create.currency"),
      allLabel: t("deals.filterCurrencyAll"),
      options: currencyOptions(leading),
      filterable: true,
    });
  }
  if (!withheld.has("country")) {
    chips.push({
      key: "country",
      label: t("deals.filterCountry"),
      allLabel: t("deals.filterCountryAll"),
      options: countryOptions(locale),
      filterable: true,
    });
  }
  return chips;
}
