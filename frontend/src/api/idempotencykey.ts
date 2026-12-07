import { useCallback, useState } from "react";
import { problemCodeOf, problemStatus } from "../lib/problem";
import { keyedIntents } from "./intentkeys";

// One key per create attempt, kept across retries and renewed once the record
// exists. A repeated press then reaches the server as the same request, which
// answers the first result and makes no second record. `renew` returns the new
// key, so a handler can send it before the state update renders.
export function useIdempotencyKey(): { key: string; renew: () => string } {
  const [key, setKey] = useState(() => crypto.randomUUID());
  const renew = useCallback(() => {
    const next = crypto.randomUUID();
    setKey(next);
    return next;
  }, []);
  return { key, renew };
}

// The answers after which a key is spent. A 5xx, a thrown fetch or a claim
// still in flight may have left the request running, so its key is kept.
function settled(status: number, code: unknown): boolean {
  return status < 500 && code !== "idempotency_key_in_progress";
}

// keySpentBy reports a failed request whose key is spent: the server answered
// it, so the key could only replay or refuse that answer. A thrown fetch has
// no answer and keeps its key, as settled keeps a 5xx's.
export function keySpentBy(error: unknown): boolean {
  const status = problemStatus(error);
  return status > 0 && settled(status, problemCodeOf(error));
}

// Keys for send intents, one per request body: see keyedIntents.
export type IntentKeys = <T extends { response: Response; error?: unknown }>(
  intent: unknown,
  call: (key: string) => Promise<T>,
) => Promise<T>;

export function intentKeys(limit = 16): IntentKeys {
  return keyedIntents(
    (result: { response: Response; error?: unknown }) =>
      settled(
        result.response.status,
        (result.error as { code?: unknown } | undefined)?.code,
      ),
    limit,
  ) as IntentKeys;
}
