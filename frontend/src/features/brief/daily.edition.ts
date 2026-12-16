// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, useContext, useEffect, useState } from "react";
import { readStored, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";

/** The address dial that switches the edition: `daily` or `classic`. */
export const EDITION_PARAM = "edition";

type Edition = "daily" | "classic";

const editionOf = (value: string | null | undefined): Edition | undefined =>
  value === "daily" || value === "classic" ? value : undefined;

/**
 * Whether the reader's own morning is drawn as the Daily edition. One answer
 * for Home and the drawer it opens, so the edition and its drawer variant come
 * and go together. The classic Home stays the default; `?edition=daily` turns
 * the edition on for this device until `?edition=classic` turns it off.
 */
export function useEditionChoice(): boolean {
  const [params] = useUrlParams();
  const { replaceDial } = useAddressWriters();
  const asked = editionOf(params.get(EDITION_PARAM));
  const [kept, setKept] = useState<Edition>(
    () => editionOf(readStored(STORAGE_KEYS.homeEdition)) ?? "classic",
  );
  if (asked && asked !== kept) setKept(asked);
  useEffect(() => {
    if (!asked) return;
    writeStored(STORAGE_KEYS.homeEdition, asked);
    replaceDial(EDITION_PARAM, undefined);
  }, [asked, replaceDial]);
  return (asked ?? kept) === "daily";
}

export const DailyEditionContext = createContext(false);

/** True inside the Daily edition and the drawer it opens. */
export const useDailyEdition = (): boolean => useContext(DailyEditionContext);
