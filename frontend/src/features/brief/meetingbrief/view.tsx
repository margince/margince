// The brief's body, as a pure component: state in, prose out, no fetching.
//
// Split from the drawer so each state renders from a fixture in a test and a
// story. The states: assembling, failed, withheld, nothing recorded, prepared. The connected drawer holds the query and hands the
// answer here.

import type { ReactNode } from "react";
import type { components } from "../../../api/schema";
import { Button } from "../../../design-system/atoms";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../../design-system/drawerbands";
import { Heading } from "../../../design-system/heading";
import { SurfaceState } from "../../../design-system/surfacestate";
import { useT } from "../../../i18n";
import { CoachPanel, MeetingPaths } from "./coaching";
import { BriefHeader, type MeetingFacts, type PreparedFor } from "./header";
import {
  AdvancePanel,
  CompanyArc,
  IntentPanel,
  LikelyAsks,
  ObjectivePanel,
  Questions,
  Scenarios,
  TopRisk,
  Unknowns,
} from "./plan";
import {
  Background,
  BodyPanels,
  GlanceLine,
  GoalPanel,
  RisksPanel,
} from "./sections";
import "./meetingbrief.css";

type MeetingBrief = components["schemas"]["MeetingBrief"];

// The answers a read can produce, as a union rather than booleans. A caller
// cannot then spell "loading and failed" or "ready with no data" by accident.
export type BriefViewState =
  | { kind: "loading" }
  // No onRetry for a failure a retry cannot change.
  | { kind: "failed"; message: string; onRetry?: () => void }
  | { kind: "withheld" }
  | { kind: "ready"; brief: MeetingBrief };

function stateOf(state: BriefViewState) {
  switch (state.kind) {
    case "loading":
      return "loading" as const;
    case "failed":
      return "failed" as const;
    case "withheld":
      return "withheld" as const;
    default:
      // A brief with no sections but a withheld source is NOT empty. "Nothing
      // is recorded for this meeting" and "you are not being shown what is"
      // are different facts, and answering the second with the first is the
      // silence the omissions exist to break: a reader would walk in believing
      // the record was blank.
      return state.brief.sections.length === 0 &&
        (state.brief.omitted ?? []).length === 0
        ? ("empty" as const)
        : ("ready" as const);
  }
}

export function MeetingBriefView({
  state,
  meeting,
  preparedFor,
  onOpenRecord,
  onOpenEmail,
  titleId,
  onClose,
  scopeSlot,
  formatDay,
  formatStart,
}: Readonly<{
  state: BriefViewState;
  meeting?: MeetingFacts;
  preparedFor?: PreparedFor;
  onOpenRecord: (entityType: string, entityId: string) => void;
  // Opens a cited message in the host's own email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
  titleId: string;
  onClose: () => void;
  // The project picker or the scope line, built by the drawer because only it
  // knows what the reader chose.
  scopeSlot?: ReactNode;
  formatDay?: (utcIso: string) => string;
  // Writes the meeting's start in the reader's locale and zone.
  formatStart?: (
    utcIso: string,
    precision: components["schemas"]["OccurredPrecision"],
  ) => string;
}>) {
  const t = useT();
  const brief = state.kind === "ready" ? state.brief : undefined;
  return (
    <>
      <DrawerHead>
        <div className="pe-drawer-title">
          <Heading size="large" id={titleId}>
            {t("contact.meeting.title")}
          </Heading>
        </div>
        <BriefHeader
          brief={brief}
          meeting={meeting}
          preparedFor={preparedFor}
          formatStart={formatStart}
        />
      </DrawerHead>
      <DrawerBody>
        <div className="mb-body">
          {scopeSlot}
          <SurfaceState
            state={stateOf(state)}
            emptyLabel={t("contact.meeting.empty")}
            loadingLabel={t("contact.meeting.loading")}
            loadingLines={8}
            detail={
              state.kind === "failed" ? { onRetry: state.onRetry } : undefined
            }
          >
            {brief && (
              <div className="mb-stack">
                <GlanceLine
                  brief={brief}
                  onOpenRecord={onOpenRecord}
                  onOpenEmail={onOpenEmail}
                />
                {/* The call plan leads; the cited sections follow as the
                    context it rests on, minus the panels it replaces. */}
                {brief.plan && (
                  <>
                    <IntentPanel
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                    <ObjectivePanel
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                    <TopRisk
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                    <Questions
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                    <LikelyAsks
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                    <Scenarios plan={brief.plan} />
                    <AdvancePanel
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                    />
                  </>
                )}
                {brief.plan?.manager_coaching && (
                  <>
                    <CoachPanel
                      coaching={brief.plan.manager_coaching}
                      writtenByModel={brief.plan.generated_by === "model"}
                    />
                    <MeetingPaths
                      coaching={brief.plan.manager_coaching}
                      writtenByModel={brief.plan.generated_by === "model"}
                    />
                  </>
                )}
                {/* The plan's objective and top risk say what the goal and risk
                    panels would, with what to do about it. */}
                {!brief.plan?.objective && (
                  <GoalPanel
                    brief={brief}
                    onOpenRecord={onOpenRecord}
                    onOpenEmail={onOpenEmail}
                  />
                )}
                {!brief.plan?.top_risk && (
                  <RisksPanel
                    brief={brief}
                    onOpenRecord={onOpenRecord}
                    onOpenEmail={onOpenEmail}
                  />
                )}
                <BodyPanels
                  brief={brief}
                  onOpenRecord={onOpenRecord}
                  onOpenEmail={onOpenEmail}
                />
                {brief.plan && (
                  <>
                    <CompanyArc
                      plan={brief.plan}
                      onOpenRecord={onOpenRecord}
                      onOpenEmail={onOpenEmail}
                      formatDay={formatDay ?? ((iso) => iso.slice(0, 10))}
                    />
                    <Unknowns plan={brief.plan} />
                  </>
                )}
                <Background
                  brief={brief}
                  onOpenRecord={onOpenRecord}
                  onOpenEmail={onOpenEmail}
                />
              </div>
            )}
          </SurfaceState>
          {/* The server's own sentence, under SurfaceState's generic one. A
              read can fail for a reason the reader can act on — a project they
              may not open, a meeting filed elsewhere — and "could not load"
              throws that away. Outside the SurfaceState because it renders
              children only when the state is ready. */}
          {state.kind === "failed" && <p>{state.message}</p>}
        </div>
      </DrawerBody>
      <DrawerFoot>
        <span className="pe-disclosure t-caption">
          {t("contact.meeting.assembledNow")}
        </span>
        <Button onClick={onClose}>{t("contact.drawer.close")}</Button>
      </DrawerFoot>
    </>
  );
}
