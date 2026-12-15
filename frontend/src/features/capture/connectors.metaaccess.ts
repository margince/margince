// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { useT } from "../../i18n";

/** Where a WhatsApp number's Meta access stands. Only a number connected with
 *  Meta has `tokenWarnsAt`; the server sets it, so the window lives there. */
export type MetaAccess = "lasting" | "ending" | "ended";

type MetaToken = Readonly<{
  tokenExpiresAt?: string | null;
  tokenWarnsAt?: string | null;
}>;

export function metaAccess(account: MetaToken, now: number): MetaAccess {
  if (!account.tokenWarnsAt || !account.tokenExpiresAt) return "lasting";
  if (now >= Date.parse(account.tokenExpiresAt)) return "ended";
  return now >= Date.parse(account.tokenWarnsAt) ? "ending" : "lasting";
}

/** The sentence that names the day Meta ends a number's access, once the
 *  number warns of it, with Connect with Meta again as the fix. */
export function metaAccessReason(
  account: MetaToken,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  now: number,
): string | null {
  const access = metaAccess(account, now);
  if (access === "lasting" || !account.tokenExpiresAt) return null;
  return t(
    access === "ended"
      ? "connectors.whatsapp.accessEndedReason"
      : "connectors.whatsapp.accessEndingReason",
    { date: date(account.tokenExpiresAt) },
  );
}

/** Until when Meta accepts a number's token, while no warning names it. */
export function metaAccessTimes(
  account: MetaToken,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  now: number,
): string[] {
  if (!account.tokenWarnsAt || !account.tokenExpiresAt) return [];
  if (metaAccess(account, now) !== "lasting") return [];
  return [
    t("connectors.whatsapp.accessUntil", {
      date: date(account.tokenExpiresAt),
    }),
  ];
}
