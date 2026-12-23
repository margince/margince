// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense, useState } from "react";

import { lazy } from "../i18n/lazy";
import { AuthProbeError, type AuthProbeKind } from "../lib/session";
import { sessionRefused } from "../lib/session.read";
import { AuthSplash } from "./bootsplash";
import { TrialEndedScreen } from "./trialended";

// Split off: the setup carries the QR encoder, which the sign-in surface must not download.
const ForcedMfaScreen = lazy(
  async () => ({
    default: (await import("../features/sign-in/forcedmfa")).ForcedMfaScreen,
  }),
  "essential",
);

const ForcedPasswordChangeScreen = lazy(
  async () => ({
    default: (await import("../features/sign-in/forcedpassword"))
      .ForcedPasswordChangeScreen,
  }),
  "essential",
);

type ConfinedKind = Extract<
  AuthProbeKind,
  "must-change-password" | "must-enrol-mfa"
>;

function confinementOf(error: unknown): ConfinedKind | null {
  if (!(error instanceof AuthProbeError)) return null;
  const { kind } = error;
  return kind === "must-change-password" || kind === "must-enrol-mfa"
    ? kind
    : null;
}

/**
 * The confinement the boundary shows in place of login, which would loop on
 * the same correct credentials. It is held until the account resolves it.
 * Confirming a factor lifts the refusal at once. A focus refetch would
 * otherwise swap in the app while the recovery codes are still on screen.
 */
/**
 * What the boundary makes of the session probe: the refusal it is
 * answering, and the confinement that refusal names, if any.
 *
 * The refusal is held while the probe re-asks. A query with no data returns
 * to `pending` for every refetch. This probe holds none while the reader is
 * signed out.
 *
 * Read straight, the boundary would swing between two answers on each
 * re-ask. That takes the signed-out surface down and builds a new one. Any
 * non-/me 401 starts one, and a refused password is one.
 */
export function useProbeAnswer(me: {
  data: unknown;
  error: unknown;
  isPending: boolean;
  refetch: () => Promise<unknown>;
}) {
  // The error wins over the data beside it. A refetch that fails keeps the
  // stale data and sets the error together. Two rules reading them apart
  // would each undo the other on every render.
  const [held, setHeld] = useState<unknown>(null);
  if (me.error) {
    if (me.error !== held) setHeld(me.error);
  } else if (me.data && held !== null) {
    setHeld(null);
  }
  const refusal = me.error ?? (me.isPending ? held : null);
  return { refusal, confinement: useConfinement(refusal, me.refetch) };
}

export function useConfinement(
  error: unknown,
  refetch: () => Promise<unknown>,
) {
  const probed = confinementOf(error);
  const [held, setHeld] = useState<ConfinedKind | null>(null);
  const signedOut = sessionRefused(error);
  if (probed !== null && probed !== held) setHeld(probed);
  if (signedOut && held !== null) setHeld(null);
  const kind = probed ?? (signedOut ? null : held);
  const onResolved = async () => {
    await refetch();
    setHeld(null);
  };
  return kind === null ? null : { kind, onResolved };
}

/**
 * The one screen a signed-in seat is held to, or null when it reaches the app.
 * First an account confined until it does one thing. Then a locked
 * installation, by an ended trial or a lapsed license: no screen can do its
 * work, and this one says why. A license in its read-only period locks no
 * screen: the app opens, and its banner and refused controls say why.
 */
export function lockScreen(
  confinement: ReturnType<typeof useConfinement>,
  refusal: unknown,
  me:
    | Readonly<{
        trial_ended?: boolean;
        license_lapsed?: boolean;
        license_read_only_until?: string;
      }>
    | undefined,
): ReactNode {
  if (confinement) {
    return <ConfinedAccountScreen {...confinement} />;
  }
  if (refusal !== null) {
    return null;
  }
  if (me?.license_lapsed === true && me.license_read_only_until === undefined) {
    return <TrialEndedScreen reason="license" />;
  }
  if (me?.trial_ended === true) {
    return <TrialEndedScreen reason="trial" />;
  }
  return null;
}

/** The boundary's answer to an account confined until it does one thing. */
export function ConfinedAccountScreen({
  kind,
  onResolved,
}: Readonly<{
  kind: ConfinedKind;
  onResolved: () => void;
}>) {
  if (kind === "must-change-password") {
    return (
      <Suspense fallback={<AuthSplash />}>
        <ForcedPasswordChangeScreen onChanged={onResolved} />
      </Suspense>
    );
  }
  return (
    <Suspense fallback={<AuthSplash />}>
      <ForcedMfaScreen onEnrolled={onResolved} />
    </Suspense>
  );
}
