import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { translate } from "../../i18n";
import {
  emptyReason,
  narrativeFields,
  repeatsDescription,
} from "./companyprofiletab";

type ProfileField = components["schemas"]["CompanyProfileField"];

const t: Parameters<typeof narrativeFields>[2] = (key, params) =>
  translate("en", key, params);

const row = (field: ProfileField["field"], value: string): ProfileField => ({
  id: `pf-${field}`,
  field,
  value,
  source: "site_read",
  captured_by: "agent:site-read",
  updated_at: "2026-06-01T08:00:00Z",
  version: 1,
});

describe("narrativeFields", () => {
  it("offers every field once, with the stored row it would write", () => {
    const offer = row("offer_summary", " Bearings sold online. ");
    const fields = narrativeFields(
      { description: "A family firm." },
      [offer],
      t,
    );
    expect(fields).toHaveLength(12);
    expect(new Set(fields.map((field) => field.key)).size).toBe(12);
    expect(fields.find((field) => field.key === "offer_summary")).toMatchObject(
      { side: "sells", value: "Bearings sold online.", row: offer },
    );
    expect(
      fields.filter((field) => field.value !== "").map((field) => field.key),
    ).toEqual(["description", "offer_summary"]);
  });

  it("leaves out a description that repeats the offer", () => {
    const fields = narrativeFields(
      { description: "Bearings sold online." },
      [row("offer_summary", "Bearings sold online.")],
      t,
    );
    expect(fields.map((field) => field.key)).not.toContain("description");
  });

  it("reads a field of blanks as empty", () => {
    const [description] = narrativeFields({ description: "  " }, [], t);
    expect(description?.value).toBe("");
  });
});

describe("repeatsDescription", () => {
  const offer = [{ field: "offer_summary", value: "Bearings sold online. " }];

  it("detects when the description repeats the offer", () => {
    expect(
      repeatsDescription("offer_summary", offer, "Bearings sold online."),
    ).toBe(true);
  });

  it("keeps an offer the description does not repeat, and every other field", () => {
    expect(
      repeatsDescription("offer_summary", offer, "A family firm in Ulm."),
    ).toBe(false);
    expect(repeatsDescription("offer_summary", offer, null)).toBe(false);
    expect(
      repeatsDescription(
        "icp",
        [{ field: "icp", value: "Bearings sold online." }],
        "Bearings sold online.",
      ),
    ).toBe(false);
  });
});

describe("emptyReason", () => {
  it("says the website does not state it once a read finished", () => {
    for (const status of ["done", "partial"] as const) {
      expect(emptyReason(status)).toBe("co.narrative.notOnSite");
    }
  });

  it("says the website was not read yet before a read finished", () => {
    for (const status of [
      null,
      undefined,
      "queued",
      "deferred",
      "running",
      "failed",
      "cancelled",
    ] as const) {
      expect(emptyReason(status)).toBe("co.narrative.notReadYet");
    }
  });
});
