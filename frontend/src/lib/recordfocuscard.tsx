// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";

export type RecordFocusCardProps = Readonly<{
  kind: "deal" | "lead" | "contact";
  id: string;
  /** `prose` prints the readings as one paragraph, with no timeline. */
  part?: "readings" | "prose";
}>;

/** The shell hosts it (`App.recordfocus.tsx`), so a surface draws a record's
 *  verbless Focus card without importing that record's feature. */
export type RecordFocusCard = (props: RecordFocusCardProps) => ReactNode;

const RecordFocusCardContext = createContext<RecordFocusCard | null>(null);

/** The hosted Focus card, or null where no shell hosts one. */
export function useRecordFocusCard(): RecordFocusCard | null {
  return useContext(RecordFocusCardContext);
}

export function RecordFocusCardProvider({
  focus,
  children,
}: Readonly<{ focus: RecordFocusCard; children: ReactNode }>) {
  return (
    <RecordFocusCardContext.Provider value={focus}>
      {children}
    </RecordFocusCardContext.Provider>
  );
}
