import { useMemo } from "react";

/** The contact names a contact's own page already holds, by id. A contact the
 *  read does not name is left out: the faces and the brief draw only names. */
export function useKnownContacts(
  contactId: string | undefined,
  fullName: string | null | undefined,
): ReadonlyMap<string, string> {
  return useMemo(
    () =>
      contactId && fullName ? new Map([[contactId, fullName]]) : new Map(),
    [contactId, fullName],
  );
}
