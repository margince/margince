// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** The code of an admin act the server refused because this session last
 *  proved its member too long ago. */
export const RECENT_SIGN_IN_REQUIRED = "recent_sign_in_required";

/** Asks the member to prove who they are; resolves true once they did. */
export type ReauthenticationPrompt = () => Promise<boolean>;

let prompt: ReauthenticationPrompt | null = null;
// Two refused calls at once share one prompt, so the member answers once.
let asking: Promise<boolean> | null = null;

/** Registers the prompt the shell draws; returns its removal. */
export function onReauthentication(next: ReauthenticationPrompt): () => void {
  prompt = next;
  return () => {
    if (prompt === next) prompt = null;
  };
}

/** Asks for a new proof, or resolves false when no prompt is drawn. */
export function reauthenticate(): Promise<boolean> {
  if (prompt === null) return Promise.resolve(false);
  asking ??= prompt().finally(() => {
    asking = null;
  });
  return asking;
}

/** Whether response refuses an act until the member proves who they are. */
export async function asksForRecentSignIn(
  response: Response,
): Promise<boolean> {
  if (response.status !== 403) return false;
  try {
    const body: unknown = await response.clone().json();
    return (
      typeof body === "object" &&
      body !== null &&
      "code" in body &&
      body.code === RECENT_SIGN_IN_REQUIRED
    );
  } catch {
    // A 403 with no JSON body is some other refusal.
    return false;
  }
}
