// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { api } from "../api/client";
import { ifMatch, requireVersion } from "../api/version";
import { claimRecord } from "./claimrecord";
import { unwrap } from "./problem";

/** The records a website form's team keeps or hands on. */
export type HandedRecordType = "lead" | "contact";

export type HandedRecord = Readonly<{
  id: string;
  version?: number;
  owner_id?: string | null;
  writable?: boolean;
}>;

/** Reads the record as it is now, with whoever owns it. */
export async function readHandedRecord(
  type: HandedRecordType,
  id: string,
  signal?: AbortSignal,
): Promise<HandedRecord> {
  const request = { signal, params: { path: { id } } };
  return type === "lead"
    ? unwrap(await api.GET("/leads/{id}", request))
    : unwrap(await api.GET("/contacts/{id}", request));
}

/**
 * Gives the record to a colleague, or to the reader themselves. Only the
 * version the reader saw is written, so the slower of two colleagues is refused.
 */
export async function assignRecord(
  type: HandedRecordType,
  record: HandedRecord,
  ownerId: string,
  meId: string | undefined,
): Promise<void> {
  if (!record.owner_id && ownerId === meId) {
    await claimRecord(type, record.id, record.version);
    return;
  }
  if (type === "lead") {
    unwrap(
      await api.PATCH("/leads/{id}", {
        params: {
          path: { id: record.id },
          ...ifMatch(requireVersion(record.version)),
        },
        body: { owner_id: ownerId },
      }),
    );
    return;
  }
  // Only its owner may hand a contact on, so an unowned one is taken first.
  const version = record.owner_id
    ? record.version
    : (await claimRecord(type, record.id, record.version)).version;
  unwrap(
    await api.PATCH("/contacts/{id}", {
      params: {
        path: { id: record.id },
        ...ifMatch(requireVersion(version)),
      },
      body: { owner_id: ownerId },
    }),
  );
}
