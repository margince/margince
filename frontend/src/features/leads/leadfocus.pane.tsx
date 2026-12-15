// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ErrorLine } from "../../design-system/errorline";
import { FocusCardSkeleton } from "../../design-system/focuscard";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { leadQuery } from "../../lib/lead.queries";
import { leadWriteKeys } from "../../lib/leadkeys";
import { LeadFocusCard } from "./leadfocus";
import type { Lead } from "./leads";
import { useLeadPatch } from "./leads.patch";

/** The readings of the lead's Focus card, under the lead page's keys, so the
 *  two share one answer. The surface around it says the lead's state. */
export function LeadFocusPane({ id }: Readonly<{ id: string }>) {
  const read = useQuery(leadQuery(id));
  if (read.isError) return <ErrorLine error={read.error} standing />;
  if (!read.data) return <FocusCardSkeleton />;
  return <LeadFocusRead key={id} lead={read.data} />;
}

function LeadFocusRead({ lead }: Readonly<{ lead: Lead }>) {
  const queryClient = useQueryClient();
  const [asOf] = useState(() => new Date().toISOString());
  const thread = useRecordTimeline("lead", lead.id);
  const writer = useLeadPatch(lead, lead.id, () => {
    for (const key of leadWriteKeys(lead.id)) {
      void queryClient.invalidateQueries({ queryKey: key });
    }
  });
  return (
    <LeadFocusCard
      lead={lead}
      writer={writer}
      thread={thread}
      asOf={asOf}
      part="readings"
    />
  );
}
