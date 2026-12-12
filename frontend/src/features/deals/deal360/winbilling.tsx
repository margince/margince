// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { Button, Field, TextInput } from "../../../design-system/atoms";
import { DateInput, isoOrBlank } from "../../../design-system/dateinput";
import { ErrorLine } from "../../../design-system/errorline";
import { Select } from "../../../design-system/select";
import { isRealCalendarDay } from "../../../format/calendarday";
import { formatMoney } from "../../../format/format";
import { useLocale, useT } from "../../../i18n";
import { unwrap } from "../../../lib/problem";
import type { PendingAdvance } from "./confirmadvance";

export function useWinBilling(pending: PendingAdvance | null) {
  const t = useT();
  const id = pending?.dealId ?? "";
  const active =
    pending?.toStage.semantic === "won" ||
    pending?.toStage.asks_for_billing === true;
  const [start, setStart] = useState("");
  const [months, setMonths] = useState("1");
  const [model, setModel] = useState<"one_time" | "recurring">("one_time");
  const details = useQuery({
    queryKey: ["win-commercial", id],
    enabled: active,
    retry: false,
    staleTime: 0,
    queryFn: async () => {
      const [deal, lines] = await Promise.all([
        api.GET("/deals/{id}", { params: { path: { id } } }),
        api.GET("/deals/{id}/lines", { params: { path: { id } } }),
      ]);
      return { deal: unwrap(deal, t), commercial: unwrap(lines, t) };
    },
  });
  const known = details.data;
  const needsLines = known?.commercial?.lines?.length === 0;
  const unavailable = commercialRefusal(known, t);
  const validMonths =
    Number.isInteger(Number(months)) &&
    Number(months) >= 1 &&
    Number(months) <= 1200;
  const preview = useQuery({
    queryKey: ["win-billing-preview", id, months, model],
    retry: false,
    staleTime: 0,
    enabled: active && needsLines && validMonths && !unavailable,
    queryFn: async () =>
      unwrap(
        await api.GET("/deals/{id}/win-billing-preview", {
          params: {
            path: { id },
            query: { months: Number(months), billing_model: model },
          },
        }),
        t,
      ),
  });
  const missingStart = !known?.deal.work_starts_on;
  const refusal = active
    ? (unavailable ??
      billingRefusal(
        {
          failed:
            details.isError ||
            preview.isError ||
            Boolean(known && !Array.isArray(known.commercial?.lines)),
          loading: !known || details.isFetching,
          missingStart: missingStart && !isRealCalendarDay(start),
          missingBilling:
            needsLines && (!validMonths || !preview.data || preview.isFetching),
        },
        t,
      ))
    : undefined;
  const answer = winAnswer({
    active,
    missingStart,
    start,
    needsLines,
    months: Number(months),
    model,
    total: preview.data?.contract_total_minor,
  });
  const fields = active ? (
    <WinBillingFields
      failed={details.isError || preview.isError}
      needsStart={known !== undefined && missingStart}
      needsLines={needsLines}
      onRetry={() => {
        void details.refetch();
        if (preview.isEnabled) void preview.refetch();
      }}
      draft={{ start, setStart, months, setMonths, model, setModel }}
      preview={preview.data}
    />
  ) : null;

  return {
    refusal,
    active,
    answer,
    fields,
    reset: () => {
      setStart("");
      setMonths("1");
      setModel("one_time");
    },
  };
}

function billingRefusal(
  state: Readonly<{
    failed: boolean;
    loading: boolean;
    missingStart: boolean;
    missingBilling: boolean;
  }>,
  t: ReturnType<typeof useT>,
) {
  if (state.failed) return t("deals.winCommercialFailed");
  if (state.loading) return t("deals.winCommercialLoading");
  if (state.missingStart) return t("deals.winStartRequired");
  if (state.missingBilling) return t("deals.winBillingRequired");
  return undefined;
}

type BillingDraft = Readonly<{
  start: string;
  setStart: (value: string) => void;
  months: string;
  setMonths: (value: string) => void;
  model: "one_time" | "recurring";
  setModel: (value: "one_time" | "recurring") => void;
}>;

function WinBillingFields({
  failed,
  needsStart,
  needsLines,
  onRetry,
  draft,
  preview,
}: Readonly<{
  failed: boolean;
  needsStart: boolean;
  needsLines: boolean;
  onRetry: () => void;
  draft: BillingDraft;
  preview?: components["schemas"]["WinBillingPreview"];
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { start, setStart, months, setMonths, model, setModel } = draft;
  return (
    <div className="form-stack">
      {failed && (
        <>
          <ErrorLine>{t("deals.winCommercialFailed")}</ErrorLine>
          <Button onClick={onRetry}>{t("common.retry")}</Button>
        </>
      )}
      {needsStart && (
        <Field label={t("deals.workStarts")} required>
          {(control) => (
            <DateInput
              {...control}
              value={isoOrBlank(start)}
              onChange={(event) => setStart(event.target.value)}
            />
          )}
        </Field>
      )}
      {needsLines && (
        <>
          <Field label={t("deals.winBillingMonths")} required>
            {(control) => (
              <TextInput
                {...control}
                type="number"
                min={1}
                max={1200}
                step={1}
                value={months}
                onChange={(event) => setMonths(event.target.value)}
              />
            )}
          </Field>
          <Field label={t("deals.winBillingModel")} required>
            {(control) => (
              <Select
                {...control}
                value={model}
                options={[
                  { value: "one_time", label: t("deals.winBillingOneTime") },
                  { value: "recurring", label: t("deals.winBillingMonthly") },
                ]}
                onChange={(value) =>
                  setModel(value === "recurring" ? "recurring" : "one_time")
                }
              />
            )}
          </Field>
          {preview && (
            <p className="t-caption">
              {t("deals.winBillingTotal", {
                total: formatMoney(
                  preview.contract_total_minor,
                  preview.currency,
                  locale,
                ),
              })}
              {preview.difference_minor !== 0 && (
                <>
                  {" "}
                  {t("deals.winBillingRounding", {
                    difference: formatMoney(
                      preview.difference_minor,
                      preview.currency,
                      locale,
                    ),
                  })}
                </>
              )}
            </p>
          )}
        </>
      )}
    </div>
  );
}

function winAnswer(
  input: Readonly<{
    active: boolean;
    missingStart: boolean;
    start: string;
    needsLines: boolean;
    months: number;
    model: "one_time" | "recurring";
    total?: number;
  }>,
) {
  if (!input.active) return {};
  return {
    ...(input.missingStart ? { workStartsOn: input.start } : {}),
    ...(input.needsLines
      ? {
          billingMonths: input.months,
          billingModel: input.model,
          confirmedBillingTotalMinor: input.total,
        }
      : {}),
  };
}

function commercialRefusal(
  known:
    | {
        deal: components["schemas"]["Deal"];
        commercial: components["schemas"]["DealCommercial"];
      }
    | undefined,
  t: ReturnType<typeof useT>,
): string | undefined {
  if (known?.deal.masked_fields?.includes("work_starts_on"))
    return t("record.notShown");
  if (
    !known ||
    !Array.isArray(known.commercial?.lines) ||
    known.commercial.lines.length > 0
  )
    return undefined;
  if (known.commercial.money_withheld) return t("deal.lines.withheld");
  if (known.deal.amount_minor == null || !known.deal.currency)
    return t("deals.winBillingMissingTotal");
  return undefined;
}
