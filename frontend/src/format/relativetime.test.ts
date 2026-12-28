import { describe, expect, it } from "vitest";
import {
  formatAgeAgo,
  formatAgeAhead,
  formatRelativeTime,
} from "./relativetime";

describe("formatRelativeTime", () => {
  const now = new Date("2026-10-05T12:00:00Z");

  it("reads the past and the future in the largest whole unit", () => {
    expect(formatRelativeTime("2026-10-02T12:00:00Z", "en", now)).toBe(
      "3 days ago",
    );
    expect(formatRelativeTime("2026-10-05T09:00:00Z", "en", now)).toBe(
      "3 hours ago",
    );
    expect(formatRelativeTime("2026-10-05T12:15:00Z", "en", now)).toBe(
      "in 15 minutes",
    );
  });

  it("uses vừa xong for the last minute in Vietnamese", () => {
    expect(formatRelativeTime("2026-10-05T11:59:00.001Z", "vi", now)).toBe(
      "vừa xong",
    );
    expect(formatRelativeTime("2026-10-05T11:59:00Z", "vi", now)).toBe(
      "1 phút trước",
    );
  });

  it("reads under a minute as this minute", () => {
    expect(formatRelativeTime("2026-10-05T11:59:40Z", "en", now)).toBe(
      "this minute",
    );
  });

  it("follows the reader's language", () => {
    expect(formatRelativeTime("2026-10-05T09:00:00Z", "de", now)).toBe(
      "vor 3 Stunden",
    );
  });
});

describe("formatAgeAgo and formatAgeAhead", () => {
  it("count an age in its own unit, before or after now", () => {
    expect(formatAgeAgo({ unit: "day", count: 3 }, "en")).toBe("3 days ago");
    expect(formatAgeAgo({ unit: "hour", count: 1 }, "en")).toBe("1 hour ago");
    expect(formatAgeAhead({ unit: "hour", count: 3 }, "en")).toBe("in 3 hours");
  });

  it("keep a number where a language has a word for the day", () => {
    expect(formatAgeAgo({ unit: "day", count: 1 }, "vi")).toBe("1 ngày trước");
    expect(formatAgeAhead({ unit: "day", count: 1 }, "en")).toBe("in 1 day");
  });

  it("decline the unit the way the reader's language does", () => {
    expect(formatAgeAgo({ unit: "day", count: 3 }, "de")).toBe("vor 3 Tagen");
    expect(formatAgeAhead({ unit: "day", count: 2 }, "de")).toBe("in 2 Tagen");
  });
});
