// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSay } from "../../components/dealsay";
import { DealAction } from "../../components/homedealaction";
import { FactLine } from "../../design-system/factline";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import {
  dealStateWord,
  dealWords,
  displayState,
  dueText,
  type RowWords,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { openTaskOnHome } from "./dealstatus";
import "./dealboard.homerow.css";

/**
 * A pipeline card's recommendation: the state, sentence, source, labelled due
 * time and main action of Home's row for the deal. Every string comes from the
 * helpers Home draws its own row with, so the card cannot word it another way.
 * The row carries no amount here: the card's figure is the deal list's, which
 * holds the reader's field mask.
 */
export function BoardHomeRow({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words: RowWords = { t, locale, zone, now };
  const source = sourceFacts(row, words);
  const due = dueText(row, words);
  return (
    <span className="deal-home" data-state={displayState(row)}>
      <DealSay
        words={dealWords(row, t)}
        inline
        meta={
          // The state leads the small print, so a column scans by it.
          <span className="deal-home-meta">
            <span className="deal-home-state">{dealStateWord(row, t)}</span>
            <FactLine facts={source} />
            {due && <span>{due}</span>}
          </span>
        }
      />
      <span className="deal-home-action">
        <DealAction
          row={row}
          onOpen={() => undefined}
          onOpenTask={openTaskOnHome}
        />
      </span>
    </span>
  );
}
