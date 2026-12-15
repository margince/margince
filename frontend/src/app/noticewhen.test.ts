import { describe, expect, it } from "vitest";
import { formatDayMonthNearYear, formatWeekdayTime } from "../format/format";
import { formatRelativeTime } from "../format/relativetime";
import { noticeDay, noticeWhen } from "./noticewhen";

const NOW = new Date("2026-09-15T12:00:00Z");
const ZONE = "UTC";

describe("noticeDay", () => {
  it("groups by the reader's calendar, not by 24-hour spans", () => {
    expect(noticeDay("2026-09-15T00:10:00Z", NOW, ZONE)).toBe("today");
    expect(noticeDay("2026-09-14T23:50:00Z", NOW, ZONE)).toBe("yesterday");
    expect(noticeDay("2026-09-13T23:50:00Z", NOW, ZONE)).toBe("earlier");
  });

  it("puts a notice stamped by a clock ahead of this one under today", () => {
    expect(noticeDay("2026-09-16T00:30:00Z", NOW, ZONE)).toBe("today");
  });

  it("reads the day in the reader's zone", () => {
    expect(noticeDay("2026-09-14T23:50:00Z", NOW, "Europe/Berlin")).toBe(
      "today",
    );
  });
});

describe("noticeWhen", () => {
  it("says the offset under a day", () => {
    expect(noticeWhen("2026-09-15T11:00:00Z", NOW, "en", ZONE)).toBe(
      formatRelativeTime("2026-09-15T11:00:00.000Z", "en", NOW),
    );
  });

  it("never says a notice comes in the future", () => {
    expect(noticeWhen("2026-09-15T12:01:00Z", NOW, "en", ZONE)).toBe(
      formatRelativeTime(NOW.toISOString(), "en", NOW),
    );
  });

  it("says the weekday and time inside the week", () => {
    expect(noticeWhen("2026-09-12T08:30:00Z", NOW, "en", ZONE)).toBe(
      formatWeekdayTime("2026-09-12T08:30:00Z", "en", ZONE),
    );
  });

  it("says the date beyond the week", () => {
    expect(noticeWhen("2026-09-01T08:30:00Z", NOW, "en", ZONE)).toBe(
      formatDayMonthNearYear("2026-09-01T08:30:00Z", "en", ZONE, NOW),
    );
  });
});
