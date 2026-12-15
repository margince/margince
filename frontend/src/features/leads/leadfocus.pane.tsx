// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ErrorLine } from "../../design-system/errorline";
import { FocusCardSkeleton } from "../../design-system/focuscard";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { leadQuery } from "../../lib/lead.queries";
import { LeadFocusCard } from "./leadfocus";
import type { Lead } from "./leads";

/** The readings of the lead's Focus card, under the lead page's keys, so the
 *  two share one answer. The surface around it says the lead's state. */
export function LeadFocusPane({
  id,
  part = "readings",
}: Readonly<{ id: string; part?: "readings" | "prose" }>) {
  const read = useQuery(leadQuery(id));
  if (read.isError) return <ErrorLine error={read.error} standing />;
  if (!read.data) return <FocusCardSkeleton prose={part === "prose"} />;
  return <LeadFocusRead key={id} lead={read.data} part={part} />;
}

function LeadFocusRead({
  lead,
  part,
}: Readonly<{ lead: Lead; part: "readings" | "prose" }>) {
  const [asOf] = useState(() => new Date().toISOString());
  const thread = useRecordTimeline("lead", lead.id);
  return (
    <LeadFocusCard lead={lead} thread={thread} asOf={asOf} part={part} />
  );
}
