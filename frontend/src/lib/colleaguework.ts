import type { components } from "../api/schema";

type ContactMoment = components["schemas"]["ContactMoment"];

/**
 * The server writes this quiet card when the reader owes nothing on a record
 * and colleagues do. Its line says who holds the open work, and its action
 * opens the record's task list. The bar then draws no colleague's task.
 */
export function colleagueWork(
  moment: ContactMoment | null | undefined,
): ContactMoment | undefined {
  return moment?.rule === "nothing_needed" &&
    moment.recommended_action.destination?.surface === "task_list"
    ? moment
    : undefined;
}
