// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type VoiceProfileVersion = components["schemas"]["VoiceProfileVersion"];

// profile_json and stats_json are free-form JSON on the wire. A missing or
// malformed section reads as absent, never as a crash or an invented value.
function asRecord(value: unknown): Record<string, unknown> | null {
  if (typeof value === "object" && value !== null && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  return null;
}

function asString(value: unknown): string | null {
  return typeof value === "string" && value.trim() !== "" ? value : null;
}

function asNumber(value: unknown): number | null {
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

function asStringList(value: unknown): string[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const out: string[] = [];
  for (const item of value) {
    const text = asString(item);
    if (text) {
      out.push(text);
    }
  }
  return out;
}

export type VoiceSignatureMove = { move: string; quote: string };
export type VoiceSampleDraft = {
  subject: string;
  body: string;
  score: number | null;
};

export type VoiceInsightsData = {
  identity: string | null;
  thinking: string | null;
  obsessions: string[];
  moves: VoiceSignatureMove[];
  avoid: string[];
  sampleDrafts: VoiceSampleDraft[];
  nextBest: string | null;
  nextBestKey: string | null;
  nextBestWords: number | null;
  words: number | null;
  meanSentence: number | null;
  sources: number | null;
  modelName: string | null;
};

function parseMoves(value: unknown): VoiceSignatureMove[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const moves: VoiceSignatureMove[] = [];
  for (const raw of value) {
    const record = asRecord(raw);
    const move = asString(record?.move);
    const quote = asString(record?.quote);
    if (move && quote) {
      moves.push({ move, quote });
    }
  }
  return moves;
}

function parseSampleDrafts(value: unknown): VoiceSampleDraft[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const drafts: VoiceSampleDraft[] = [];
  for (const raw of value) {
    const record = asRecord(raw);
    const body = asString(record?.body);
    if (body) {
      drafts.push({
        subject: asString(record?.subject) ?? "",
        body,
        score: asNumber(record?.voice_score),
      });
    }
  }
  return drafts;
}

/** What one active or candidate version says about the writer's voice. */
export function parseVoiceInsights(
  version: VoiceProfileVersion,
): VoiceInsightsData {
  const profileJSON = asRecord(version.profile_json) ?? {};
  const statsJSON = asRecord(version.stats_json) ?? {};
  const inference = asRecord(profileJSON.inference) ?? {};
  const guidance = asRecord(profileJSON.guidance) ?? {};
  const moves = parseMoves(inference.signature_moves);
  const sampleDrafts = parseSampleDrafts(profileJSON.sample_drafts);
  return {
    identity: asString(inference.identity_summary),
    thinking: asString(inference.thinking_pattern),
    obsessions: asStringList(inference.observed_obsessions),
    moves,
    avoid: asStringList(inference.avoid),
    sampleDrafts,
    nextBest: asString(guidance.next_best),
    nextBestKey: asString(guidance.next_best_key),
    nextBestWords: asNumber(guidance.next_best_words),
    words: asNumber(statsJSON.word_count),
    meanSentence: asNumber(statsJSON.mean_sentence_words),
    sources: asNumber(statsJSON.sample_count),
    modelName: asString(version.model_name),
  };
}
