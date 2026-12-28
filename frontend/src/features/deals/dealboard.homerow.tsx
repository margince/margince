// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSay } from "../../components/dealsay";
import { DealAction } from "../../components/homedealaction";
import { FactLine } from "../../design-system/factline";
import {
  dealStateWord,
  dealWords,
  displayState,
  dueText,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useRowWords } from "../../lib/rowwords";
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
  const words = useRowWords();
  const { t } = words;
  const source = sourceFacts(row, words);
  const due = dueText(row, words);
  return (
    <span className="deal-home" data-state={displayState(row)}>
      <DealSay
        words={dealWords(row, t, words.locale)}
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
