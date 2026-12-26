// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import type { ProductCandidate } from "../../../components/productsearch";
import { Button, Field, TextInput } from "../../../design-system/atoms";
import { Callout } from "../../../design-system/callout";
import { ConfirmModal } from "../../../design-system/confirmmodal";
import { IconAction } from "../../../design-system/iconaction";
import { Trash2 } from "../../../design-system/icons";
import { MoneyInput } from "../../../design-system/moneyinput";
import { RecordPicker } from "../../../design-system/recordpicker";
import { typedNumberFault } from "../../../format/decimalinput";
import { formatNumber } from "../../../format/format";
import { useLocale, useT } from "../../../i18n";
import { dealBillingDependants } from "../../../lib/dealbillingkeys";
import { problemMessageOf } from "../../../lib/problem";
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
  withoutCatalogPrices,
} from "./deallines.draft";
import { type DealCommercial, dealLinesKey } from "./deallinestotal";

function DraftLineRow({
  row,
  currency,
  onChange,
  onRemove,
}: Readonly<{
  row: DraftLine;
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
              onChange({ ...row, quantity: event.target.value })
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
              onChangeMinor={(minor) => onChange({ ...row, priceMinor: minor })}
              onClear={() => onChange({ ...row, priceMinor: null })}
            />
          )}
        </Field>
      )}
      <NewLineRates
        value={row}
        testIdPrefix="deal-line"
        onChange={(update) => onChange(update(row))}
      />
      <OfferLineBillingFields
        value={row.billing}
        onChange={(billing) => onChange({ ...row, billing })}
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
  state,
  typedAmount,
  onClose,
}: Readonly<{
  dealId: string;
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
    state.lines.map((line) => draftOf(line, locale)),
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
        billing: EMPTY_LINE_BILLING,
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
      confirmDisabled={draft.some(
        (row) => lineFault(row, linesCurrency, locale, t) !== undefined,
      )}
      error={save.error ? problemMessageOf(save.error, t) : partial}
      onConfirm={() => {
        const start = { ...state, currency: linesCurrency };
        const steps = saveSteps(dealId, start, draft, replaces, t, locale);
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
          {draft.map((row) => (
            <DraftLineRow
              key={row.key}
              row={row}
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
