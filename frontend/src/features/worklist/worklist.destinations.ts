import type { components } from "../../api/schema";
import { viewOfCategory, type WorklistView } from "../../lib/worklistviews";

type WorklistItem = components["schemas"]["WorklistItem"];

// Which view actually CONTAINS a folded group's members, read from the one
// category map. Sending every group to Decisions would filter a system
// group's own failures out of view, and the Review verb would open an empty page.
export function reviewView(item: WorklistItem): WorklistView {
  return viewOfCategory(item.category);
}

export type RoutedVerb = {
  action: WorklistItem["actions"][number];
  destination: string;
};

// What this row offers to reach, as the item itself declares it. Each verb is a
// link to the surface that owns it, since this queue adds no authority of its
// own. A verb whose destination this page cannot name draws nothing.
//
// One control per destination, keyed on the address: `open`, `complete` and
// `snooze` all reach the row's record, and the first the server ranked stays.
export function routedVerbs(
  item: WorklistItem,
  href: string | undefined,
): RoutedVerb[] {
  const drawn = new Set<string>();
  return item.actions.flatMap<RoutedVerb>((action) => {
    const destination = verbDestination(item, action, href);
    if (!destination || drawn.has(destination)) {
      return [];
    }
    drawn.add(destination);
    return [{ action, destination }];
  });
}

// Where one verb goes, or nowhere.
//
// One entry point, so every verb passes the dedupe above, `decide` included.
// That verb's route depends on the source as well as the verb. A route answered
// beside the dedupe puts a second link on an address the row already offers.
function verbDestination(
  item: WorklistItem,
  action: WorklistItem["actions"][number],
  href: string | undefined,
): string | undefined {
  return action === "decide"
    ? decideDestination(item, href)
    : VERB_DESTINATION[action]?.(href);
}

// Where each verb lives, over the ones this page can route. A verb the contract
// adds gets a destination here or is not drawn: never a button that does nothing.
const VERB_DESTINATION: Partial<
  Record<
    WorklistItem["actions"][number],
    (href: string | undefined) => string | undefined
  >
> = {
  // `decide` and `merge` are absent: this page answers them, so a link would
  // send the reader where they already are. `acknowledge` is absent too, because
  // NoticeAcknowledge draws it inline. Everything routable is the row's record.
  open: (href) => href,
  complete: (href) => href,
  snooze: (href) => href,
};

// The one verb whose route depends on the source as well as the verb.
// An approval answers `decide` inline, so a link would send the reader where
// they already are. An introduction ask has no inline card. Its four answers
// are the colleague's own, given on the contact's Network tab.
function decideDestination(
  item: WorklistItem,
  href: string | undefined,
): string | undefined {
  return item.source === "introduction_request" ? href : undefined;
}
