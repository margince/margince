// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useLocale, useT } from "../../i18n";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { dealClocks } from "./dealclockwords";
import "./homedealclocks.css";

/**
 * The buyer's clock and the seller's, beside the call button. One clock reads as
 * nothing here, because the due time already says it. An unknown buyer zone is
 * said, so a seller does not call at the wrong hour on a guess.
 */
export function DealClocks({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const clocks = dealClocks(row, { locale, zone });
  if (clocks.kind === "none") return null;
  return (
    <p className="home-row-clocks t-caption">
      {clocks.kind === "two" ? clocks.text : t("home.clocks.unknown")}
    </p>
  );
}
