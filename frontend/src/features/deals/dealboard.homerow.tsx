// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealAction } from "../../components/homedealaction";
import { Voice } from "../../design-system/voice";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import {
  dealSentence,
  dealStateWord,
  displayState,
  dueText,
  type RowWords,
  sourceText,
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
  const facts = [sourceText(row, words), dueText(row, words)].filter(
    (line): line is string => !!line,
  );
  return (
    <span className="deal-home" data-state={displayState(row)}>
      {dealSentence(row, t) && (
        <span className="deal-home-say">
          <Voice as="span" kind="insight" wide>
            {dealSentence(row, t)}
          </Voice>
        </span>
      )}
      {/* The state leads the small print, so a column scans by it. */}
      <span className="deal-home-meta">
        <span className="deal-home-state">{dealStateWord(row, t)}</span>
        {facts.map((line) => (
          <span key={line} className="deal-home-fact">
            {line}
          </span>
        ))}
      </span>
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
