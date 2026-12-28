// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import type { CreateField } from "../../components/create";
import { formatMoney } from "../../format/format";
import { typedAmountText, typedMinorOrNaN } from "../../format/minorunits";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import { dealLinesKey } from "./deal360/deallinestotal";

type Preview = components["schemas"]["WinBillingPreview"];
export function billingEditFields(
  t: Translator,
  state: Readonly<{
    enabled: boolean;
    canPrice: boolean;
    preview?: Preview;
    failed: boolean;
    loading: boolean;
  }>,
  locale: Locale,
): CreateField[] {
  if (!state.enabled) return [];
  const total = state.preview?.contract_total_minor;
  return [
    {
      key: "billing_months",
      showWhen: (values) => values.billing_model !== "one_time",
      label: "deals.winBillingMonths",
      type: "number",
      hint: t("deals.billingOptional"),
      validate: (value, values) => {
        if (!value && !values?.billing_model) return undefined;
        if (!/^[1-9][0-9]*$/.test(value) || Number(value) > 1200)
          return t("deals.winBillingRequired");
        if (!values?.billing_model) return t("deals.winBillingRequired");
        if (!state.canPrice) return t("deals.billingTotalNeeded");
        if (state.failed) return t("deals.winCommercialFailed");
        if (state.loading || !state.preview)
          return t("deals.winCommercialLoading");
        return undefined;
      },
    },
    {
      key: "billing_model",
      label: "deals.winBillingModel",
      type: "select",
      options: [
        { value: "", label: t("field.unset") },
        { value: "one_time", label: t("deals.winBillingOneTime") },
        { value: "recurring", label: t("deals.winBillingMonthly") },
      ],
      requiredWhen: (values) => Boolean(values.billing_months),
      validate: (value) => {
        if (value !== "one_time") return undefined;
        if (!state.canPrice) return t("deals.billingTotalNeeded");
        if (state.failed) return t("deals.winCommercialFailed");
        return state.loading || !state.preview
          ? t("deals.winCommercialLoading")
          : undefined;
      },
    },
    {
      key: "confirmed_billing_total_minor",
      label: "deals.billingConfirm",
      type: "select",
      showWhen: () =>
        Boolean(state.preview && state.preview.difference_minor !== 0),
      required: true,
      options:
        total === undefined
          ? []
          : [
              {
                value: String(total),
                label: formatMoney(
                  total,
                  state.preview?.currency ?? "EUR",
                  locale,
                ),
              },
            ],
      hint: state.preview
        ? t("deals.winBillingRounding", {
            difference: formatMoney(
              state.preview.difference_minor,
              state.preview.currency,
              locale,
            ),
          })
        : undefined,
      validate: (value) =>
        value !== String(total) ? t("deals.billingConfirm") : undefined,
    },
  ];
}

export function useBillingEditFields(
  deal: components["schemas"]["Deal"],
  canEdit: boolean,
  masked: readonly string[],
  formValues: Record<string, string>,
): CreateField[] {
  const t = useT();
  const { locale } = useLocale();
  const lines = useQuery({
    queryKey: dealLinesKey(deal.id),
    enabled: Boolean(canEdit),
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/deals/{id}/lines", {
          params: { path: { id: deal.id } },
        }),
        t,
      ),
  });
  const currency = formValues.currency ?? deal.currency ?? "";
  const amountText =
    formValues.amount ??
    (deal.amount_minor != null && deal.currency
      ? typedAmountText(deal.amount_minor, deal.currency, locale)
      : "");
  const amount = typedMinorOrNaN(amountText, currency, locale);
  const months =
    formValues.billing_model === "one_time"
      ? 1
      : Number(formValues.billing_months);
  const model = formValues.billing_model;
  const canPrice =
    Number.isSafeInteger(amount) && amount >= 0 && Boolean(currency);
  const preview = useQuery({
    queryKey: [
      "edit-billing-preview",
      deal.id,
      months,
      model,
      amount,
      currency,
    ],
    enabled:
      canPrice &&
      Number.isInteger(months) &&
      months >= 1 &&
      months <= 1200 &&
      (model === "one_time" || model === "recurring"),
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/deals/{id}/win-billing-preview", {
          params: {
            path: { id: deal.id },
            query: {
              months,
              billing_model: model === "recurring" ? "recurring" : "one_time",
              amount_minor: amount,
              currency,
            },
          },
        }),
        t,
      ),
  });

  return billingEditFields(
    t,
    {
      enabled:
        lines.data?.lines?.length === 0 &&
        !masked.includes("amount_minor") &&
        !masked.includes("currency"),
      canPrice,
      preview: preview.data,
      loading: preview.isFetching,
      failed: preview.isError,
    },
    locale,
  );
}
