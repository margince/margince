// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import {
  typedNumberFault,
  typedNumberOrNaN,
  writtenDecimal,
} from "../../../format/decimalinput";
import type { Locale, Translator } from "../../../i18n";
import type { MessageKey } from "../../../i18n/en";
import { unwrap } from "../../../lib/problem";
import {
  type LineBilling,
  lineBillingBody,
  lineBillingOf,
} from "../offerlinebilling";
import { discountFault, type LineRates, taxRateFault } from "../offerlinerates";
import type { DealCommercial } from "./deallinestotal";

type DealLine = components["schemas"]["DealLine"];

/** One row the editor holds. `id` is the saved line, absent on a new one. */
export type DraftLine = LineRates & {
  key: string;
  id?: string;
  productId?: string;
  description: string;
  quantity: string;
  priceMinor: number | null;
  amountMinor?: number;
  billing: LineBilling;
  billsInMonth: string;
  // The product's name and price as the picker named them, for a line not saved yet.
  catalogName?: string;
  catalogPriceMinor?: number;
  catalogCurrency?: string;
};

// A rate card price is one in the lines' currency, so a new currency drops it.
export function withoutCatalogPrices(rows: DraftLine[]): DraftLine[] {
  return rows.map((row) =>
    row.priceMinor === row.catalogPriceMinor
      ? { ...row, priceMinor: null, catalogPriceMinor: undefined }
      : row,
  );
}

export function startingLines(
  state: DealCommercial,
  products: readonly components["schemas"]["DealProduct"][],
  locale: Locale,
  restLabel: string,
): DraftLine[] {
  if (state.lines.length || state.mode === "lines")
    return state.lines.map((line) => draftOf(line, locale));
  const rows: DraftLine[] = products.map((product) => {
    const amount = product.amount_minor ?? state.unallocated_minor;
    return {
      key: product.product_id,
      productId: product.product_id,
      description: product.product_name,
      catalogName: product.product_name,
      quantity: "1",
      priceMinor: amount ?? null,
      amountMinor: amount ?? undefined,
      billing: {
        billingModel: "one_time",
        billingIntervalMonths: "",
        intervalCount: "",
      },
      billsInMonth: "",
      ...NO_RATES,
    };
  });
  if (
    products.length &&
    state.unallocated_minor &&
    products.every((product) => product.amount_minor != null)
  ) {
    rows.push({
      key: "remainder",
      description: restLabel,
      quantity: "1",
      priceMinor: state.unallocated_minor,
      amountMinor: state.unallocated_minor,
      billing: {
        billingModel: "one_time",
        billingIntervalMonths: "",
        intervalCount: "",
      },
      billsInMonth: "",
      ...NO_RATES,
    });
  }
  return rows;
}

export function draftOf(line: DealLine, locale: Locale): DraftLine {
  return {
    key: line.id,
    id: line.id,
    productId: line.product_id ?? undefined,
    description: line.description,
    quantity: typedText(line.quantity, locale),
    priceMinor: line.unit_price_minor ?? null,
    billing: lineBillingOf(line),
    billsInMonth:
      line.bills_in_month == null ? "" : String(line.bills_in_month),
    discount_pct: typedText(line.discount_pct, locale),
    tax_rate: typedText(line.tax_rate, locale),
  };
}

function typedText(value: number | null | undefined, locale: Locale): string {
  return value == null ? "" : writtenDecimal(String(value), locale);
}

// Empty means the stored default, so an emptied rate is no change to send.
function typedRate(text: string, locale: Locale): number | undefined {
  return text.trim() === "" ? undefined : typedNumberOrNaN(text, locale);
}

export const NO_RATES: LineRates = { discount_pct: "", tax_rate: "" };

// A line with no price takes its product's, which the server refuses in
// another currency. So such a line asks for a price in the lines' currency.
export function priceFault(
  row: DraftLine,
  currency: string | null,
  t: Translator,
) {
  return row.priceMinor === null &&
    row.catalogCurrency !== undefined &&
    row.catalogCurrency !== currency
    ? t("deal.lines.priceInOtherCurrency", { currency: row.catalogCurrency })
    : undefined;
}

export function lineFault(
  row: DraftLine,
  currency: string | null,
  locale: Locale,
  t: Translator,
) {
  return (
    (Number.isNaN(billsMonthOf(row))
      ? t("deal.lines.billsMonthInvalid")
      : undefined) ??
    priceFault(row, currency, t) ??
    typedNumberFault(row.quantity, locale, t) ??
    discountFault(row.discount_pct, locale, t) ??
    taxRateFault(row.tax_rate, locale, t)
  );
}

export function billsMonthOf(row: DraftLine): number | null {
  if (row.billing.billingModel !== "one_time" || row.billsInMonth.trim() === "")
    return null;
  const value = Number(row.billsInMonth);
  return Number.isInteger(value) && value >= 1 ? value : Number.NaN;
}

function quantityOf(text: string, locale: Locale): number | null {
  const value = typedNumberOrNaN(text, locale);
  return Number.isNaN(value) ? null : value;
}

/** The fields of a saved line that the draft changed, as a PATCH body. */
function changedFields(saved: DealLine, draft: DraftLine, locale: Locale) {
  const body: Omit<
    components["schemas"]["UpdateDealLineRequest"],
    "expected_revision"
  > = {};
  if (draft.description.trim() !== saved.description) {
    body.description = draft.description.trim();
  }
  const quantity = quantityOf(draft.quantity, locale);
  if (quantity !== (saved.quantity ?? null)) {
    body.quantity = quantity;
  }
  if (draft.priceMinor !== (saved.unit_price_minor ?? null)) {
    body.unit_price_minor = draft.priceMinor;
  }
  // A typed tax rate drops the line's tax category, so only a changed one is sent.
  const discount = typedRate(draft.discount_pct, locale);
  if (discount !== undefined && discount !== saved.discount_pct) {
    body.discount_pct = discount;
  }
  const taxRate = typedRate(draft.tax_rate, locale);
  if (taxRate !== undefined && taxRate !== saved.tax_rate) {
    body.tax_rate = taxRate;
  }
  Object.assign(body, changedBilling(saved, draft));
  return Object.keys(body).length > 0 ? body : null;
}

function changedBilling(saved: DealLine, draft: DraftLine) {
  const body: Partial<components["schemas"]["UpdateDealLineRequest"]> = {};
  if (JSON.stringify(lineBillingOf(saved)) !== JSON.stringify(draft.billing)) {
    const wire = lineBillingBody(draft.billing);
    body.billing_model = wire.billing_model ?? null;
    body.billing_interval_months = wire.billing_interval_months ?? null;
    body.interval_count = wire.interval_count ?? null;
  }
  const month = billsMonthOf(draft);
  if (month !== (saved.bills_in_month ?? null)) body.bills_in_month = month;
  return body;
}

/** Where a save stopped: the server's state after the last change it took. */
type SaveOutcome = {
  state: DealCommercial;
  saved: number;
  total: number;
  error?: unknown;
};

export type SaveStep = (state: DealCommercial) => Promise<DealCommercial>;

function newLineBody(
  row: DraftLine,
  state: DealCommercial,
  replace: boolean,
  locale: Locale,
) {
  // A product line sends only what the seller changed from the catalogue.
  const renamed = row.productId && row.description.trim() !== row.catalogName;
  return {
    expected_revision: state.commercial_revision,
    replace_estimate: replace || undefined,
    currency: state.currency ?? undefined,
    product_id: row.productId,
    description: !row.productId || renamed ? row.description.trim() : undefined,
    quantity: quantityOf(row.quantity, locale),
    // The price the seller saw is sent; none takes the product's own.
    unit_price_minor:
      row.priceMinor === null && row.productId ? undefined : row.priceMinor,
    discount_pct: typedRate(row.discount_pct, locale),
    tax_rate: typedRate(row.tax_rate, locale),
    ...lineBillingBody(row.billing),
    bills_in_month: billsMonthOf(row),
  };
}

export function saveSteps(
  dealId: string,
  start: DealCommercial,
  draft: readonly DraftLine[],
  replaceEstimate: boolean,
  t: (key: MessageKey) => string,
  locale: Locale,
): SaveStep[] {
  const kept = new Set(draft.flatMap((row) => (row.id ? [row.id] : [])));
  const steps: SaveStep[] = start.lines
    .filter((row) => !kept.has(row.id))
    .map(
      (line) => async (state) =>
        unwrap(
          await api.DELETE("/deals/{id}/lines/{lineId}", {
            params: {
              path: { id: dealId, lineId: line.id },
              query: { expected_revision: state.commercial_revision },
            },
          }),
          t,
        ),
    );
  for (const row of draft) {
    const saved = start.lines.find((line) => line.id === row.id);
    const body = saved ? changedFields(saved, row, locale) : null;
    if (saved && body) {
      steps.push(async (state) =>
        unwrap(
          await api.PATCH("/deals/{id}/lines/{lineId}", {
            params: { path: { id: dealId, lineId: saved.id } },
            body: { ...body, expected_revision: state.commercial_revision },
          }),
          t,
        ),
      );
    }
    if (!saved) {
      steps.push(async (state) =>
        unwrap(
          await api.POST("/deals/{id}/lines", {
            params: { path: { id: dealId } },
            body: newLineBody(row, state, replaceEstimate, locale),
          }),
          t,
        ),
      );
    }
  }
  return steps;
}

/** Saves one change at a time, each answering the next revision. A failure
 * stops the save, which reports how far it got and the server's state then. */
export async function saveDraft(
  steps: readonly SaveStep[],
  start: DealCommercial,
): Promise<SaveOutcome> {
  let state = start;
  for (const [index, step] of steps.entries()) {
    try {
      state = await step(state);
    } catch (error) {
      return { state, saved: index, total: steps.length, error };
    }
  }
  return { state, saved: steps.length, total: steps.length };
}
