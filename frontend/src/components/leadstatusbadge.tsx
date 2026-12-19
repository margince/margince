// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { StatusBadge } from "../design-system/statusbadge";
import { leadStatusLabel, leadStatusLook } from "../format/leadstatus";
import { useT } from "../i18n";

/** A lead's status as a badge in the reader's words. */
export function LeadStatusBadge({
  status,
  archived,
  colleagueTest = false,
}: Readonly<{
  status: components["schemas"]["Lead"]["status"];
  archived: boolean;
  colleagueTest?: boolean;
}>) {
  const t = useT();
  const { kind, dot } = leadStatusLook(status, archived);
  return (
    <>
      <StatusBadge kind={kind} label={t(leadStatusLabel(status))} dot={dot} />
      {colleagueTest && <LeadTestBadge />}
    </>
  );
}

/** The mark a colleague's test of the website form wears, wherever a lead's status shows. */
export function LeadTestBadge() {
  const t = useT();
  return <StatusBadge kind="neutral" label={t("lead.colleagueTest")} />;
}
