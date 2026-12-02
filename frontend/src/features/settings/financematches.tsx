import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Button, EmptyState } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { useRowSelection } from "../../design-system/listselection";
import { ListTable } from "../../design-system/listtable";
import { PanelIntro } from "../../design-system/panel";
import { LoadMoreButton, QueryGate } from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { problemCodeOf, unwrap } from "../../lib/problem";

// Settings → Accounting: the companies suggested for the source's unlinked
// customers, by web domain or by name. Nothing links until an administrator
// ticks the suggestions and confirms them.

type FinanceCustomerMatch = components["schemas"]["FinanceCustomerMatch"];

export const MATCHES_KEY = ["finance-source", "matches"] as const;
const CUSTOMERS_KEY = ["finance-source", "customers"] as const;
// The contract's maxItems for one confirmation.
const CONFIRM_LIMIT = 100;

function useMatches(connectionId: string) {
  return useInfiniteQuery({
    queryKey: [...MATCHES_KEY, connectionId],
    initialPageParam: null as string | null,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/finance/source/matches", {
          params: { query: { cursor: pageParam ?? undefined } },
        }),
      ),
    getNextPageParam: (last) => last.page.next_cursor ?? null,
  });
}

export function MatchSuggestions({
  connectionId,
}: Readonly<{ connectionId: string }>) {
  const t = useT();
  const query = useMatches(connectionId);
  return (
    <>
      <Heading size="xsmall" as="h3">
        {t("financeSource.matches")}
      </Heading>
      <PanelIntro>{t("financeSource.matchesSub")}</PanelIntro>
      <QueryGate pendingLabel={t("financeSource.matches")} query={query}>
        {(data) => {
          const rows = data.pages.flatMap((page) => page.data);
          if (rows.length === 0 && !query.hasNextPage) {
            return (
              <EmptyState title={t("financeSource.noMatches")}>
                {t("financeSource.noMatchesBody")}
              </EmptyState>
            );
          }
          return (
            <>
              <MatchTable rows={rows} />
              <LoadMoreButton query={query} />
            </>
          );
        }}
      </QueryGate>
    </>
  );
}

function MatchTable({ rows }: Readonly<{ rows: FinanceCustomerMatch[] }>) {
  const t = useT();
  const chosen = useRowSelection({
    rows,
    keyOf: (row) => row.external_id,
    limit: CONFIRM_LIMIT,
  });
  return (
    <ListTable<FinanceCustomerMatch>
      rows={rows}
      rowKey={(row) => row.external_id}
      unit={t("financeSource.matchesUnit")}
      columns={[
        {
          key: "customer",
          header: t("financeSource.customer"),
          fixed: true,
          cell: (row) => (
            <>
              {row.display_name}
              <span className="t-caption"> · {row.external_id}</span>
            </>
          ),
        },
        {
          key: "company",
          header: t("financeSource.company"),
          cell: (row) => row.company.display_name,
        },
        {
          key: "reason",
          header: t("financeSource.matchWhy"),
          cell: (row) => (
            <Badge tone={row.reason === "domain" ? "info" : "default"}>
              {row.reason === "domain"
                ? t("financeSource.matchReason.domain", {
                    domain: row.domain ?? "",
                  })
                : t("financeSource.matchReason.name")}
            </Badge>
          ),
        },
      ]}
      selection={{
        selected: chosen.selected,
        limit: chosen.limit,
        onChange: chosen.onChange,
        label: (row) =>
          t("bulk.selectRow", {
            name: `${row.display_name} → ${row.company.display_name}`,
          }),
        bar: <ConfirmBar picked={chosen.selectedRows} onDone={chosen.clear} />,
      }}
    />
  );
}

function ConfirmBar({
  picked,
  onDone,
}: Readonly<{ picked: FinanceCustomerMatch[]; onDone: () => void }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const queryClient = useQueryClient();
  const confirm = useMutation({
    mutationFn: async (matches: FinanceCustomerMatch[]) =>
      unwrap(
        await api.POST("/finance/source/matches", {
          body: {
            matches: matches.map((match) => ({
              external_id: match.external_id,
              company_id: match.company.id,
            })),
          },
        }),
      ),
    // Linked meanwhile by someone else: both lists are read again, so the
    // reader sees which pairs are left.
    onError: async (error) => {
      if (problemCodeOf(error) === "conflict") {
        await Promise.all([
          queryClient.invalidateQueries({ queryKey: MATCHES_KEY }),
          queryClient.invalidateQueries({ queryKey: CUSTOMERS_KEY }),
        ]);
      }
    },
    onSuccess: async (linked) => {
      onDone();
      toast.show(
        plural("financeSource.matchesLinked", linked.data.length, {
          count: formatNumber(linked.data.length, locale),
        }),
      );
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: MATCHES_KEY }),
        queryClient.invalidateQueries({ queryKey: CUSTOMERS_KEY }),
      ]);
    },
  });
  return (
    <>
      <span className="t-caption">
        {plural("bulk.selected", picked.length, {
          count: formatNumber(picked.length, locale),
        })}
      </span>
      <Button
        variant="primary"
        data-testid="finance-matches-confirm"
        pending={confirm.isPending}
        onClick={() => confirm.mutate(picked)}
      >
        {t("financeSource.matchesConfirm")}
      </Button>
      {problemCodeOf(confirm.error) === "conflict" ? (
        <ErrorLine>{t("financeSource.matchesStale")}</ErrorLine>
      ) : (
        <ErrorLine error={confirm.error} />
      )}
    </>
  );
}
