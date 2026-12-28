import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  ageParts,
  formatAgeParts,
  formatAnalyticsPercent,
  formatAnalyticsPercentPoints,
  formatBytes,
  formatDate,
  formatDateAbbrev,
  formatDateAbbrevRange,
  formatDateTime,
  formatDateTimeAbbrev,
  formatDayLong,
  formatDayMonth,
  formatDayMonthNearYear,
  formatDayRange,
  formatDuration,
  formatHourOfDay,
  formatHours,
  formatMoney,
  formatMoneyCompact,
  formatMoneyOrAbsent,
  formatMoneyWhole,
  formatNumber,
  formatPercent,
  formatSignedMoney,
  formatTimeOfDay,
  formatUsdPerMTok,
  formatWallHour,
  identifierNumber,
  isRenderableZone,
  MONEY_ABSENT,
  ordinalNumber,
} from "./format";
import { formatMonthAbbrev } from "./format.dates";
import { formatDayFull, formatTimeRange } from "./meetingtime";
import { type DateFormat, setDateTimePreferences } from "./preferences";

// B-EP09.17/18/19 acceptance: locale changes the RENDERING of the same stored
// value and never the value; de-DE renders decimal-comma / dot-thousands;
// zones are IANA-only; durations are absolute; FX display never computes.

describe("money formatting (B-EP09.17)", () => {
  it("renders the same stored minor units differently per locale, value unchanged", () => {
    const stored = 123_456; // minor units, exactly as the API returns them
    const de = formatMoney(stored, "EUR", "de");
    const en = formatMoney(stored, "EUR", "en");
    expect(de).toBe("1.234,56\u00a0€");
    expect(en).toBe("€1,234.56");
    // formatting is a pure read: re-rendering the same stored value is stable,
    // and the two locales render the one value differently.
    expect(formatMoney(stored, "EUR", "de")).toBe(de);
    expect(de).not.toBe(en);
  });

  it("respects the currency's minor-unit scale", () => {
    // JPY has zero minor digits — 1234 minor units is ¥1,234, not ¥12.34
    expect(formatMoney(1234, "JPY", "en")).toContain("1,234");
  });

  // The SIGNED money formatter takes the same minor-unit scale. It is a second
  // function doing the conversion, so a regression here is invisible to every
  // formatMoney case above — and a yen delta rendered with two decimals is
  // wrong by a factor of a hundred.
  it("respects the currency's minor-unit scale for a change too", () => {
    // EXACT strings, not `toContain`. The amount is converted by
    // `toMajorUnits`, which reads the currency itself, so a wrong digit count
    // does not move the figure — it appends decimals a currency with no
    // subunit does not have. "+¥1,234.00" contains "1,234" and is still wrong,
    // which is how a looser assertion passed over exactly this defect.
    expect(formatSignedMoney(1234, "JPY", "en")).toBe("+JP¥1,234");
    expect(formatSignedMoney(1_284_000, "VND", "vi")).toBe("+1.284.000\u00a0₫");
  });

  // The sign always shows: a bare figure beside last week's leaves the reader
  // to work out which way it moved, and half of them will guess.
  it("always draws the direction a money change moved", () => {
    expect(formatSignedMoney(250000, "EUR", "en")).toContain("+");
    expect(formatSignedMoney(-250000, "EUR", "en")).toMatch(/[-−]/);
  });

  // A week that matched the one before is a real answer. "+0" dresses it as
  // growth, which is a small lie repeated weekly.
  it("marks an exactly level change with ± rather than +", () => {
    const level = formatSignedMoney(0, "EUR", "en");
    expect(level).toContain("±");
    expect(level).not.toContain("+");
  });

  // VND is a zero-decimal currency: formatMoney divides by
  // 10 ** maximumFractionDigits, which resolves to 1 here. Nothing pinned this,
  // and a regression would inflate every Vietnamese money figure 100×.
  it("renders a zero-decimal currency without shifting the decimal point", () => {
    expect(formatMoney(1_284_000, "VND", "vi")).toBe("1.284.000\u00a0₫");
  });

  it("still scales two-decimal currencies under vi", () => {
    expect(formatMoney(128_400, "EUR", "vi")).toBe("1.284,00\u00a0€");
  });
});

// The KPI-slot formatter had no test of its own, and that is how it came to
// render every round figure with a digit it had nothing to put in.
// `maximumFractionDigits: 1` with no minimum leaves the minimum to Intl, whose
// default under `style: "currency"` is the currency's own digit count, and
// ECMA-402 only clamps that DOWN to the maximum — `min(2, 1)` is 1. So "at most
// one digit" resolved to EXACTLY one, and €420,000 drew "€420.0k".
//
// Deterministic, not environmental: the clamp is specified, so every reader saw
// the same wrong figure rather than some seeing it. That is what made the
// screen test above it fail identically on an idle machine and a loaded one.
//
// EXACT strings, because the assertion shape is what let it run unnoticed:
// `toContain("420")` is satisfied by "€420k", by "€420.0k" AND by the
// uncompacted "€420,000.00", so it could not tell the three apart.
//
// The one thing NOT pinned is the suffix's letter case: ICU 76 renders the
// thousands marker "k", ICU 77 "K", and which a reader sees is the ICU build's
// call, not this module's. So the compact figure is folded to lower case before
// comparison — the digit, the decimal and the symbol stay exact, which is what
// tells the three figures apart; only the case floats.
describe("a money figure abbreviated for a KPI slot", () => {
  it("drops a decimal a round figure does not need", () => {
    expect(formatMoneyCompact(42_000_000, "EUR", "en").toLowerCase()).toBe(
      "€420k",
    );
  });

  // The maximum earns its keep here: rounded to whole thousands these two
  // figures are the same number on the page.
  it("keeps the decimal that tells two figures apart", () => {
    expect(formatMoneyCompact(18_640_000, "EUR", "en").toLowerCase()).toBe(
      "€186.4k",
    );
    expect(formatMoneyCompact(18_690_000, "EUR", "en").toLowerCase()).toBe(
      "€186.9k",
    );
  });

  // One decimal of a million is a step of €100k, so €1,062,548 and €1,094,000
  // both read "€1m" with it. Millions keep three significant digits.
  it("keeps three significant digits on a million", () => {
    expect(formatMoneyCompact(106_254_800, "EUR", "en").toLowerCase()).toBe(
      "€1.06m",
    );
    expect(formatMoneyCompact(109_400_000, "EUR", "en").toLowerCase()).toBe(
      "€1.09m",
    );
  });

  // Below the threshold the long form is no wider and carries every digit, so
  // abbreviating buys nothing — and the currency's own decimals go with it,
  // because "€8,332.00" is what the slot has no room for.
  it("stays exact under ten thousand", () => {
    expect(formatMoneyCompact(833_200, "EUR", "en")).toBe("€8,332");
  });

  // Rounded to whole units, a one-cent deal reads "€0", the same as a deal
  // with no value, and the table beside it says €0.01.
  it("keeps the cents a figure under ten thousand carries", () => {
    expect(formatMoneyCompact(1, "EUR", "en")).toBe("€0.01");
    expect(formatMoneyCompact(99_950, "EUR", "en")).toBe("€999.50");
    expect(formatMoneyCompact(123_456, "EUR", "en")).toBe("€1,234.56");
  });

  // Rounded half-up, CHF 999,999.99 reads as a million. An abbreviation may
  // drop digits, but never states more than the record holds.
  it("never rounds an abbreviated figure up past the record", () => {
    const plain = (s: string) => s.replace(/\s/g, " ").toLowerCase();
    expect(plain(formatMoneyCompact(99_999_999, "CHF", "en"))).toBe(
      "chf 999.9k",
    );
    expect(plain(formatMoneyCompact(-99_999_999, "CHF", "en"))).toBe(
      "-chf 999.9k",
    );
    expect(formatMoneyCompact(99_999_999, "CHF", "de")).not.toMatch(/Mio/);
  });

  // The scale is the SERVER's ISO table, not Intl's CLDR one. VND carries no
  // minor unit, so 420,000 minor units is ₫420k; dividing by Intl's count
  // instead would draw ₫4.2k, a figure the record does not hold.
  it("abbreviates on the stored scale, not Intl's own count", () => {
    expect(formatMoneyCompact(420_000, "VND", "en").toLowerCase()).toBe(
      "₫420k",
    );
  });
});

describe("localized compact currency units", () => {
  it.each([
    [3_000_000, "30K\u00a0€"],
    [120_000_000, "1,2 triệu\u00a0€"],
    [120_000_000_000, "1,2 tỷ\u00a0€"],
    [-120_000_000, "-1,2 triệu\u00a0€"],
    [99_999_999, "999,9K\u00a0€"],
  ])("renders Vietnamese business units for %s", (minor, expected) => {
    expect(formatMoneyCompact(minor, "EUR", "vi")).toBe(expected);
  });
  // German compact notation has no form for thousands, so Intl alone keeps
  // the whole figure and cuts its cents to one digit: "12.345,6 $".
  it.each([
    [1_234_567, "USD", "12,3\u00a0Tsd.\u00a0$"],
    [5_045_650, "EUR", "50,4\u00a0Tsd.\u00a0€"],
    [99_999_999, "USD", "999,9\u00a0Tsd.\u00a0$"],
    [-5_045_650, "EUR", "-50,4\u00a0Tsd.\u00a0€"],
  ])("abbreviates German thousands for %s %s", (minor, currency, expected) => {
    expect(formatMoneyCompact(minor, currency, "de")).toBe(expected);
  });
  it("keeps the English and German locale conventions", () => {
    expect(formatMoneyCompact(120_000_000, "EUR", "en").toLowerCase()).toBe(
      "€1.2m",
    );
    expect(formatMoneyCompact(120_000_000, "EUR", "de")).toMatch(
      /^1,2\sMio\.\s€$/,
    );
    expect(formatMoneyCompact(1_200_000_000, "VND", "vi")).toBe(
      "1,2 tỷ\u00a0₫",
    );
  });
});

// Both halves of a money value are required, and neither absence has a safe
// default: an invented currency is indistinguishable from a real one, and an
// invented zero is a figure the server never sent.
describe("money with a half missing (data-semantics §1)", () => {
  it("renders a dash when the currency is absent, never a guessed one", () => {
    expect(formatMoneyOrAbsent(123_456, null, "en")).toBe(MONEY_ABSENT);
    expect(formatMoneyOrAbsent(123_456, undefined, "en")).toBe(MONEY_ABSENT);
    // The empty string is the shape that reached Intl and threw mid-render.
    expect(formatMoneyOrAbsent(123_456, "", "en")).toBe(MONEY_ABSENT);
  });

  it("renders a dash when the amount is absent, never a zero", () => {
    expect(formatMoneyOrAbsent(null, "EUR", "en")).toBe(MONEY_ABSENT);
    expect(formatMoneyOrAbsent(undefined, "EUR", "en")).toBe(MONEY_ABSENT);
    expect(formatMoneyOrAbsent(null, "EUR", "en")).not.toContain("0");
  });

  // A real zero is a figure the server DID send, and it is not the same claim
  // as an absent one.
  it("renders a stored zero as money", () => {
    expect(formatMoneyOrAbsent(0, "EUR", "en")).toBe("€0.00");
  });

  it("formats exactly as formatMoney once both halves are present", () => {
    expect(formatMoneyOrAbsent(123_456, "EUR", "de")).toBe(
      formatMoney(123_456, "EUR", "de"),
    );
  });
});

describe("date/time formatting (B-EP09.17/19)", () => {
  const instant = "2026-06-04T21:30:00Z";

  it("renders de-DE as dd.mm.yyyy", () => {
    expect(formatDate(instant, "de", "Europe/Berlin")).toBe("04.06.2026");
  });

  it("renders the same UTC instant with the correct zone per purpose", () => {
    // 21:30Z on 4 June is already 5 June in Auckland: the personal-deadline
    // zone and the workspace-reporting zone disagree on the calendar day.
    const userZone = formatDate(instant, "de", "Pacific/Auckland");
    const workspaceZone = formatDate(instant, "de", "Europe/Berlin");
    expect(userZone).toBe("05.06.2026");
    expect(workspaceZone).toBe("04.06.2026");
  });

  it("formats vi dates day-first", () => {
    expect(formatDate("2026-06-24T10:00:00Z", "vi", "Asia/Ho_Chi_Minh")).toBe(
      "24/06/2026",
    );
  });

  it("rejects fixed-offset zones — IANA names only (AC-DS-TZ4)", () => {
    expect(() => formatDate(instant, "de", "+01:00")).toThrow(/IANA/);
    expect(() => formatDateTime(instant, "de", "Etc/GMT-1")).toThrow(/IANA/);
    expect(() => formatDate(instant, "de", "GMT+1")).toThrow(/IANA/);
  });

  it("renders a day and month without a year, in the reader's own locale", () => {
    // Four screens carried a private copy of this rendering, every one of them
    // passing `undefined` — so the same contact record printed its dates in the
    // browser's guessed locale on four surfaces. The locale is the whole point
    // of the assertion: de and en put the day and the month in different
    // orders, and a copy that took no locale would produce one of them for
    // every reader.
    expect(formatDayMonth(instant, "de", "Europe/Berlin")).toBe("4. Juni");
    expect(formatDayMonth(instant, "en", "Europe/Berlin")).toBe("4 Jun");
    // And it is genuinely the year-less sibling of formatDateAbbrev.
    expect(formatDayMonth(instant, "en", "Europe/Berlin")).not.toMatch(/2026/);
  });

  it("adds the year to a day-month only when it is not the year of now", () => {
    const now = new Date("2026-06-10T12:00:00Z");
    const near = (day: string) =>
      formatDayMonthNearYear(day, "en", "Europe/Berlin", now);
    expect(near("2026-11-03")).toBe("3 Nov");
    expect(near("2027-03-04")).toBe("4 Mar 2027");
    expect(near("2025-12-30")).toBe("30 Dec 2025");
  });

  it("reads the year of now in the zone, not in UTC", () => {
    // 23:30Z on 31 Dec is 2027 in Auckland; 03:00Z on 1 Jan is 2026 in New York.
    const ahead = new Date("2026-12-31T23:30:00Z");
    expect(
      formatDayMonthNearYear("2027-01-01", "en", "Pacific/Auckland", ahead),
    ).toBe("1 Jan");
    const behind = new Date("2027-01-01T03:00:00Z");
    expect(
      formatDayMonthNearYear("2026-12-31", "en", "America/New_York", behind),
    ).toBe("31 Dec");
  });

  it("writes the full date under a fixed date format, even in the year of now", () => {
    const now = new Date("2026-06-10T12:00:00Z");
    const written = (dateFormat: DateFormat) => {
      setDateTimePreferences({ dateFormat, timeFormat: "locale" });
      try {
        return formatDayMonthNearYear("2026-11-03", "en", "Europe/Berlin", now);
      } finally {
        setDateTimePreferences({ dateFormat: "locale", timeFormat: "locale" });
      }
    };
    expect(written("dmy")).toBe("03.11.2026");
    expect(written("mdy")).toBe("11/03/2026");
    expect(written("ymd")).toBe("2026-11-03");
  });

  it("writes a date known only to its month as the month and year", () => {
    expect(formatMonthAbbrev("2021-03-01", "en")).toBe("Mar 2021");
    expect(formatMonthAbbrev("2021-03-01T00:00:00Z", "de")).toBe("März 2021");
    // The first of the month at UTC midnight stays in that month everywhere.
    expect(formatMonthAbbrev("2021-01-01", "en")).toBe("Jan 2021");
  });

  it("writes a month in a fixed date format's order, without the day", () => {
    const written = (dateFormat: DateFormat) => {
      setDateTimePreferences({ dateFormat, timeFormat: "locale" });
      try {
        return formatMonthAbbrev("2021-03-01", "en");
      } finally {
        setDateTimePreferences({ dateFormat: "locale", timeFormat: "locale" });
      }
    };
    expect(written("dmy")).toBe("03.2021");
    expect(written("mdy")).toBe("03/2021");
    expect(written("ymd")).toBe("2021-03");
  });

  it("writes a day and month in a fixed date format's order, without the year", () => {
    const written = (dateFormat: DateFormat) => {
      setDateTimePreferences({ dateFormat, timeFormat: "locale" });
      try {
        return formatDayMonth("2026-10-23", "vi", "Asia/Ho_Chi_Minh");
      } finally {
        setDateTimePreferences({ dateFormat: "locale", timeFormat: "locale" });
      }
    };
    // Beside "23.10.2026" elsewhere on the page, "23 thg 10" read as another
    // date style.
    expect(written("dmy")).toBe("23.10");
    expect(written("mdy")).toBe("10/23");
    expect(written("ymd")).toBe("10-23");
    expect(written("locale")).toBe("23 thg 10");
  });

  it("carries the zone into a day-month rendering too", () => {
    // 21:30Z on 4 June is already 5 June in Auckland. A day-month rendering
    // that dropped the zone would name the wrong day for half the world while
    // looking correct to whoever wrote it.
    expect(formatDayMonth(instant, "en", "Pacific/Auckland")).toBe("5 Jun");
  });

  it("renders a time of day in the zone it is given", () => {
    expect(formatTimeOfDay(instant, "en", "Europe/Berlin")).toBe("23:30");
    expect(formatTimeOfDay(instant, "en", "Pacific/Auckland")).toBe("09:30");
  });

  it("renders the hour alone, without a locale's word for o'clock", () => {
    expect(formatHourOfDay(instant, "de", "Pacific/Auckland")).toBe("09");
    expect(formatHourOfDay(instant, "vi", "Pacific/Auckland")).toBe("09");
  });

  it("marks a wall-clock hour with no instant, so 24 reads as midnight", () => {
    expect([2, 8, 18, 24].map((hour) => formatWallHour(hour, "en"))).toEqual([
      "02",
      "08",
      "18",
      "00",
    ]);
  });

  it("refuses a fixed offset from the day-month and time renderings as well", () => {
    // The rule is the module's, not one function's: a renderer added without
    // the assertion would accept an offset that freezes the DST rules of the
    // day it was picked.
    expect(() => formatDayMonth(instant, "de", "+01:00")).toThrow(/IANA/);
    expect(() => formatTimeOfDay(instant, "de", "Etc/GMT-1")).toThrow(/IANA/);
  });

  it("answers whether a zone renders, without throwing, and agrees with the formatters", () => {
    // A page rendering a LIST cannot let one row's zone take the page down, so
    // it asks first. Asked any other way the two answers come apart: probing
    // Intl alone learns only that the name RESOLVES, which every one of these
    // fixed offsets does — and a caller that trusted that probe then threw
    // inside the formatter one line later.
    for (const rejected of ["+01:00", "Etc/GMT-1", "Etc/GMT+5", "GMT"]) {
      expect(isRenderableZone(rejected)).toBe(false);
      // The half that makes the predicate worth having: Intl itself accepts
      // every one of these, so a probe built on Intl would have said yes.
      expect(() =>
        new Intl.DateTimeFormat("en-US", { timeZone: rejected }).format(),
      ).not.toThrow();
      expect(() => formatDateTime(instant, "en", rejected)).toThrow(/IANA/);
    }
    for (const accepted of ["Europe/Berlin", "Pacific/Auckland", "UTC"]) {
      expect(isRenderableZone(accepted)).toBe(true);
      expect(() => formatDateTime(instant, "en", accepted)).not.toThrow();
    }
    // A name no runtime knows is refused too, and still without throwing.
    expect(isRenderableZone("Not/AZone")).toBe(false);
  });

  it("renders idle spans as absolute durations, not calendar diffs", () => {
    expect(formatDuration(62 * 86_400_000, "en")).toMatch(/62/);
    expect(formatDuration(5 * 3_600_000, "en")).toMatch(/5/);
  });
});

describe("FX display discipline (B-EP09.18)", () => {
  const source = readFileSync(
    join(dirname(fileURLToPath(import.meta.url)), "format.ts"),
    "utf8",
  );

  it("never issues a live FX call at render time", () => {
    expect(source).not.toMatch(/fetch\s*\(|XMLHttpRequest|axios/);
  });
});

// The ten codes where CLDR and ISO 4217 disagree are the ones that prove
// display and storage share a scale. A stored IQD 1234 is 1.234 dinars to the
// server, and Intl's own count would have rendered it as 1,234.
describe("display scales by the same table the server stores with", () => {
  it.each([
    ["IQD", 1234, "1.234"],
    ["MGA", 1234, "12.34"],
    ["IRR", 1234, "12.34"],
    ["VND", 18_000_000, "18,000,000"],
    ["EUR", 12_345, "123.45"],
  ])("%s %i renders the figure %s", (currency, minor, figure) => {
    // Only the digits are asserted: symbol placement and grouping are Intl's
    // to decide and are not what this pins.
    const rendered = formatMoney(minor, currency, "en").replace(/[^\d.,]/g, "");
    expect(rendered).toBe(figure);
  });
});

describe("a number that names or places is not a magnitude", () => {
  // The pair exists so a call site can SAY which of the two it meant, and the
  // claim is that they part company exactly where grouping starts. Four digits
  // is where de-DE first groups, so it is the only width that can show it.
  it("groups a magnitude in the reader's own notation", () => {
    expect(formatNumber(1234, "de")).toBe("1.234");
    expect(formatNumber(1234, "en")).toBe("1,234");
  });

  it("leaves a name and a position ungrouped, in every locale", () => {
    expect(identifierNumber(1234)).toBe("1234");
    expect(ordinalNumber(1234)).toBe("1234");
  });

  // Not a tautology about `String`: it is the claim that makes the ruling worth
  // spelling as a call. Revision 1234 rendered through the formatter beside it
  // reads as a quantity of revisions, and "1.204" is a different revision from
  // "1204" to anybody typing it into a search box.
  it("parts company with the formatter at four digits", () => {
    expect(identifierNumber(1234)).not.toBe(formatNumber(1234, "de"));
    expect(identifierNumber(1234)).not.toBe(formatNumber(1234, "en"));
    // And agrees with it below that width, which is why three of these sites
    // looked correct for as long as the demo data stayed small.
    expect(identifierNumber(999)).toBe(formatNumber(999, "de"));
  });
});

describe("formatUsdPerMTok", () => {
  // The sheet's own unit: USD per million tokens, as a decimal string. Always
  // USD — the contract says so, and the µUSD integers behind it carry no
  // currency of their own.
  it("reads the sheet's decimal string as USD", () => {
    // `US$`, not `$`: unconfigured English here is en-GB (A100), where the
    // dollar sign alone would not say WHOSE dollar.
    expect(formatUsdPerMTok("3", "en")).toBe("US$3.00");
    expect(formatUsdPerMTok("15", "en")).toBe("US$15.00");
  });

  it("renders the figure in the reader's conventions", () => {
    expect(formatUsdPerMTok("1234.5", "de")).toBe("1.234,50\u00a0$");
  });

  // The trap this exists to avoid: a real price shown as $0.00 reads as free,
  // and free is a claim this product is careful never to make by accident.
  it("never rounds a real price down to nothing", () => {
    expect(formatUsdPerMTok("0.01", "en")).toBe("US$0.01");
    expect(formatUsdPerMTok("0.005", "en")).toBe("US$0.005");
    expect(formatUsdPerMTok("0.0001", "en")).toBe("US$0.0001");
  });

  // A local model really does cost nothing, and saying so is the point of its
  // explicit zero row — an honest 0, never "no data".
  it("says zero for a price that is genuinely zero", () => {
    expect(formatUsdPerMTok("0", "en")).toBe("US$0.00");
  });
});

describe("when a booked meeting happens", () => {
  const start = "2026-10-05T07:30:00Z";
  const end = "2026-10-05T08:00:00Z";

  it("names a meeting's day in full, in the reader's locale", () => {
    expect(formatDayFull(start, "en", "Europe/Berlin")).toBe(
      "Monday, 5 October 2026",
    );
    expect(formatDayFull(start, "de", "Europe/Berlin")).toBe(
      "Montag, 5. Oktober 2026",
    );
  });

  it("names the day the zone is in, not the one UTC is in", () => {
    // 21:30Z on 4 June is already Friday 5 June in Auckland.
    expect(
      formatDayFull("2026-06-04T21:30:00Z", "en", "Pacific/Auckland"),
    ).toBe("Friday, 5 June 2026");
  });

  it("writes a meeting's two times as one span", () => {
    expect(formatTimeRange(start, end, "en", "Europe/Berlin")).toBe(
      "09:30–10:00",
    );
  });

  it("refuses a fixed offset, as every renderer in the module does", () => {
    expect(() => formatDayFull(start, "en", "+01:00")).toThrow(/IANA/);
    expect(() => formatTimeRange(start, end, "en", "Etc/GMT-1")).toThrow(
      /IANA/,
    );
  });
});

describe("a stored file's size", () => {
  it("inflects the byte unit with its count", () => {
    expect(formatBytes(1, "en")).toBe("1 byte");
    expect(formatBytes(98, "en")).toBe("98 bytes");
    expect(formatBytes(98, "de")).toBe("98 Byte");
    expect(formatBytes(98, "vi")).toBe("98 byte");
  });

  it("steps to kilobytes at a thousand, not before", () => {
    expect(formatBytes(999, "en")).toBe("999 bytes");
    expect(formatBytes(1000, "en")).toBe("1 kB");
    expect(formatBytes(21_400, "de")).toBe("21,4 kB");
  });
});

describe("formatDayRange", () => {
  // One span in each locale's own words, the shared month named once where
  // the locale does that.
  it("names a week as one span of days", () => {
    expect(
      formatDayRange("2026-06-29", "2026-07-05", "de", "Europe/Berlin"),
    ).toMatch(/^29\. Juni\s*–\s*5\. Juli$/);
    expect(
      formatDayRange("2026-06-29", "2026-07-05", "en", "Europe/Berlin"),
    ).toMatch(/29 June\s*[–-]\s*5 July/);
  });
});

describe("formatDateAbbrevRange", () => {
  it("names the month and year the two ends share once", () => {
    expect(
      formatDateAbbrevRange(
        "2026-11-01T00:00:00Z",
        "2026-11-06T12:00:00Z",
        "en",
        "Europe/Berlin",
      ),
    ).toMatch(/^1\s*[–-]\s*6 Nov 2026$/);
    expect(
      formatDateAbbrevRange(
        "2026-10-01T00:00:00Z",
        "2026-12-31T12:00:00Z",
        "en",
        "Europe/Berlin",
      ),
    ).toMatch(/^1 Oct\s*[–-]\s*31 Dec 2026$/);
  });
});

describe("formatDateTimeAbbrev", () => {
  it("writes the short month with the time after it, in the reader's zone", () => {
    const at = "2026-11-16T12:49:00Z";
    expect(formatDateTimeAbbrev(at, "en", "Europe/Berlin")).toBe(
      "16 Nov 2026, 13:49",
    );
    expect(formatDateTimeAbbrev(at, "de", "Europe/Berlin")).toBe(
      "16. Nov. 2026, 13:49",
    );
    expect(formatDateTimeAbbrev(at, "en", "Europe/Berlin")).toContain(
      formatDateAbbrev(at, "en", "Europe/Berlin"),
    );
  });
});

describe("formatMoneyWhole", () => {
  it("drops the cents of a whole amount and keeps them otherwise", () => {
    expect(formatMoneyWhole(4_800_000, "EUR", "en")).toBe("€48,000");
    expect(formatMoneyWhole(4_800_050, "EUR", "en")).toBe("€48,000.50");
  });
});

describe("formatHours", () => {
  it("keeps one decimal in the reader's notation and unit word", () => {
    expect(formatHours(3.5, "en")).toMatch(/^3\.5\s*hr/);
    expect(formatHours(3.5, "de")).toMatch(/^3,5\s*Std\./);
    expect(formatHours(3.5, "vi")).toMatch(/^3,5\s*(giờ|tiếng)$/);
  });

  it("rounds a long fraction to one decimal and drops a whole one", () => {
    expect(formatHours(2.04, "en")).toMatch(/^2\s*hr/);
    expect(formatHours(12.26, "en")).toMatch(/^12\.3\s*hr/);
  });
});

// German sets a no-break space before the sign, English none. A sign glued by
// hand is wrong in one of them.
describe("a percent in the reader's locale", () => {
  it.each([
    ["de", "40\u00a0%"],
    ["en", "40%"],
    ["vi", "40%"],
  ] as const)("writes the sign as %s does", (locale, written) => {
    expect(formatPercent(0.4, locale)).toBe(written);
    expect(formatAnalyticsPercent(0.4, locale)).toBe(written);
    expect(formatAnalyticsPercentPoints(40, locale)).toBe(written);
  });

  it("keeps a rate's decimals when asked for them", () => {
    expect(formatPercent(7.7 / 100, "de", 2)).toBe("7,7\u00a0%");
    expect(formatPercent(7.7 / 100, "en", 2)).toBe("7.7%");
    expect(formatPercent(0.077, "en")).toBe("8%");
  });

  it("keeps the analytics marks for a rounded or tiny figure", () => {
    expect(formatAnalyticsPercentPoints(12.4, "de")).toBe("≈12\u00a0%");
    expect(formatAnalyticsPercentPoints(0.2, "en")).toBe("<1%");
  });
});

describe("formatAgeParts", () => {
  it("spells each unit out in the reader's own words", () => {
    expect(formatAgeParts({ unit: "day", count: 3 }, "en")).toBe("3 days");
    expect(formatAgeParts({ unit: "hour", count: 1 }, "en")).toBe("1 hour");
    expect(formatAgeParts({ unit: "minute", count: 20 }, "en")).toBe(
      "20 minutes",
    );
    expect(formatAgeParts({ unit: "day", count: 250 }, "de")).toBe("250 Tage");
  });

  it("counts an earlier date in days and today in hours", () => {
    const now = Date.parse("2026-11-25T10:30:00Z");
    expect(ageParts("2026-11-22T23:00:00Z", now, "UTC")).toEqual({
      unit: "day",
      count: 3,
    });
    expect(ageParts("2026-11-25T01:00:00Z", now, "UTC")).toEqual({
      unit: "hour",
      count: 9,
    });
  });
});

describe("formatDayLong", () => {
  it("shortens only the weekday where the line is narrow", () => {
    const day = "2026-09-24T09:00:00Z";
    expect(formatDayLong(day, "de", "Europe/Berlin")).toBe(
      "Donnerstag, 24. September",
    );
    expect(formatDayLong(day, "de", "Europe/Berlin", "short")).toBe(
      "Do., 24. September",
    );
  });
});
