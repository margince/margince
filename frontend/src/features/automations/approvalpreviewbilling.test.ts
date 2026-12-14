import { expect, it } from "vitest";
import type { components } from "../../api/schema";
import { formatMoney } from "../../format/format";
import { LOCALES, translate } from "../../i18n";
import { commercialPreviewDisplay } from "../../lib/approvalpreview";

it.each(LOCALES)(
  "names contract billing answers in an approval in %s",
  (locale) => {
    const preview: components["schemas"]["ApprovalPreview"] = {
      version: 1,
      state: "ready",
      reviewer_reason: "record_authority",
      changes: [],
      details: [
        { field: "billing_months", value: { kind: "text", text: "12" } },
        {
          field: "confirmed_billing_total_minor",
          value: { kind: "money", text: "120000", currency: "EUR" },
        },
      ],
    };
    const rows = commercialPreviewDisplay(
      preview,
      (key, params) => translate(locale, key, params),
      locale,
    );
    expect(rows).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          label: translate(locale, "deals.winBillingMonths"),
          value: "12",
        }),
        expect.objectContaining({
          label: translate(locale, "deals.amount"),
          value: formatMoney(120000, "EUR", locale),
        }),
      ]),
    );
  },
);
