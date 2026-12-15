import { describe, expect, it } from "vitest";
import { formatRelativeDays, formatRelativeTime } from "./relativetime";

describe("formatRelativeDays", () => {
  it("says the day word where the language has one and a count elsewhere", () => {
    expect(formatRelativeDays(0, "en")).toBe("today");
    expect(formatRelativeDays(-1, "en")).toBe("yesterday");
    expect(formatRelativeDays(3, "en")).toBe("in 3 days");
  });
});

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
