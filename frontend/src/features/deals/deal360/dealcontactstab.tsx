// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../../api/schema";
import { useT } from "../../../i18n";
import { useCanWriteRecord } from "../../../lib/capability";
import { dealRoleLabel } from "../../../lib/recordlabels";
import type { useDealCoverage } from "../../../lib/usedealcoverage";
import { DealCommitteeCard } from "./dealcommitteecard";

type Deal = components["schemas"]["Deal"];

/** The deal's contacts: the Committee card, on the tab that holds nothing else. */
export function DealContactsTab({
  deal,
  coverage,
  refusedReasonId,
}: Readonly<{
  deal: Deal;
  coverage: ReturnType<typeof useDealCoverage>;
  refusedReasonId?: string;
}>) {
  const t = useT();
  const canWrite = useCanWriteRecord("deal", deal);
  return (
    <DealCommitteeCard
      dealId={deal.id}
      companyId={deal.company_id}
      ownerId={deal.owner_id}
      coverage={coverage.coverage}
      withheld={coverage.withheld}
      pending={coverage.pending}
      refusedReasonId={refusedReasonId}
      canWrite={canWrite}
      roleLabel={(role) => dealRoleLabel(role, t)}
    />
  );
}
