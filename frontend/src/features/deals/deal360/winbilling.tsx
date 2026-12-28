// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueries, useQuery } from "@tanstack/react-query";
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
import { dealFactsQuery, isBillingTerm } from "../../../lib/dealfacts";
import { unwrap } from "../../../lib/problem";
import { useDealDocuments } from "../dealfiles";
import type { PendingAdvance } from "./confirmadvance";

export function asksBilling(
  stage: PendingAdvance["toStage"] | undefined,
  start?: string | null,
  moving = false,
) {
  return (
    !start &&
    (stage?.asks_for_billing === true || (moving && stage?.semantic === "won"))
  );
}

function eligibleFile(
  { attachment: a, hidden }: components["schemas"]["DealDocument"],
  id: string,
) {
  return (
    !hidden &&
    a?.entity_type === "deal" &&
    a.entity_id === id &&
    !a.bytes_withheld &&
    a.doc_state !== "superseded" &&
    a.category !== "link" &&
    a.category !== "legal" &&
    !a.content_type?.startsWith("image/")
  );
}

function useProposal(id: string) {
  const documents = useDealDocuments(id, false, !!id);
  // Bound reads on document-heavy deals. Prefer offers and contracts in server recency order.
  const files = (documents.data?.data ?? [])
    .filter((row) => eligibleFile(row, id))
    .map((row) => row.attachment);
  const commercial = (file: (typeof files)[number]) =>
    file.category === "offer" || file.category === "contract";
  const candidates = files
    .sort((a, b) => Number(commercial(b)) - Number(commercial(a)))
    .slice(0, 3);
  const readings = useQueries({
    queries: candidates.map((file) => dealFactsQuery(file.id)),
  });
  const at = readings.findIndex(
    (r) =>
      r.isSuccess &&
      r.data?.status === "done" &&
      r.data.fields.some((f) => isBillingTerm(f.field) && f.value),
  );
  const file = candidates[at];
  const fields = readings[at]?.data?.fields ?? [];
  const value = (name: string) =>
    fields.find((f) => f.field === name)?.value?.trim() || undefined;
  const billing = value("billing_model");
  return {
    name: file?.filename,
    start: value("work_starts_on"),
    months: value("billing_months"),
    model:
      billing === "recurring" || billing === "one_time" ? billing : undefined,
  } as const;
}

function useBillingDraft(id: string) {
  const proposal = useProposal(id);
  const [startEdit, setStart] = useState<string>();
  const [monthsEdit, setMonths] = useState<string>();
  const [modelEdit, setModel] = useState<"one_time" | "recurring">();
  const start = startEdit ?? proposal.start ?? "";
  const model = modelEdit ?? proposal.model ?? "one_time";
  const months =
    model === "one_time" ? "1" : (monthsEdit ?? proposal.months ?? "1");
  return {
    proposal,
    start,
    months,
    model,
    startEdit,
    monthsEdit,
    modelEdit,
    setStart,
    setMonths,
    setModel,
  };
}

export function useWinBilling(pending: PendingAdvance | null) {
  const t = useT();
  const active = asksBilling(pending?.toStage, undefined, true);
  const id = active ? (pending?.dealId ?? "") : "";
  const draft = useBillingDraft(id);
  const { start, months, model, setStart, setMonths, setModel } = draft;
  const details = useCommercialDetails(id, active);
  const known = details.data;
  const needsLines = known?.commercial?.lines?.length === 0;
  const unavailable = commercialRefusal(known, t);
  const { preview, validMonths } = useBillingPreview(
    id,
    months,
    model,
    needsLines && !unavailable,
  );
  const missingStart = !known?.deal.work_starts_on;
  const loading = details.isPending || details.isFetching;
  const refusal = active
    ? (unavailable ??
      billingRefusal(
        {
          failed:
            details.isError ||
            preview.isError ||
            (details.isSuccess && !Array.isArray(known?.commercial?.lines)),
          loading,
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
    <>
      <ProposalNote
        draft={draft}
        needsLines={needsLines}
        missingStart={missingStart}
      />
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
    </>
  ) : null;

  return {
    refusal,
    active,
    answer,
    fields,
    reset: () => {
      setStart(undefined);
      setMonths(undefined);
      setModel(undefined);
    },
  };
}

function useCommercialDetails(id: string, active: boolean) {
  const t = useT();
  return useQuery({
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
}

function useBillingPreview(
  id: string,
  months: string,
  model: "one_time" | "recurring",
  enabled: boolean,
) {
  const t = useT();
  const validMonths =
    Number.isInteger(Number(months)) &&
    Number(months) >= 1 &&
    Number(months) <= 1200;
  const preview = useQuery({
    queryKey: ["win-billing-preview", id, months, model],
    retry: false,
    staleTime: 0,
    enabled: !!id && enabled && validMonths,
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
  return { preview, validMonths };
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
          {model === "recurring" && (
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
          )}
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
          ...(input.model === "recurring"
            ? { billingMonths: input.months }
            : {}),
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

function ProposalNote({
  draft,
  needsLines,
  missingStart,
}: Readonly<{
  draft: ReturnType<typeof useBillingDraft>;
  needsLines: boolean;
  missingStart: boolean;
}>) {
  const t = useT();
  const { proposal, startEdit, monthsEdit, modelEdit } = draft;
  const start = missingStart && startEdit === undefined;
  const months = needsLines && monthsEdit === undefined;
  const model = needsLines && modelEdit === undefined;
  if (!proposal.name) return null;
  const suggested = [
    start && proposal.start && t("deals.workStarts"),
    months && proposal.months && t("deals.winBillingMonths"),
    model && proposal.model && t("deals.winBillingModel"),
  ].filter(Boolean);
  return suggested.length ? (
    <p>
      {t("deals.proposedBilling", { name: proposal.name })}{" "}
      {suggested.join(", ")}
    </p>
  ) : null;
}
