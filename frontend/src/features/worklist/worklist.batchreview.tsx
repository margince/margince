// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A group row's way in, drawn in the detail pane. The queue row draws the same
// verb and picks its target through the same batchReview.

import { useState } from "react";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { navigate } from "../../lib/router";
import { worklistViewTarget } from "../../lib/worklistrouting";
import { batchReview } from "./worklist.destinations";
import { DomainReview } from "./worklist.domainreview";
import type { WorklistItem } from "./worklist.queries";

export function BatchReviewButton({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const [domains, setDomains] = useState(false);
  const review = batchReview(item);
  return (
    <>
      <Button
        onClick={() => {
          if (review.kind === "domains") {
            setDomains(true);
            return;
          }
          const target = worklistViewTarget(review.view);
          navigate(target.route, target.params);
        }}
      >
        {t("worklist.verb.review_batch")}
      </Button>
      {domains && <DomainReview onClose={() => setDomains(false)} />}
    </>
  );
}
