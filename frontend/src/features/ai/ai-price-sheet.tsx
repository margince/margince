// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Disclosure, EmptyState, OptionCount } from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { PanelBody } from "../../design-system/panel";
import { QueryStates } from "../../design-system/querystates";
import { forReader } from "../../format/collate";
import { formatDate, formatUsdPerMTok } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { providerName } from "../../lib/ai-provider-names";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { isPricedProvider } from "./rate-manual";
import "./ai-prices.css";

type AiModelRate = components["schemas"]["AiModelRate"];

/**
 * The prices in force, one fold per provider, inside the model prices panel
 * on AI models. The caller holds the read grant and the verbs that write.
 */
export function ModelPriceSheet({
  shown,
}: Readonly<{ shown: (provider: string) => boolean }>) {
  const t = useT();
  const query = useQuery({
    queryKey: ["ai-model-rates"],
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/ai-model-rates", {
          params: { query: {} },
        }),
      );
      return data.data;
    },
  });
  const priced = query.data?.filter(
    (row) => isPricedProvider(row.provider) && shown(row.provider),
  );
  return (
    <PanelBody>
      {query.data === undefined && (
        <QueryStates
          query={query}
          pendingLabel={t("settings.rates.modelTableLabel")}
        >
          {null}
        </QueryStates>
      )}
      {priced?.length === 0 && (
        <EmptyState>{t("settings.rates.modelEmpty")}</EmptyState>
      )}
      {priced && priced.length > 0 && <ModelPriceGroups rows={priced} />}
    </PanelBody>
  );
}

function ModelPriceGroups({
  rows,
}: Readonly<{ rows: readonly AiModelRate[] }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const groups = new Map<string, AiModelRate[]>();
  for (const row of rows) {
    groups.set(row.provider, [...(groups.get(row.provider) ?? []), row]);
  }
  const named = [...groups]
    .map(([provider, prices]) => ({
      provider,
      name: providerName(provider, t),
      prices,
    }))
    .sort((a, b) => forReader(a.name, b.name, locale));
  const price = (
    key: string,
    header: string,
    pick: (row: AiModelRate) => string,
  ): DataTableColumn<AiModelRate> => ({
    key,
    header,
    align: "end",
    render: (row) => formatUsdPerMTok(pick(row), locale),
  });
  const columns: DataTableColumn<AiModelRate>[] = [
    {
      key: "model",
      header: t("settings.rates.colModel"),
      grow: true,
      render: (row) => <code>{row.model_id}</code>,
    },
    price("in", t("settings.rates.colIn"), (row) => row.input_per_mtok),
    price("out", t("settings.rates.colOut"), (row) => row.output_per_mtok),
    price(
      "cacheRead",
      t("settings.rates.colCacheReadShort"),
      (row) => row.cache_read_per_mtok,
    ),
    price(
      "cacheWrite",
      t("settings.rates.colCacheWriteShort"),
      (row) => row.cache_write_per_mtok,
    ),
    {
      key: "effective",
      header: t("settings.rates.colEffective"),
      render: (row) => formatDate(row.effective_date, locale, readerZone),
    },
  ];
  // Multi-open: a reader compares one provider's prices with another's.
  return named.map((group) => (
    <Disclosure
      key={group.provider}
      summary={
        <span className="ai-price-group">
          {group.name}
          <OptionCount count={group.prices.length} />
        </span>
      }
    >
      <DataTable<AiModelRate>
        stickyFirst
        label={t("settings.rates.modelGroupLabel", { provider: group.name })}
        rows={group.prices}
        rowKey={(row) => `${row.model_id}/${row.effective_date}`}
        rowTestId={(row) =>
          `price-${group.provider}-${row.model_id}-${row.effective_date}`
        }
        columns={columns}
      />
    </Disclosure>
  ));
}
