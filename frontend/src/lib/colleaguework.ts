import type { components } from "../api/schema";

type ContactMoment = components["schemas"]["ContactMoment"];

/**
 * The server writes this quiet card when the reader owes nothing on a record
 * and colleagues do. Its line says who holds the open work. Its action opens
 * the record's task list or, for commitments alone on a company, the contact
 * they came from. Every other quiet card offers to log an activity. The bar
 * then draws no colleague's task.
 */
export function colleagueWork(
  moment: ContactMoment | null | undefined,
): ContactMoment | undefined {
  return moment?.rule === "nothing_needed" &&
    moment.recommended_action.kind === "open_record"
    ? moment
    : undefined;
}
