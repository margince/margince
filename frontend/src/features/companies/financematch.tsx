import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Badge, Button } from "../../design-system/atoms";
import { DataTable } from "../../design-system/datatable";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Modal } from "../../design-system/modal";
import { QueryGate } from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { problemCodeOf, unwrap } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";

// The Finance tab of a company with no linked accounting customer gets a Match
// button. It offers the customers suggested for this company, as Settings →
// Integrations → Accounting does. Picking one links it, and the tab then waits
// for the sync that brings its invoices.

type FinanceCustomerMatch = components["schemas"]["FinanceCustomerMatch"];

export function FinanceMatchAction({
  companyId,
  onLinked,
}: Readonly<{ companyId: string; onLinked: () => void }>) {
  const t = useT();
  const canLink = useCanWrite("integrations", "update");
  const [open, setOpen] = useState(false);
  if (!canLink) {
    return null;
  }
  return (
    <>
      <div className="card-actions">
        <Button data-testid="finance-match-open" onClick={() => setOpen(true)}>
          {t("finance.match")}
        </Button>
      </div>
      {open && (
        <MatchModal
          companyId={companyId}
          onLinked={onLinked}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function MatchModal({
  companyId,
  onLinked,
  onClose,
}: Readonly<{
  companyId: string;
  onLinked: () => void;
  onClose: () => void;
}>) {
  const t = useT();
  const headingId = useId();
  const toast = useToast();
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ["finance-matches", companyId],
    queryFn: async () =>
      unwrap(
        await api.GET("/companies/{id}/finance-matches", {
          params: { path: { id: companyId } },
        }),
      ),
  });
  const link = useMutation({
    mutationFn: async (match: FinanceCustomerMatch) =>
      unwrap(
        await api.POST("/finance/source/matches", {
          body: {
            matches: [
              { external_id: match.external_id, company_id: companyId },
            ],
          },
        }),
      ),
    // Linked meanwhile by someone else: the list is read again, so the reader
    // sees what is left to pick.
    onError: async (error) => {
      if (problemCodeOf(error) === "conflict") {
        await queryClient.invalidateQueries({
          queryKey: ["finance-matches", companyId],
        });
      }
    },
    onSuccess: async () => {
      toast.show(t("finance.matchLinked"));
      onLinked();
      onClose();
      await Promise.all([
        queryClient.invalidateQueries({
          queryKey: ["finance-summary", companyId],
        }),
        queryClient.invalidateQueries({
          queryKey: ["finance-matches", companyId],
        }),
      ]);
    },
  });
  return (
    <Modal
      open
      onClose={() => {
        if (!link.isPending) onClose();
      }}
      labelledBy={headingId}
      intent="form"
    >
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {t("finance.matchTitle")}
      </Heading>
      <QueryGate pendingLabel={t("finance.matchTitle")} query={query}>
        {(data) =>
          data.data.length === 0 ? (
            <p>
              {t("finance.matchNone")}{" "}
              <AppLink
                href={routeHash(settingsHref("integrations", "accounting"))}
              >
                {t("finance.matchSettings")}
              </AppLink>
            </p>
          ) : (
            <DataTable
              label={t("finance.matchList")}
              rows={data.data}
              rowKey={(row) => row.external_id}
              columns={[
                {
                  key: "customer",
                  header: t("financeSource.customer"),
                  render: (row) => (
                    <>
                      {row.display_name}
                      <span className="t-caption"> · {row.external_id}</span>
                    </>
                  ),
                },
                {
                  key: "reason",
                  header: t("financeSource.matchWhy"),
                  render: (row) => <MatchReason match={row} />,
                },
                {
                  key: "actions",
                  header: t("financeSource.actions"),
                  headerHidden: true,
                  render: (row) => (
                    <Button
                      variant="primary"
                      data-testid={`finance-match-${row.external_id}`}
                      pending={
                        link.isPending &&
                        link.variables?.external_id === row.external_id
                      }
                      disabled={link.isPending}
                      onClick={() => link.mutate(row)}
                    >
                      {t("finance.matchLink")}
                    </Button>
                  ),
                },
              ]}
            />
          )
        }
      </QueryGate>
      {problemCodeOf(link.error) === "conflict" ? (
        <ErrorLine>{t("financeSource.matchesStale")}</ErrorLine>
      ) : (
        <ErrorLine error={link.error} />
      )}
      <div className="actions">
        <DialogCancel
          variant="ghost"
          onClose={onClose}
          disabled={link.isPending}
        >
          {t("financeSource.cancel")}
        </DialogCancel>
      </div>
    </Modal>
  );
}

function MatchReason({ match }: Readonly<{ match: FinanceCustomerMatch }>) {
  const t = useT();
  return (
    <Badge tone={match.reason === "domain" ? "info" : "default"}>
      {match.reason === "domain"
        ? t("financeSource.matchReason.domain", { domain: match.domain ?? "" })
        : t("financeSource.matchReason.name")}
    </Badge>
  );
}
