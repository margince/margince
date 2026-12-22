// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { LeadScoreMark } from "../../components/leadscoremark";
import { useT } from "../../i18n";
import { leadKey } from "../../lib/leadkeys";
import { unwrap } from "../../lib/problem";

export function useHomeLead(id: string, enabled: boolean) {
  return useQuery({
    queryKey: leadKey(id),
    queryFn: async () =>
      unwrap(await api.GET("/leads/{id}", { params: { path: { id } } })),
    enabled,
  });
}

// Home carries the total only. Never pair it with a different revision's score.
export function HomeLeadScore({
  lead,
}: Readonly<{ lead: { id: string; score: number } }>) {
  const t = useT();
  const [active, setActive] = useState(false);
  const detail = useHomeLead(lead.id, active);
  const current = detail.data?.score === lead.score ? detail.data : undefined;
  return (
    <span
      onPointerEnter={() => setActive(true)}
      onPointerLeave={() => setActive(false)}
    >
      <LeadScoreMark
        lead={current ?? lead}
        pendingReason={
          current
            ? undefined
            : detail.isPending
              ? t("lead.scoreLoading")
              : t("lead.scoreUnavailable")
        }
      />
    </span>
  );
}
