// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The room brief: what the room's buyers did and what is waiting on the rep.
// It is written from the participants, documents and threads the tab draws,
// and every sentence names what it was written from.

import { useQuery } from "@tanstack/react-query";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { WrittenBy } from "../../../components/citations.list";
import { AiPending } from "../../../design-system/aipending";
import { AiReveal } from "../../../design-system/aireveal";
import { ContactLink } from "../../../design-system/contactlink";
import { Panel, PanelBody } from "../../../design-system/panel";
import { Voice } from "../../../design-system/voice";
import { VoiceBlock } from "../../../design-system/voiceblock";
import { useT } from "../../../i18n";
import { ROOM_BRIEF_PREFIX } from "../../../lib/dealroom.keys";
import { unwrap } from "../../../lib/problem";
import { writtenByRule } from "../../../lib/writtenby";
import { useParticipants } from "../dealroomaccess";
import { useRoomThreads } from "../dealroomconversation";
import { useRoomDocuments } from "../dealroomdocuments";
import "./dealroomtab.css";

type DealRoomBrief = components["schemas"]["DealRoomBrief"];
type Sentence = DealRoomBrief["sentences"][number];
type Evidence = components["schemas"]["DealRoomBriefEvidence"];

// A model writes the brief on each read, so a window focus does not read it
// again. A minute is as fresh as a reader can tell.
const BRIEF_STALE_MS = 60_000;

export function useRoomBrief(roomId: string) {
  const t = useT();
  return useQuery({
    queryKey: [...ROOM_BRIEF_PREFIX, roomId],
    staleTime: BRIEF_STALE_MS,
    refetchOnWindowFocus: false,
    queryFn: async () => {
      return unwrap(
        await api.GET("/deal-rooms/{id}/brief", {
          params: { path: { id: roomId } },
        }),
        t,
      );
    },
  });
}

/**
 * The brief as an AI panel. It draws nothing for a room with nothing to say,
 * or when the brief cannot be read. The records it sums up are on the tab
 * beside it either way.
 */
export function RoomBrief({
  roomId,
  dealId,
}: Readonly<{ roomId: string; dealId: string }>) {
  const t = useT();
  const brief = useRoomBrief(roomId);
  const sentences = brief.data?.sentences ?? [];
  if (brief.isError || (brief.isSuccess && sentences.length === 0)) {
    return null;
  }
  return (
    <Panel
      title={t("roomtab.brief.title")}
      tone={brief.data?.generated_by === "model" ? "ai" : undefined}
      // The model's own text opens with a bubble that says so.
      footer={
        writtenByRule(brief.data?.generated_by) && brief.data ? (
          <WrittenBy by={brief.data.generated_by} />
        ) : null
      }
    >
      <PanelBody>
        {brief.data ? (
          <BriefSentences roomId={roomId} dealId={dealId} brief={brief.data} />
        ) : (
          <AiPending label={t("roomtab.brief.pending")} lines={2} />
        )}
      </PanelBody>
    </Panel>
  );
}

export function BriefSentences({
  roomId,
  dealId,
  brief,
}: Readonly<{ roomId: string; dealId: string; brief: DealRoomBrief }>) {
  const t = useT();
  const { settled, nameOf, addressOf } = useEvidenceNames(roomId);
  // A sentence never shows without the line that says where it came from, so
  // the brief waits for the reads that name its sources.
  if (!settled) {
    return <AiPending label={t("roomtab.brief.pending")} lines={2} />;
  }
  const quiet = writtenByRule(brief.generated_by);
  const list = (
    <ul className="roombrief">
      {brief.sentences.map((sentence, index) => {
        const sources = sentence.evidence.map(
          (evidence) => nameOf(evidence) ?? t("roomtab.brief.unknownSource"),
        );
        const address = offersEmail(sentence)
          ? addressee(sentence, addressOf)
          : undefined;
        return (
          <li key={sentence.text}>
            <VoiceBlock
              meta={t("roomtab.brief.from", {
                sources: [...new Set(sources)].join(", "),
              })}
            >
              <Voice kind="summary" follows={index > 0} quiet={quiet}>
                {sentence.text}
              </Voice>
            </VoiceBlock>
            {address !== undefined && (
              <ContactLink
                kind="email"
                appearance="button"
                label={t("compose.draftEmail")}
                record={{ entityType: "deal", entityId: dealId }}
                address={address}
                draft={{
                  label: t("compose.draftEmail"),
                  intent: sentence.text,
                }}
              />
            )}
          </li>
        );
      })}
    </ul>
  );
  return (
    <AiReveal
      text={
        brief.generated_by === "model"
          ? brief.sentences.map((sentence) => sentence.text).join("\n")
          : undefined
      }
    >
      {list}
    </AiReveal>
  );
}

// The contract allows the verb on a recommendation only; anything else is
// read as no verb.
function offersEmail(sentence: Sentence): boolean {
  return sentence.nature === "recommendation" && sentence.action === "email";
}

// The buyer an email recommendation writes to. A sentence that cites more
// than one buyer names no single recipient, so it offers no draft. A buyer
// whose access was taken back has no address.
function addressee(
  sentence: Sentence,
  addressOf: (participantId: string) => string | undefined,
): string | undefined {
  const [buyer, ...others] = [
    ...new Set(
      sentence.evidence
        .filter((evidence) => evidence.entity_type === "participant")
        .map((evidence) => evidence.entity_id),
    ),
  ];
  return buyer !== undefined && others.length === 0
    ? addressOf(buyer)
    : undefined;
}

// What a citation names, read from the queries the tab already holds. So the
// brief costs no request of its own to say where it came from.
function useEvidenceNames(roomId: string) {
  const t = useT();
  const participantsRead = useParticipants(roomId);
  const documentsRead = useRoomDocuments(roomId);
  const threadsRead = useRoomThreads(roomId);
  const participants = participantsRead.data?.data ?? [];
  const documents = documentsRead.data?.data ?? [];
  const threads = threadsRead.data?.data ?? [];
  const names = new Map<string, string>();
  const addresses = new Map<string, string>();
  for (const p of participants) {
    names.set(`participant:${p.id}`, p.full_name);
    if (!p.revoked_at) addresses.set(p.id, p.email);
  }
  for (const doc of documents) {
    names.set(`document:${doc.id}`, doc.title);
  }
  const titles = new Map(documents.map((doc) => [doc.id, doc.title]));
  for (const thread of threads) {
    const about = thread.document_id
      ? titles.get(thread.document_id)
      : undefined;
    names.set(
      `thread:${thread.id}`,
      about
        ? t("threads.about", { title: about })
        : t("roomtab.brief.roomThread"),
    );
  }
  return {
    // Settled once each read answered or failed; a failed read leaves its
    // citations to the generic source label rather than holding the brief.
    settled: [participantsRead, documentsRead, threadsRead].every(
      (read) => !read.isPending,
    ),
    nameOf: (evidence: Evidence) =>
      names.get(`${evidence.entity_type}:${evidence.entity_id}`),
    addressOf: (participantId: string) => addresses.get(participantId),
  };
}
