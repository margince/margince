// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";

import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { Badge, Button } from "../../../design-system/atoms";
import { ErrorLine } from "../../../design-system/errorline";
import { Package } from "../../../design-system/icons";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
  OverviewText,
} from "../../../design-system/overviewcard";
import { formatMoneyOrAbsent, formatNumber } from "../../../format/format";
import { type Translator, useLocale, useT } from "../../../i18n";
import { problemStatus, unwrap } from "../../../lib/problem";
import { useUrlParams } from "../../../lib/urlstate";
import { DealLinesEditor } from "./deallines";
import {
  type DealCommercial,
  DealLinesTotal,
  useDealLines,
} from "./deallinestotal";

type DealProduct = components["schemas"]["DealProduct"];
type DealProductList = components["schemas"]["DealProductListResponse"];

export const dealProductsKey = (dealId: string) =>
  ["deal-products", dealId] as const;

function dealProductsQuery(dealId: string, t: Translator) {
  return {
    queryKey: dealProductsKey(dealId),
    queryFn: async (): Promise<DealProductList> =>
      unwrap(
        await api.GET("/deals/{id}/products", {
          params: { path: { id: dealId } },
        }),
        t,
      ),
  };
}

/**
 * The products a deal sells. A deal priced from its own lines shows them, with
 * the value they add up to, and edits them in the line editor. Any other deal
 * shows the split an accepted offer or a writer set, and may start pricing
 * from lines.
 */
export function DealProductsCard({
  dealId,
  typedAmount,
  refusedReasonId,
  canWrite,
}: Readonly<{
  dealId: string;
  // The value a human typed on the deal, as the reader sees it, or null.
  typedAmount: string | null;
  // The page's sentence about why the deal takes no changes, when it does not.
  refusedReasonId?: string;
  // Whether this reader may write the deal. One who may not is offered no edit.
  canWrite: boolean;
}>) {
  const t = useT();

  const query = useQuery(dealProductsQuery(dealId, t));
  const lines = useDealLines(dealId);
  const [params, replaceParams] = useUrlParams();
  const requested = params.get("edit") === "products";
  const [editing, setEditing] = useState(requested);
  const [lastRequest, rememberRequest] = useState(requested);
  if (requested !== lastRequest) {
    rememberRequest(requested);
    if (requested) setEditing(true);
  }
  useEffect(() => {
    if (!requested) return;
    const next = new Map(params);
    next.delete("edit");
    replaceParams(next);
  }, [requested, params, replaceParams]);
  const title = t("deal.products.title");
  const readError = query.error ?? lines.error;
  if (readError) {
    return <ProductsReadFailed title={title} error={readError} />;
  }
  if (!query.data || lines.isPending) {
    return <OverviewCard title={title} />;
  }
  const state = lines.data;
  const linesMode = state?.mode === "lines";
  return (
    <>
      <OverviewCard
        title={title}
        action={
          canWrite && (
            <Button
              variant="link"
              reasonId={refusedReasonId}
              reason={linesRefusal(state, refusedReasonId, t)}
              onClick={() => setEditing(true)}
            >
              {t("deal.lines.edit")}
            </Button>
          )
        }
        glyph={Package}
        empty={linesMode ? undefined : t("deal.products.empty")}
        foot={linesMode ? <DealLinesTotal state={state} /> : undefined}
      >
        {linesMode
          ? state.lines.length > 0 && <DealLineRows state={state} />
          : query.data.data.length > 0 && (
              <AllocationRows rows={query.data.data} />
            )}
      </OverviewCard>
      {editing && state?.writable && canWrite && !refusedReasonId && (
        <DealLinesEditor
          dealId={dealId}
          state={state}
          products={query.data.data}
          typedAmount={typedAmount}
          onClose={() => setEditing(false)}
        />
      )}
    </>
  );
}

function ProductsReadFailed({
  title,
  error,
}: Readonly<{ title: string; error: Error }>) {
  const t = useT();
  return (
    <OverviewCard title={title}>
      {problemStatus(error) === 403 ? (
        <OverviewText>{t("deal.products.denied")}</OverviewText>
      ) : (
        <ErrorLine error={error} standing />
      )}
    </OverviewCard>
  );
}

// Why the lines take no change, when the page itself takes changes.
function linesRefusal(
  state: DealCommercial | undefined,
  refusedReasonId: string | undefined,
  t: Translator,
): string | undefined {
  return refusedReasonId || state?.writable
    ? undefined
    : t("deal.lines.notWritable");
}

function DealLineRows({ state }: Readonly<{ state: DealCommercial }>) {
  const { locale } = useLocale();
  return (
    <OverviewList>
      {state.lines.map((line) => (
        <OverviewRow
          key={line.id}
          title={line.description}
          sub={
            line.quantity == null
              ? undefined
              : `${formatNumber(line.quantity, locale)} ${line.unit}`
          }
          right={formatMoneyOrAbsent(
            line.committed_net_minor,
            line.currency,
            locale,
          )}
        />
      ))}
    </OverviewList>
  );
}

function AllocationRows({ rows }: Readonly<{ rows: readonly DealProduct[] }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <OverviewList>
      {rows.map((row) => (
        <OverviewRow
          key={row.product_id}
          title={row.product_name}
          sub={formatMoneyOrAbsent(row.amount_minor, row.currency, locale)}
          right={
            <Badge>
              {row.source === "offer"
                ? t("deal.products.fromOffer")
                : t("deal.products.setByHand")}
            </Badge>
          }
        />
      ))}
    </OverviewList>
  );
}
