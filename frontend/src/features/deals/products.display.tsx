// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// How a product reads in the catalogue: its component kind, billing cadence,
// price and status.

import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { type BillingMonths, CADENCE } from "../../format/billingphrase";
import { formatMoney } from "../../format/format";
import { billingModelLabel } from "../../format/productbilling";
import { type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";

type Product = components["schemas"]["Product"];

export type ComponentKind = NonNullable<Product["component_kind"]>;

export const COMPONENT_KINDS: readonly ComponentKind[] = [
  "software",
  "implementation",
  "other",
];

export const COMPONENT_LABEL: Readonly<Record<ComponentKind, MessageKey>> = {
  software: "product.componentSoftware",
  implementation: "product.componentImplementation",
  other: "product.componentOther",
};

export function componentKindOf(value: unknown): ComponentKind | undefined {
  return COMPONENT_KINDS.find((kind) => kind === value);
}

const PRICE_PER: Readonly<Record<BillingMonths, MessageKey>> = {
  1: "product.pricePerMonth",
  3: "product.pricePerQuarter",
  6: "product.pricePerHalfYear",
  12: "product.pricePerYear",
};

export function billingLabel(p: Product, t: Translator): string {
  if (p.billing_model !== "recurring")
    return billingModelLabel(p.billing_model, t);
  return p.billing_interval_months
    ? t(CADENCE[p.billing_interval_months])
    : t("product.billingRecurring");
}

// The period under the amount, not after it: a 110px price column clips both.
export function ProductPrice({ product }: Readonly<{ product: Product }>) {
  const t = useT();
  const { locale } = useLocale();
  const amount = formatMoney(
    product.unit_price_minor,
    product.currency,
    locale,
  );
  const months = product.billing_interval_months;
  if (product.billing_model !== "recurring" || !months) {
    return amount;
  }
  return (
    <CellStack>
      <span>{amount}</span>
      <span className="t-caption">{t(PRICE_PER[months])}</span>
    </CellStack>
  );
}

// The status that differs from the usual one; null for an active product.
export function productStatus(product: Product): MessageKey | null {
  if (product.archived_at) {
    return "product.archived";
  }
  return product.active ? null : "product.inactive";
}

export function ProductStatus({ product }: Readonly<{ product: Product }>) {
  const t = useT();
  const status = productStatus(product);
  // Active is every product's usual state: quiet words, so the exceptions'
  // badges stand out down the column.
  return status === null ? (
    <span className="t-caption">{t("product.active")}</span>
  ) : (
    <Badge>{t(status)}</Badge>
  );
}
