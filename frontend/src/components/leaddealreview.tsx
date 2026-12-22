// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { useT } from "../i18n";
import { useDealReviewHref } from "../lib/leaddealreview";

export function LeadDealReview({
  lead,
  className,
}: Readonly<{
  lead: components["schemas"]["Lead"] | components["schemas"]["HomeLeadRow"];
  className?: string;
}>) {
  const t = useT();
  const href = useDealReviewHref(lead);
  return href ? (
    <AppLink href={href} className={className}>
      {t("lead.intent.reviewDeal")}
    </AppLink>
  ) : null;
}
