// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type QueryKey, useInfiniteQuery } from "@tanstack/react-query";
import { Suspense, useId, useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, Modal } from "../../design-system/atoms";
import { ChoiceList } from "../../design-system/choicelist";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { FileChip } from "../../design-system/filechip";
import { Heading } from "../../design-system/heading";
import { LoadMoreButton } from "../../design-system/querystates";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { formatBytes, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { activityFilesKey } from "../../lib/attachmentkeys";
import { fileChipTarget } from "../../lib/attachmentlink";
import { useThreadAudience } from "../../lib/audienceservice";
import { useCanWriteRecord } from "../../lib/capability";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { useMe } from "../../lib/session";
import "./activityfiles.css";

// Fetched on the first press: Home reaches this list, and its cold load
// should not wait for a dialog few readers open.
const AddDocumentDialog = lazy(async () => ({
  default: (await import("../../components/adddocument")).AddDocumentDialog,
}));

// The files filed on one activity: what a rep handed over in a meeting or
// attached when logging a call. The upload is the record libraries' own
// dialog, anchored on the activity, so limits and refusals read the same.

type Activity = components["schemas"]["Activity"];

const PAGE_LIMIT = 20;

/**
 * ActivityFiles lists the activity's files, each one opening as a FileChip
 * does, and offers the upload. A reader who may not change the activity gets
 * one sentence in its place. The server scopes the list through the
 * activity, so a reader outside its audience is refused rather than shown
 * an empty list.
 */
export function ActivityFiles({
  activityId,
  writable,
  archived = false,
}: Readonly<{
  activityId: string;
  // The server's per-row answer from the activity read; absent reads as no.
  writable: boolean;
  // An archived activity takes no new file; the server refuses one.
  archived?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const [adding, setAdding] = useState(false);
  const [opened, setOpened] = useState(false);
  const permitted = useCanWriteRecord("activity", { writable });
  const answered = useMe().data?.authorization !== undefined;
  const refused = answered && !permitted;
  const query = useInfiniteQuery({
    queryKey: activityFilesKey(activityId),
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/attachments", {
          params: {
            query: {
              entity_type: "activity",
              entity_id: activityId,
              limit: PAGE_LIMIT,
              ...(pageParam ? { cursor: pageParam } : {}),
            },
          },
        }),
      ),
    getNextPageParam: (last) => last.page.next_cursor ?? null,
  });
  const files = query.data?.pages.flatMap((page) => page.data) ?? [];
  const hasMore = query.data?.pages.at(-1)?.page.has_more ?? false;
  let state: SectionState;
  if (query.isPending) {
    state = "loading";
  } else if (files.length === 0) {
    state = query.isError ? "failed" : "empty";
  } else {
    state = hasMore ? "partial" : "ready";
  }
  return (
    <div className="activity-files">
      <SurfaceState
        loadingLabel={t("files.title")}
        state={state}
        emptyLabel={t("activity.files.empty")}
        detail={
          state === "failed"
            ? { onRetry: () => void query.refetch() }
            : undefined
        }
      >
        <div className="activity-files-items">
          {files.map((file) => (
            <FileChip
              key={file.id}
              {...fileChipTarget(file)}
              filename={file.filename}
              size={
                file.byte_size == null
                  ? undefined
                  : formatBytes(file.byte_size, locale)
              }
            />
          ))}
        </div>
      </SurfaceState>
      <LoadMoreButton query={query} />
      {!archived && (
        <>
          {refused ? (
            <p className="t-caption">{t("docs.add.errRefused")}</p>
          ) : (
            <Button
              variant="ghost"
              // Quiet until /me answers, so no refusal is claimed before the server decides.
              disabled={!answered}
              onClick={() => {
                setAdding(true);
                setOpened(true);
              }}
            >
              {t("docs.add.action")}
            </Button>
          )}
          {/* Kept mounted once opened, so an upload that outlives a close
              still refreshes this list. */}
          {opened && (
            <Suspense fallback={null}>
              <AddDocumentDialog
                anchor={{ record: "activity", id: activityId }}
                open={adding}
                onClose={() => setAdding(false)}
              />
            </Suspense>
          )}
        </>
      )}
    </div>
  );
}

// Captured mail and channel messages carry their files in their own drawer.
const CAPTURED_KINDS: ReadonlySet<string> = new Set(["email", "message"]);

/**
 * ActivityFilesAction is the Files verb on a history row. The list is read
 * only while the dialog is open, so a page of rows costs no request per row.
 */
export function ActivityFilesAction({
  activity,
}: Readonly<{ activity: Activity }>) {
  const t = useT();
  const titleId = useId();
  const [open, setOpen] = useState(false);
  if (
    CAPTURED_KINDS.has(activity.kind) ||
    activity.content_state === "withheld"
  ) {
    return null;
  }
  return (
    <>
      <Button action="files" onClick={() => setOpen(true)}>
        {t("files.title")}
      </Button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="form"
      >
        <Heading size="large" id={titleId} className="modal-title">
          {t("activity.files.title", {
            subject: activity.subject?.trim() || t("files.title"),
          })}
        </Heading>
        {open && (
          <ActivityFiles
            activityId={activity.id}
            writable={activity.writable ?? false}
            archived={Boolean(activity.archived_at)}
          />
        )}
      </Modal>
    </>
  );
}

// ThreadAudienceAction shares or holds back the whole conversation a captured
// chat message belongs to. It shows when the server's thread write
// finds the row: the caller imported it (`thread_audience_yours`).
export function ThreadAudienceAction({
  activity,
  invalidate,
}: Readonly<{
  activity: Activity;
  invalidate: QueryKey[];
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  const [choice, setChoice] = useState<"shared" | "private">("shared");
  const [held, setHeld] = useState<number | null>(null);
  const threadKey = activity.thread_key;
  const mutation = useThreadAudience({
    invalidate: () => invalidate,
    onSettled: ({ outcome }) => {
      const others = outcome && !outcome.shared ? outcome.held_by_others : 0;
      setHeld(others > 0 ? others : null);
      setOpen(others === 0);
    },
  });
  if (
    activity.thread_audience_yours !== true ||
    !threadKey ||
    activity.content_state === "withheld"
  ) {
    return null;
  }
  return (
    <>
      <Button
        action="visibility"
        onClick={() => {
          setChoice(activity.audience === "workspace" ? "shared" : "private");
          setHeld(null);
          setOpen(true);
        }}
      >
        {t("compose.threadAudience")}
      </Button>
      <ConfirmModal
        open={open}
        onClose={() => setOpen(false)}
        title={t("compose.threadAudienceTitle")}
        intent="form"
        confirmLabel={t("compose.audienceConfirm")}
        onConfirm={() =>
          mutation.mutate({ threadKey, share: choice === "shared" })
        }
        pending={mutation.isPending}
        error={mutation.isError ? problemMessageOf(mutation.error, t) : null}
      >
        <div className="compose-fields">
          <ChoiceList
            legend={t("compose.threadAudienceLegend")}
            value={choice}
            onChange={setChoice}
            choices={[
              { value: "shared", label: t("compose.audienceWorkspace") },
              { value: "private", label: t("compose.audienceParticipants") },
            ]}
          />
          <p className="t-caption">{t("compose.threadAudienceNote")}</p>
          {held !== null && (
            <p className="t-caption">
              {plural("compose.threadStillHeld", held, {
                count: formatNumber(held, locale),
              })}
            </p>
          )}
        </div>
      </ConfirmModal>
    </>
  );
}
