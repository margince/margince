import { describe, expect, it } from "vitest";
import { MONEY_ABSENT } from "../format/format";
import {
  calendarDayFieldsAnUpdateWrites,
  fieldsARecordUpdateWrites,
} from "../testing/updatebodies";
import {
  type HistoryValueCtx,
  historyValue,
  isMinorUnitField,
} from "./historyvalues";

const ctx = (overrides: Partial<HistoryValueCtx> = {}): HistoryValueCtx => ({
  currency: "EUR",
  locale: "en",
  zone: "Asia/Ho_Chi_Minh",
  ...overrides,
});

describe("historyValue", () => {
  it.each([
    {
      locale: "en",
      request: "Asked to be contacted",
      fallback: "Recorded exchange",
      meeting: "Met face to face",
    },
    {
      locale: "de",
      request: "Um eine Nachricht gebeten",
      fallback: "Erfasster Austausch",
      meeting: "Persönlich getroffen",
    },
    {
      locale: "vi",
      request: "Đã yêu cầu liên hệ",
      fallback: "Trao đổi đã ghi nhận",
      meeting: "Đã gặp trực tiếp",
    },
  ] as const)(
    "names recorded exchanges and corrections in $locale",
    ({ locale, request, meeting, fallback }) => {
      for (const field of ["qualifying_event", "qualifying_event_retracted"]) {
        expect(
          historyValue(field, "requested_by_subject", ctx({ locale })),
        ).toBe(request);
        expect(historyValue(field, "in_person", ctx({ locale }))).toBe(meeting);
        expect(
          historyValue(field, "future_exchange_kind", ctx({ locale })),
        ).toBe(fallback);
      }
    },
  );

  it("names the stored codes of a company and a lead in both languages", () => {
    expect(historyValue("lifecycle", "former_customer", ctx())).toBe(
      "Former customer",
    );
    expect(historyValue("margin_tier", "tier2_20", ctx())).not.toBe("tier2_20");
    expect(historyValue("trigger", "human_qualify", ctx())).toBe(
      "Qualified manually",
    );
    expect(
      historyValue("trigger", "human_qualify", ctx({ locale: "de" })),
    ).toBe("Manuell qualifiziert");
  });

  it("names a partner stage through the stage list, or leaves its key", () => {
    const named = ctx({
      nameOf: (key) => (key === "board_review" ? "Board review" : undefined),
    });
    expect(historyValue("relationship_stage", "board_review", named)).toBe(
      "Board review",
    );
    expect(historyValue("relationship_stage", "no_fit", named)).toBe("no_fit");
  });

  it("names a change of time precision in words, not wire spellings", () => {
    expect(historyValue("occurred_precision", "day", ctx())).toBe("Date only");
    expect(historyValue("occurred_precision", "instant", ctx())).toBe(
      "Date and time",
    );
    expect(
      historyValue("occurred_precision", "day", ctx({ locale: "de" })),
    ).toBe("Nur Datum");
    // A spelling the vocabulary does not hold is left as stored.
    expect(historyValue("occurred_precision", "week", ctx())).toBe("week");
  });

  it("renders a minor-unit amount as money, not as its stored integer", () => {
    const rendered = historyValue("amount_minor", "2500000", ctx());
    expect(rendered).toContain("25,000");
    expect(rendered).not.toBe("2500000");
  });

  // The scale is the currency's. A dong amount divided by a hundred would show
  // a reader a hundredth of the figure the record holds, which is exactly the
  // misreading this formatting exists to remove.
  it("keeps every digit of a currency that has no minor unit", () => {
    expect(
      historyValue("amount_minor", "2500000", ctx({ currency: "VND" })),
    ).toContain("2,500,000");
  });

  // Three digits, the other direction: a dinar's minor unit is a thousandth.
  it("scales a three-digit currency by a thousand", () => {
    expect(
      historyValue("amount_minor", "2500000", ctx({ currency: "KWD" })),
    ).toContain("2,500.000");
  });

  it("says nothing rather than guessing a currency it was not given", () => {
    expect(
      historyValue("amount_minor", "2500000", ctx({ currency: null })),
    ).toBe(MONEY_ABSENT);
  });

  it("leaves a value that is not an integer count as the spine recorded it", () => {
    expect(historyValue("amount_minor", "about 25k", ctx())).toBe("about 25k");
  });

  it("passes an ordinary field through untouched", () => {
    expect(historyValue("name", "Globex Renewal", ctx())).toBe(
      "Globex Renewal",
    );
  });

  it("words an industry code the way the record page does", () => {
    expect(historyValue("industry", "healthcare", ctx())).toBe("Healthcare");
    expect(historyValue("industry", "healthcare", ctx({ locale: "de" }))).toBe(
      "Gesundheitswesen",
    );
    expect(historyValue("industry", "Medical devices", ctx())).toBe(
      "Medical devices",
    );
  });

  it("writes a size band the way the companies list does", () => {
    expect(historyValue("size_band", "1001-5000", ctx())).toBe("1,001-5,000");
    expect(historyValue("size_band", "5000+", ctx({ locale: "de" }))).toBe(
      "5.000+",
    );
  });

  // The diff draws its own wording for a value the record does not hold, so an
  // absent value has to stay distinguishable from empty text.
  it("keeps an absent value absent", () => {
    expect(historyValue("amount_minor", null, ctx())).toBeNull();
    expect(historyValue("name", undefined, ctx())).toBeNull();
    expect(historyValue("name", "", ctx())).toBe("");
  });

  // Money is checked before every other rule: a `*_minor` column is money
  // whatever else its stored value happens to look like, so a non-numeric
  // shape (here, a JSON array) is left as the spine recorded it rather than
  // falling through to the array rule below.
  it("never lets the array rule claim a minor-unit column", () => {
    expect(historyValue("amount_minor", "[]", ctx())).toBe("[]");
  });

  it("renders an ISO timestamp through the shared formatter, in the given zone", () => {
    expect(
      historyValue("changed_at", "2026-08-26T02:12:07.551698Z", ctx()),
    ).toBe("26/08/2026, 09:12");
  });

  // A `day` entry is stored at noon UTC, a time nobody set. Only its UTC date
  // shows, whatever zone the record keeps.
  it("shows a date-only activity time as its date, with no clock", () => {
    const at = "2026-08-26T12:00:00Z";
    const east = ctx({ zone: "Pacific/Kiritimati" });
    expect(historyValue("occurred_at", at, east, "day")).toBe("26/08/2026");
    expect(historyValue("occurred_at", at, east, "instant")).toBe(
      "27/08/2026, 02:00",
    );
  });

  // A calendar day names no instant, so no zone moves it to a neighbour.
  it("renders a calendar day the way the record page dates it, in every zone", () => {
    for (const zone of ["Pacific/Kiritimati", "Pacific/Honolulu"]) {
      expect(historyValue("target_end_date", "2026-01-01", ctx({ zone }))).toBe(
        "1 Jan 2026",
      );
    }
  });

  // Both ways, from the contract: every `format: date` column an update writes
  // reads as a day, and no other column's text is mistaken for one.
  it("dates exactly the columns the contract declares as calendar days", () => {
    const days = new Set(calendarDayFieldsAnUpdateWrites());
    expect(days).toContain("target_end_date");
    const written = [...fieldsARecordUpdateWrites().values()].flat();
    for (const field of written) {
      const shown = historyValue(field, "2026-01-01", ctx());
      expect(shown === "1 Jan 2026", field).toBe(days.has(field));
    }
  });

  it("leaves a day-shaped value that names no real day as stored", () => {
    expect(historyValue("target_end_date", "2026-02-31", ctx())).toBe(
      "2026-02-31",
    );
  });

  it("renders a JSON array as its items joined with a comma", () => {
    expect(historyValue("tags", '["customer"]', ctx())).toBe("customer");
    expect(historyValue("tags", '["customer","partner"]', ctx())).toBe(
      "customer, partner",
    );
  });

  it("renders stored phone, email and domain rows by their value", () => {
    expect(
      historyValue(
        "phones",
        '[{"phone":"+15551234567","phone_type":"work"},{"phone":"+15559876543","phone_type":"mobile"}]',
        ctx(),
      ),
    ).toBe("+15551234567 (Work), +15559876543 (Mobile)");
    expect(
      historyValue(
        "emails",
        '[{"email":"ada@example.com","email_type":"personal","is_primary":true}]',
        ctx(),
      ),
    ).toBe("ada@example.com (Personal)");
    expect(
      historyValue(
        "domains",
        '[{"domain":"example.com","is_primary":true}]',
        ctx(),
      ),
    ).toBe("example.com");
  });

  // Older rows recorded the after image with the input's own field names, and
  // the history still reads them.
  it("renders email and phone rows recorded with capitalised keys", () => {
    expect(
      historyValue(
        "emails",
        '[{"Email":"ada@example.com","EmailType":"work","IsPrimary":true,"Position":0,"VouchedNotCorresponded":false}]',
        ctx(),
      ),
    ).toBe("ada@example.com (Work)");
    expect(
      historyValue(
        "phones",
        '[{"IsPrimary":false,"Phone":"+49301234567","PhoneType":"mobile","Position":0}]',
        ctx(),
      ),
    ).toBe("+49301234567 (Mobile)");
  });

  it("renders social links as their addresses, and no link as absent", () => {
    expect(
      historyValue(
        "social",
        '{"linkedin":"https://www.linkedin.com/in/ada"}',
        ctx(),
      ),
    ).toBe("https://www.linkedin.com/in/ada");
    expect(historyValue("social", '{"linkedin":null}', ctx())).toBeNull();
  });

  it("renders a row of an unknown shape as its JSON, never as [object Object]", () => {
    const shown = historyValue(
      "links",
      '[{"label":"Site","rank":2,"nested":{"x":1}}]',
      ctx(),
    );
    expect(shown).toBe('{"label":"Site","rank":2,"nested":{"x":1}}');
    expect(shown).not.toContain("[object Object]");
  });

  it("renders an empty JSON array as the catalog's word for nothing set", () => {
    expect(historyValue("tags", "[]", ctx())).toBe("None set");
  });

  it("resolves a bare uuid to a name when the resolver names it", () => {
    const withResolver = ctx({
      nameOf: (id) =>
        id === "01a03bcb-0412-7034-8443-38ea77ed4a51" ? "Akeneo" : undefined,
    });
    expect(
      historyValue(
        "owner_id",
        "01a03bcb-0412-7034-8443-38ea77ed4a51",
        withResolver,
      ),
    ).toBe("Akeneo");
  });

  it("leaves a bare uuid EXACTLY as stored when the resolver cannot name it", () => {
    const id = "01a03bd4-9c9a-7987-b6c7-f5caaada25e3";
    const unresolved = ctx({ nameOf: () => undefined });
    expect(historyValue("owner_id", id, unresolved)).toBe(id);
    // And with no resolver wired at all.
    expect(historyValue("owner_id", id, ctx())).toBe(id);
  });

  it("renders a path or URL as its last segment", () => {
    expect(
      historyValue(
        "logo_path",
        "dataset:margince-demo-database/datasets/v1/logos/akeneo.com.png",
        ctx(),
      ),
    ).toBe("akeneo.com.png");
  });

  it("never mistakes a timestamp's zone offset for a path", () => {
    // A naive path check ("contains a slash") would also match nothing here,
    // but the ISO rule must win first regardless: this pins the ORDER.
    expect(
      historyValue("changed_at", "2026-08-26T09:12:02.503817+07:00", ctx()),
    ).toBe("26/08/2026, 09:12");
  });

  it("returns a plain string unchanged", () => {
    expect(historyValue("stage", "Enterprise", ctx())).toBe("Enterprise");
  });
});

describe("isMinorUnitField", () => {
  it("recognises a money column by the suffix the contract spells it with", () => {
    expect(isMinorUnitField("amount_minor")).toBe(true);
    expect(isMinorUnitField("cf_budget_minor")).toBe(true);
    expect(isMinorUnitField("amount")).toBe(false);
    expect(isMinorUnitField("minor_reason")).toBe(false);
  });
});
