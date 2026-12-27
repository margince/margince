// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { WorkDetailHead } from "../../components/workdetail";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { colleagueNotes, dealStateWord } from "../../lib/homedealrow";
import { dealText } from "../../lib/reviewcopy";
import { useRowWords } from "../../lib/rowwords";
import type { LiveEntry, Pinned } from "./home.pinned";
import { leadSentence } from "./homeleadrow";

/**
 * The buyer of a call or a draft whose row was settled elsewhere meanwhile. It
 * keeps the name and the request the seller started on, and says what the row
 * reads now.
 */
export function HomePinnedFocus({
  pinned,
  live,
}: Readonly<{ pinned: Pinned; live: LiveEntry }>) {
  const words = useRowWords();
  const { t } = words;
  const reads =
    live?.kind === "deal"
      ? dealText(live.deal, words.locale) || dealStateWord(live.deal, t)
      : live && leadSentence(live.lead, t, words.locale);
  const notes = live?.kind === "deal" ? colleagueNotes(live.deal, words) : [];
  return (
    <>
      <WorkDetailHead above={pinned.contact} title={pinned.target.name} />
      <VoiceBlock>
        <Voice kind="insight">{pinned.said}</Voice>
      </VoiceBlock>
      <div className="work-detail-captions" role="status">
        <p className="home-row-held">
          {reads
            ? t("home.pinned.changed", { now: reads })
            : t("home.pinned.gone")}
        </p>
        {notes.map((note) => (
          <p key={note.text} className="t-caption">
            {note.text}
          </p>
        ))}
      </div>
    </>
  );
}
