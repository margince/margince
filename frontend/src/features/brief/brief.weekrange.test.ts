import { describe, expect, it } from "vitest";
import { UTC_ZONE } from "../../format/timezone";
import { weekRangeLabel } from "./brief.weekrange";

// Intl joins a range with non-breaking and thin spaces.
const plain = (text: string) => text.replace(/\s/g, " ");

describe("weekRangeLabel", () => {
  it("spans the seven days from the Monday", () => {
    expect(plain(weekRangeLabel("2026-12-07", "en", UTC_ZONE, "short"))).toBe(
      "7 – 13 Dec",
    );
  });

  it("names the month on both ends when the week crosses one", () => {
    expect(plain(weekRangeLabel("2026-11-30", "en", UTC_ZONE))).toBe(
      "30 November – 6 December",
    );
  });
});
