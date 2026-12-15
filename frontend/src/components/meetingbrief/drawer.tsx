// The meeting brief drawer: the one component that fetches.
//
// It owns the read, the project scope the reader chose, and the routing of a
// citation to the record behind it. Everything it renders is MeetingBriefView,
// which holds no query and can therefore be put in front of a test or a story
// in any of its states.

import { type UseQueryResult, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../../api/schema";
import { Modal } from "../../design-system/atoms";
import {
  type PickableProject,
  ProjectPicker,
  ScopeLine,
} from "../../design-system/projectpicker";
import {
  activityDayNearYear,
  activityTimeOfDay,
} from "../../format/activitywhen";
import { formatDayMonthNearYear } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { ENTITY, isEntityKind } from "../../lib/entity";
import { meetingBriefQuery } from "../../lib/meetingbriefquery";
import { problemMessageOf, problemStatus } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import type { MeetingFacts, PreparedFor } from "./header";
import { type BriefViewState, MeetingBriefView } from "./view";

type MeetingBrief = components["schemas"]["MeetingBrief"];

// A cited deal or contact goes to its own screen.
//
// An activity never arrives here. It has no screen of its own, and the shared
// Citations sends a cited MESSAGE to onOpenEmail instead — so this is only ever
// called for the kinds that route, and one that does not is left where it is
// rather than guessed at.
function openCitedRecord(entityType: string, entityId: string) {
  if (isEntityKind(entityType)) {
    navigate(ENTITY[entityType].route(entityId));
  }
}

export function MeetingBriefDrawer({
  activityId,
  open,
  onClose,
  projects = [],
  meeting,
  preparedFor,
  onOpenEmail,
}: Readonly<{
  activityId: string | null;
  open: boolean;
  onClose: () => void;
  // Opens a cited message in the HOST's email drawer.
  //
  // Taken rather than mounted here: this component is itself a drawer, and a
  // second one opened from inside it would be two dialogs stacked on the same
  // page with the outer one still holding focus. Every host that shows this
  // brief already mounts a drawer for its own timeline.
  onOpenEmail?: (activityId: string) => void;
  // The record's live projects, for a meeting filed under none. The brief
  // scopes itself by the meeting's own filing. Only an unattributed meeting
  // needs to be told which body of work to prepare for.
  projects?: readonly PickableProject[];
  // What the opening page already knows about the room: its subject and
  // participants. A caller that holds none passes none.
  meeting?: MeetingFacts;
  preparedFor?: PreparedFor;
}>) {
  const t = useT();
  const { locale } = useLocale();
  // The brief's days are formatted here, not by the page that opened the
  // drawer: the locale and the record zone are this tier's to know. A caller's
  // pre-formatted string would be a second formatter.
  const zone = useViewerZone();
  const now = useNow(60_000);
  // The project the reader chose to prepare for. It belongs to ONE meeting:
  // the same drawer is reused for the next meeting on the page, and a scope
  // chosen for a room about the ERP rollout must not narrow the brief for a
  // different room. No sole-project default here, unlike the composers — the
  // first read has to be unscoped to learn whether the meeting is filed, and
  // a default sent before that answer would refuse on a meeting filed
  // elsewhere.
  const [projectId, setProjectId] = useState("");
  const [chosenFor, setChosenFor] = useState(activityId);
  if (chosenFor !== activityId) {
    setChosenFor(activityId);
    setProjectId("");
  }
  const enabled = open && activityId != null;
  const brief = useQuery({
    enabled,
    ...meetingBriefQuery(activityId ?? "", projectId),
  });
  // The records-only brief answers in about a second; the model's version can
  // take half a minute. The reader gets the first at once and the second when
  // it lands.
  const draft = useQuery({
    enabled: enabled && !brief.isSuccess,
    ...meetingBriefQuery(activityId ?? "", projectId, true),
  });
  const shown = brief.data ?? draft.data;
  // A scope the server reports while the reader chose none is the meeting's
  // own filing: the brief is about that project whatever the reader picks,
  // so the picker stands down and the line alone says so.
  const filedByMeeting = shown?.scope != null && projectId === "";

  const state = briefState(brief, draft, projectId, t);

  return (
    <Modal
      open={open}
      onClose={onClose}
      labelledBy="meeting-brief-title"
      initialFocusTo={() => document.getElementById("meeting-brief-title")}
      intent="drawer-reading"
    >
      <MeetingBriefView
        state={state}
        meeting={meeting}
        preparedFor={preparedFor}
        onOpenRecord={openCitedRecord}
        onOpenEmail={onOpenEmail}
        titleId="meeting-brief-title"
        onClose={onClose}
        formatDay={(utcIso) =>
          formatDayMonthNearYear(utcIso, locale, zone, new Date(now))
        }
        formatStart={(utcIso, precision) => {
          const day = activityDayNearYear(
            utcIso,
            precision,
            locale,
            zone,
            new Date(now),
          );
          const clock = activityTimeOfDay(utcIso, precision, locale, zone);
          return clock === null ? day : `${day}, ${clock}`;
        }}
        scopeSlot={
          <>
            {filedByMeeting && shown?.scope && (
              <ScopeLine scope={shown.scope} />
            )}
            {!filedByMeeting && (shown != null || projectId !== "") && (
              <ProjectPicker
                projects={projects}
                projectId={projectId}
                onChange={setProjectId}
                scope={shown?.scope}
              />
            )}
          </>
        }
      />
    </Modal>
  );
}

// A refusal, or a 404 for no named project: a meeting outside the reader's rows,
// which must read like a refusal. A 404 for a named project means the meeting is
// filed under another one, and the server's sentence and the picker say so.
function isWithheld(status: number, projectId: string): boolean {
  return status === 403 || (status === 404 && projectId === "");
}

type BriefRead = UseQueryResult<MeetingBrief>;

// What the drawer shows: the full brief, the records-only one while the full
// one is still written, or why there is none.
function briefState(
  brief: BriefRead,
  draft: BriefRead,
  projectId: string,
  t: ReturnType<typeof useT>,
): BriefViewState {
  if (brief.isSuccess) {
    return { kind: "ready", brief: brief.data };
  }
  if (brief.isPending && draft.isSuccess) {
    return { kind: "ready", brief: draft.data, writing: true };
  }
  if (!brief.isError) {
    return { kind: "loading" };
  }
  const status = problemStatus(brief.error);
  if (isWithheld(status, projectId)) {
    return { kind: "withheld" };
  }
  const message = problemMessageOf(brief.error, t);
  // A 404 for a named project: the meeting is filed under another one, and the
  // picker is the way out, not a retry.
  if (status === 404) {
    return { kind: "failed", message };
  }
  return {
    kind: "failed",
    message,
    onRetry: () => {
      void brief.refetch();
    },
  };
}
