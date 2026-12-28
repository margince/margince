// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueries, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import type { ProductCandidate } from "../../../components/productsearch";
import { Button, Field, TextInput } from "../../../design-system/atoms";
import { Callout } from "../../../design-system/callout";
import { ConfirmModal } from "../../../design-system/confirmmodal";
import { IconAction } from "../../../design-system/iconaction";
import { Trash2 } from "../../../design-system/icons";
import { MoneyInput } from "../../../design-system/moneyinput";
import { RecordPicker } from "../../../design-system/recordpicker";
import { typedNumberFault } from "../../../format/decimalinput";
import { formatMoney, formatNumber } from "../../../format/format";
import { useLocale, useT } from "../../../i18n";
import { dealBillingDependants } from "../../../lib/dealbillingkeys";
import { problemMessageOf, unwrap } from "../../../lib/problem";
import {
  EMPTY_LINE_BILLING,
  OfferLineBillingFields,
} from "../offerlinebilling";
import { NewLineRates } from "../offerlinerates";
import { OfferCurrencyField } from "../offers.currencyfield";
import { useProductCandidateSearch } from "../products";
import {
  billsMonthOf,
  type DraftLine,
  draftOf,
  lineFault,
  NO_RATES,
  priceFault,
  type SaveStep,
  saveDraft,
  saveSteps,
  startingLines,
  withoutCatalogPrices,
} from "./deallines.draft";
import { type DealCommercial, dealLinesKey } from "./deallinestotal";

function useDraftPrices(
  dealId: string,
  draft: DraftLine[],
  currency: string | null,
) {
  const t = useT();
  const previews = useQueries({
    queries: draft.map((row) => {
      const recurring = row.billing.billingModel === "recurring";
      const months = Number(row.billing.intervalCount);
      const enabled =
        row.amountMinor !== undefined &&
        recurring &&
        Boolean(currency) &&
        Number.isInteger(months) &&
        months >= 1 &&
        months <= 1200;
      return {
        queryKey: [
          "line-preview",
          dealId,
          row.key,
          currency,
          row.amountMinor,
          months,
        ],
        enabled,
        retry: false,
        queryFn: async () =>
          unwrap(
            await api.GET("/deals/{id}/win-billing-preview", {
              params: {
                path: { id: dealId },
                query: {
                  single_line: true,
                  amount_minor: row.amountMinor,
                  currency: currency ?? undefined,
                  months,
                  billing_model: "recurring",
                },
              },
            }),
            t,
          ),
      };
    }),
  });
  const rows: (DraftLine & { difference?: number })[] = draft.map(
    (row, index) => {
      if (
        row.amountMinor === undefined ||
        row.billing.billingModel !== "recurring"
      )
        return row;
      const result = previews[index];
      return {
        ...row,
        priceMinor: result?.data?.unit_price_minor ?? null,
        difference: result?.data?.difference_minor,
      };
    },
  );
  return {
    rows,
    failed: previews.some((result) => result.isError),
    blocked: rows.some(
      (row) => row.amountMinor !== undefined && row.priceMinor === null,
    ),
  };
}

function DraftLineRow({
  row,
  difference,
  currency,
  onChange,
  onRemove,
}: Readonly<{
  row: DraftLine;
  difference?: number;
  currency: string | null;
  onChange: (next: DraftLine) => void;
  onRemove: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <li className="deal-lines-edit-row">
      <Field label={t("deal.lines.description")}>
        {(control) => (
          <TextInput
            {...control}
            value={row.description}
            onChange={(event) =>
              onChange({ ...row, description: event.target.value })
            }
          />
        )}
      </Field>
      {!row.id && currency && (
        <Field label={t("deals.amountColumn")}>
          {(control) => (
            <MoneyInput
              {...control}
              currency={currency}
              valueMinor={row.amountMinor ?? 0}
              blankWhenZero={row.amountMinor === undefined}
              onChangeMinor={(amountMinor) =>
                onChange({
                  ...row,
                  quantity: "1",
                  discount_pct: "",
                  amountMinor,
                  priceMinor: amountMinor,
                })
              }
              onClear={() =>
                onChange({ ...row, amountMinor: undefined, priceMinor: null })
              }
            />
          )}
        </Field>
      )}
      {currency && difference !== undefined && difference !== 0 && (
        <p>
          {t("deals.winBillingRounding", {
            difference: formatMoney(difference, currency, locale),
          })}
        </p>
      )}
      <Field
        label={t("deal.lines.quantity")}
        error={typedNumberFault(row.quantity, locale, t)}
      >
        {(control) => (
          <TextInput
            {...control}
            inputMode="decimal"
            value={row.quantity}
            onChange={(event) =>
              onChange({
                ...row,
                amountMinor: undefined,
                quantity: event.target.value,
              })
            }
          />
        )}
      </Field>
      {currency && (
        <Field
          label={t("deal.lines.price")}
          error={priceFault(row, currency, t)}
        >
          {(control) => (
            <MoneyInput
              {...control}
              currency={currency}
              valueMinor={row.priceMinor ?? 0}
              blankWhenZero={row.priceMinor === null}
              onChangeMinor={(minor) =>
                onChange({ ...row, amountMinor: undefined, priceMinor: minor })
              }
              onClear={() =>
                onChange({ ...row, amountMinor: undefined, priceMinor: null })
              }
            />
          )}
        </Field>
      )}
      <NewLineRates
        value={row}
        testIdPrefix="deal-line"
        onChange={(update) =>
          onChange({ ...update(row), amountMinor: undefined })
        }
      />
      <OfferLineBillingFields
        value={row.billing}
        onChange={(billing) =>
          onChange({
            ...row,
            billing:
              billing.billingModel === "recurring" &&
              row.billing.billingModel !== "recurring"
                ? { ...billing, billingIntervalMonths: "1" }
                : billing,
          })
        }
      />
      {row.billing.billingModel === "one_time" && (
        <Field
          label={t("deal.lines.billsMonth")}
          hint={t("deal.lines.billsMonthHint")}
          error={
            Number.isNaN(billsMonthOf(row))
              ? t("deal.lines.billsMonthInvalid")
              : undefined
          }
        >
          {(control) => (
            <TextInput
              {...control}
              type="number"
              min={1}
              step={1}
              value={row.billsInMonth}
              onChange={(event) =>
                onChange({ ...row, billsInMonth: event.target.value })
              }
            />
          )}
        </Field>
      )}
      <IconAction
        icon={<Trash2 />}
        label={t("deal.lines.remove", { name: row.description })}
        onClick={onRemove}
      />
    </li>
  );
}

/** The editor of a deal's products and services. Saving prices the deal from
 * its lines and replaces a typed value, which the dialog names before the save. */
export function DealLinesEditor({
  dealId,
  products,
  state,
  typedAmount,
  onClose,
}: Readonly<{
  dealId: string;
  products: readonly components["schemas"]["DealProduct"][];
  state: DealCommercial;
  // The value a human typed, which the first line replaces. Null when none.
  typedAmount: string | null;
  onClose: () => void;
}>) {
  const t = useT();
  const searchProducts = useProductCandidateSearch();
  const { locale } = useLocale();
  const client = useQueryClient();
  const [draft, setDraft] = useState<DraftLine[]>(() =>
    startingLines(state, products, locale, t("deal.lines.remainder")),
  );
  const [custom, setCustom] = useState("");
  const [currency, setCurrency] = useState(state.currency ?? "");
  const replaces = state.mode !== "lines" && typedAmount !== null;
  const [partial, setPartial] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (input: { steps: SaveStep[]; start: DealCommercial }) =>
      saveDraft(input.steps, input.start),
    onSuccess: (outcome) => {
      client.setQueryData(dealLinesKey(dealId), outcome.state);
      void client.invalidateQueries({ queryKey: ["deal", dealId] });
      for (const queryKey of dealBillingDependants(dealId)) {
        void client.invalidateQueries({ queryKey });
      }
      if (outcome.error === undefined) {
        onClose();
        return;
      }
      // What did save stays saved; the editor starts again from it.
      setDraft(outcome.state.lines.map((line) => draftOf(line, locale)));
      setPartial(
        t("deal.lines.partlySaved", {
          saved: formatNumber(outcome.saved, locale),
          total: formatNumber(outcome.total, locale),
          reason: problemMessageOf(outcome.error, t),
        }),
      );
    },
  });
  const update = (key: string, next: DraftLine) =>
    setDraft((rows) => rows.map((row) => (row.key === key ? next : row)));
  const remove = (key: string) =>
    setDraft((rows) => rows.filter((row) => row.key !== key));
  const linesCurrency = state.currency ?? (currency || null);
  const prices = useDraftPrices(dealId, draft, linesCurrency);
  // The rate card price is the line's start only in the lines' own currency.
  const addProduct = (candidate: ProductCandidate) => {
    const catalogPriceMinor =
      candidate.currency === linesCurrency
        ? candidate.unitPriceMinor
        : undefined;
    setDraft((rows) => [
      ...rows,
      {
        key: `new-${rows.length}-${candidate.id}`,
        productId: candidate.id,
        description: candidate.name,
        catalogName: candidate.name,
        catalogPriceMinor,
        catalogCurrency: candidate.currency,
        quantity: "",
        priceMinor: catalogPriceMinor ?? null,
        billing: { ...EMPTY_LINE_BILLING, billingModel: "one_time" },
        billsInMonth: "",
        ...NO_RATES,
      },
    ]);
  };
  const addCustom = () => {
    if (!custom.trim()) {
      return;
    }
    setDraft((rows) => [
      ...rows,
      {
        key: `new-${rows.length}-custom`,
        description: custom.trim(),
        quantity: "",
        priceMinor: null,
        billing: { ...EMPTY_LINE_BILLING, billingModel: "one_time" },
        billsInMonth: "",
        ...NO_RATES,
      },
    ]);
    setCustom("");
  };
  return (
    <ConfirmModal
      open
      intent="form"
      // Enter in the custom item field would save the lines without that item.
      enterConfirms={false}
      onClose={onClose}
      title={t("deal.lines.editTitle")}
      confirmLabel={t("deal.lines.save")}
      pending={save.isPending}
      // A refused figure would travel as no figure, so the save waits.
      confirmDisabled={
        prices.blocked ||
        prices.rows.some(
          (row) => lineFault(row, linesCurrency, locale, t) !== undefined,
        )
      }
      error={
        prices.failed
          ? t("deals.winCommercialFailed")
          : save.error
            ? problemMessageOf(save.error, t)
            : partial
      }
      onConfirm={() => {
        const start = { ...state, currency: linesCurrency };
        const steps = saveSteps(
          dealId,
          start,
          prices.rows,
          replaces,
          t,
          locale,
        );
        save.mutate({ steps, start });
      }}
    >
      <p className="t-body">{t("deal.lines.intro")}</p>
      {replaces && (
        <Callout
          tone="warning"
          title={t("deal.lines.replacesEstimate", {
            amount: typedAmount ?? "",
          })}
        />
      )}
      {!state.currency && (
        <OfferCurrencyField
          value={currency}
          lineItems={[]}
          onChange={(next) => {
            setCurrency(next);
            setDraft(withoutCatalogPrices);
          }}
        />
      )}
      {draft.length > 0 && (
        <ul className="deal-lines-edit">
          {prices.rows.map((row) => (
            <DraftLineRow
              key={row.key}
              row={row}
              difference={row.difference}
              currency={linesCurrency}
              onChange={(next) => update(row.key, next)}
              onRemove={() => remove(row.key)}
            />
          ))}
        </ul>
      )}
      <RecordPicker
        label={t("deal.lines.addProduct")}
        searchTargets={searchProducts}
        onPick={addProduct}
      />
      <Field label={t("deal.lines.customItem")}>
        {(control) => (
          <TextInput
            {...control}
            value={custom}
            onChange={(event) => setCustom(event.target.value)}
          />
        )}
      </Field>
      <Button onClick={addCustom} disabled={!custom.trim()}>
        {t("deal.lines.addCustom")}
      </Button>
    </ConfirmModal>
  );
}
