// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useMemo } from "react";
import { useNow } from "../../format/now";
import { dayInZone } from "../../format/timezone";
import { useMe } from "../../lib/session";
import { type KeyFamily, readStored, writeStored } from "../../lib/storage";
import { useViewerZone } from "../../lib/viewerzone";

/**
 * Whether this reader opened this edition before, so the full nameplate prints
 * once per edition. While loading, an edition stored today stands in for it.
 */
export function useEditionSeen(
  family: KeyFamily,
  edition: string | undefined,
): boolean {
  const user = useMe().data?.user?.id;
  const zone = useViewerZone();
  const now = useNow(60_000);
  // Read once per edition, before the effect below records it.
  // biome-ignore lint/correctness/useExhaustiveDependencies: a new edition is what asks for a second read
  const stored = useMemo(
    () => (user ? readStored({ family, member: user }) : null),
    [family, user, edition],
  );
  useEffect(() => {
    if (user && edition) writeStored({ family, member: user }, edition);
  }, [family, user, edition]);
  if (!stored) return false;
  if (edition) return stored === edition;
  return dayInZone(Date.parse(stored), zone) === dayInZone(now, zone);
}
