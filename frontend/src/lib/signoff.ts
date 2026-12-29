// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { unwrap } from "./problem";
import { useMe } from "./session";

type SignOff = components["schemas"]["EmailSignOff"];
type SignatureDraft = components["schemas"]["EmailSignatureDraft"];

// How long the words must rest before the closing's language is asked again.
const SETTLE_MS = 1500;

/**
 * The cache family every sign-off preview lives under. Saving a signature
 * invalidates the whole family; each entry is keyed by the user it was read
 * for, because it holds their signature and name.
 */
export const SIGN_OFF_QUERY = "email-sign-off";

/** The cache key of the caller's own stored signature. */
export const SIGNATURE_QUERY = "me-email-signature";

/** A closing's lines as one, for a sentence that quotes it. */
export function closingLine(text: string): string {
  return text
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .join(" ");
}

export function useSignOff(
  body: string,
  subject: string,
  draft?: SignatureDraft,
): { signOff: SignOff | undefined; stale: boolean; failed: boolean } {
  const userId = useMe().data?.user.id;
  // A settings form's unsaved values, compared by content: the form builds a
  // new object on every render.
  const draftKey = draft === undefined ? "" : JSON.stringify(draft);
  const [settled, setSettled] = useState({ body, subject, draftKey });
  useEffect(() => {
    const timer = setTimeout(
      () => setSettled({ body, subject, draftKey }),
      SETTLE_MS,
    );
    return () => clearTimeout(timer);
  }, [body, subject, draftKey]);
  const query = useQuery({
    queryKey: [
      SIGN_OFF_QUERY,
      userId,
      settled.body,
      settled.subject,
      settled.draftKey,
    ],
    queryFn: async ({ signal }) => {
      return unwrap(
        await api.POST("/emails:sign-off", {
          signal,
          body: {
            body: settled.body,
            subject: settled.subject,
            ...(settled.draftKey === ""
              ? {}
              : { draft: parseDraft(settled.draftKey) }),
          },
        }),
      );
    },
    enabled: userId !== undefined,
    // The previous answer stays while the next is asked, so the block does not
    // blink out on every pause in typing — but only the SAME user's: another
    // member's signature is never a placeholder for this one's.
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === userId ? previous : undefined,
  });
  const pending =
    settled.body !== body ||
    settled.subject !== subject ||
    settled.draftKey !== draftKey;
  return {
    signOff:
      draft !== undefined && (pending || query.isPlaceholderData)
        ? undefined
        : query.data,
    stale: pending || query.isPlaceholderData,
    failed: query.isError,
  };
}

function parseDraft(key: string): SignatureDraft {
  const parsed: SignatureDraft = JSON.parse(key);
  return parsed;
}
