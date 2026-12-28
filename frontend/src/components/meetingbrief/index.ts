// The meeting brief's public surface: the drawer, and the shapes a caller
// needs in order to hand it what it does not fetch.

export { MeetingBriefDrawer } from "./drawer";
export type { BriefMeeting } from "./facts";
export { factsOfActivity, factsOfNext, useBriefFacts } from "./facts";
export type { MeetingFacts, PreparedFor } from "./header";
