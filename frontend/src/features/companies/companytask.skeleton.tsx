// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Skeleton } from "../../design-system/atoms";
import { WorkGroup, WorkRow } from "../../design-system/workrow";
import { useT } from "../../i18n";

const ROW_WIDTHS = ["46%", "58%", "39%", "52%"] as const;

/** The Tasks tab while its tasks load, in the shape of the rows to come. */
export function CompanyTaskSkeleton() {
  const t = useT();
  return (
    <div role="status" aria-busy="true">
      <span className="sr-only">{t("state.loading")}</span>
      <div aria-hidden="true">
        <WorkGroup>
          {ROW_WIDTHS.map((width) => (
            <WorkRow
              key={width}
              title={<Skeleton inline width={width} />}
              detail={<Skeleton inline width="28%" height={12} />}
            />
          ))}
        </WorkGroup>
      </div>
    </div>
  );
}
