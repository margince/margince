// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a message CARRIES, chosen where it is written.
//
// The send has taken `attachment_ids` since ADR-0086/A131 and no surface in the
// product ever named one: a rep who wanted to send the offer they were writing
// about had to leave the drawer, file the paper on the record, come back and
// start the mail again. Both halves are here now — the record's own library to
// pick from, and an upload for the file that is still on the rep's desktop.
//
// AN UPLOAD FILES IT ON THE RECORD FIRST, and that is the contract rather than a
// convenience: `attachment_ids` names files that already exist, each snapshotted
// at staging so archiving one later cannot rewrite what the timeline says a sent
// message carried. Bytes that reached a recipient and no record would be exactly
// the history that snapshot exists to keep.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, Paperclip, X } from "lucide-react";
import { memo, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, PendingBody } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ErrorLine } from "../../design-system/errorline";
import { FileChip } from "../../design-system/filechip";
import { FileDropzone } from "../../design-system/filedropzone";
import { Heading } from "../../design-system/heading";
import { IconAction } from "../../design-system/iconaction";
import { Popover } from "../../design-system/popover";
import { formatBytes, formatNumber } from "../../format/format";
import {
  type Locale,
  type Translator,
  translatePlural,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { fileListKeys } from "../../lib/attachmentkeys";
import { attachmentHref } from "../../lib/attachmentlink";
import {
  ACCEPTED_ATTACHMENT_ATTR,
  type AttachmentParent,
  uploadAttachment,
} from "../../lib/attachmentupload";
import {
  useProviderCarriage,
  useProviderLabel,
} from "../../lib/channelproviders";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { type CarriageViolation, carriageViolations } from "./carriage";
import type { RelinkKind } from "./compose";
import "./composeattachments.css";

type Attachment = components["schemas"]["Attachment"];

// The contract's own cap (`attachment_ids`, maxItems 10), mirrored so the reader
// is stopped at the shelf rather than by a 422 after they have written the mail.
// It is the same number `maxAttachmentsPerSend` holds on the server; the server
// is still the one that decides, which is why this only stops the ADDING.
const MOST_FILES = 10;

// How much of the record's library to offer. A shelf is a way to reach the paper
// this conversation is about, not a file browser: past this the reader is better
// served by the record's Documents tab, which pages.
const OFFERED = 25;

/** One file this message will carry, as the shelf holds it. */
export type ChosenFile = Readonly<{
  id: string;
  filename: string;
  byteSize?: number | null;
}>;

const recordFilesKey = (entityType: RelinkKind, entityId: string) =>
  ["attachments", entityType, entityId, "compose"] as const;

/**
 * The record's library, for the shelf to offer.
 *
 * `activity` is not a parent this asks about even though the endpoint accepts
 * one: the composer is opened on a RECORD, and a reply's own anchor carries the
 * files that arrived with the message being answered — offering those back would
 * invite a rep to send the customer their own attachment.
 */
export function useRecordFiles(
  entityType: RelinkKind,
  entityId: string,
  enabled: boolean,
) {
  return useQuery({
    queryKey: recordFilesKey(entityType, entityId),
    queryFn: async () => {
      return unwrap(
        await api.GET("/attachments", {
          params: {
            query: {
              entity_type: entityType,
              entity_id: entityId,
              limit: OFFERED,
            },
          },
        }),
      );
    },
    enabled,
  });
}

/**
 * The shelf: what is attached, and the two ways to add to it.
 *
 * It sits UNDER the body, where a mail client puts it and where a rep writing
 * one arrives at it: the sentence about the offer, then the offer. Drawn on
 * every mail, empty or not — a paperclip a rep has to discover is a feature that
 * does not exist for the rep who never found it, and the row costs one line when
 * nothing is attached.
 */
type ShelfProps = Readonly<{
  chosen: readonly ChosenFile[];
  /**
   * An UPDATER, never a finished list.
   *
   * An upload is a round trip, and the reader can tick another file off the
   * library while it is out. Handing over a list computed from the `chosen` this
   * render captured would drop whichever of the two landed first — the bug the
   * mutation-variable rule exists for, arriving through a callback rather than
   * through a `mutationFn`.
   */
  onChange: (
    update: (current: readonly ChosenFile[]) => readonly ChosenFile[],
  ) => void;
  disabled?: boolean;
}>;

/**
 * The paperclip, as one of the message's own small verbs.
 *
 * It sits in the composer's foot beside the send. Attaching is something you
 * do to the message you are writing, so it needs no labelled row of its own.
 */
export const AttachAction = memo(function AttachAction({
  entityType,
  entityId,
  chosen,
  onChange,
  disabled,
}: ShelfProps & Readonly<{ entityType: RelinkKind; entityId: string }>) {
  const t = useT();
  return (
    <Popover
      // NO `variant`: a variant draws the trigger as a full control, and this
      // one stands in the composer's foot among flat glyphs. Bare, it takes the
      // glyph button's own box, so it reads as one more glyph and not a button.
      className="richtext-btn"
      label={
        <>
          <Paperclip aria-hidden="true" />
          <span className="sr-only">{t("compose.attach")}</span>
        </>
      }
    >
      <AttachPicker
        entityType={entityType}
        entityId={entityId}
        chosen={chosen}
        onChange={onChange}
        full={chosen.length >= MOST_FILES}
        disabled={disabled}
      />
    </Popover>
  );
});

/**
 * What the message carries, under the words it is about.
 *
 * Nothing at all when nothing is attached — the row exists to name files, and a
 * label over an empty space names none. The paperclip that fills it lives in the
 * footer above (see {@link AttachAction}), so the way IN is always on screen
 * whether or not this is.
 */
export const AttachedFiles = memo(function AttachedFiles({
  chosen,
  onChange,
  disabled,
}: ShelfProps) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (chosen.length === 0) {
    return null;
  }
  const bytes = chosen.reduce((sum, file) => sum + (file.byteSize ?? 0), 0);
  return (
    <div className="compose-files">
      {chosen.map((file) => (
        <span key={file.id} className="compose-file">
          <FileChip
            href={attachmentHref(file.id)}
            filename={file.filename}
            size={
              file.byteSize == null
                ? undefined
                : formatBytes(file.byteSize, locale)
            }
          />
          <IconAction
            label={t("compose.fileRemove", { filename: file.filename })}
            icon={<X aria-hidden="true" />}
            disabled={disabled}
            onClick={() =>
              onChange((current) =>
                current.filter((held) => held.id !== file.id),
              )
            }
          />
        </span>
      ))}
      <span className="t-caption compose-files-total">
        {plural("compose.filesTotal", chosen.length, {
          count: formatNumber(chosen.length, locale),
          size: formatBytes(bytes, locale),
        })}
      </span>
      {/* The cap said where it bites, rather than at the send. Ten is the
          contract's, and a message about more records than that is a message
          about none of them — the same reasoning the link list is bounded by. */}
      {chosen.length >= MOST_FILES && (
        <span className="t-caption">
          {t("compose.filesFull", { most: formatNumber(MOST_FILES, locale) })}
        </span>
      )}
    </div>
  );
});

/**
 * The picker behind the paperclip: the record's paper, then an upload.
 *
 * That order on purpose. The file a rep means is usually already on the record —
 * the offer they sent last week, the drawing the customer asked about — and a
 * dropzone at the top would have them upload a second copy of it.
 */
function AttachPicker({
  entityType,
  entityId,
  chosen,
  onChange,
  full,
  disabled,
}: Readonly<{
  entityType: RelinkKind;
  entityId: string;
  chosen: readonly ChosenFile[];
  onChange: (
    update: (current: readonly ChosenFile[]) => readonly ChosenFile[],
  ) => void;
  full: boolean;
  disabled?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const queryClient = useQueryClient();
  const library = useRecordFiles(entityType, entityId, true);
  const [failed, setFailed] = useState<string | null>(null);
  const taken = new Set(chosen.map((file) => file.id));

  // Both the cap and the duplicate rule are re-asked against the list AS IT IS
  // when the change lands, not as this render saw it: the two ways to add — a
  // tick and an upload — can be in flight together.
  const add = (file: Attachment) => {
    onChange((current) => {
      if (current.length >= MOST_FILES) {
        return current;
      }
      if (current.some((held) => held.id === file.id)) {
        return current;
      }
      return [
        ...current,
        { id: file.id, filename: file.filename, byteSize: file.byte_size },
      ];
    });
  };

  const drop = (id: string) => {
    onChange((current) => current.filter((held) => held.id !== id));
  };

  // An upload files the bytes on the record and then attaches what came back.
  // The two are one act to the reader and two writes underneath.
  // So the record's lists are re-asked: the Documents tab behind this drawer
  // is now out of date about a file this rep just added. A file the record
  // already holds comes back as itself, so a second upload stores no copy.
  const upload = useMutation({
    mutationFn: async (picked: File) => {
      const parent: AttachmentParent = { entityType, entityId };
      return uploadAttachment(parent, picked, { reuse_identical: "true" });
    },
    onMutate: () => setFailed(null),
    onError: (error) => setFailed(problemMessageOf(error, t)),
    onSuccess: (stored) => {
      for (const queryKey of [
        recordFilesKey(entityType, entityId),
        ...fileListKeys({
          entityType,
          entityId,
          companyId: stored?.company_id,
        }),
      ]) {
        void queryClient.invalidateQueries({ queryKey });
      }
      // The bytes are stored either way; what can be missing is the metadata,
      // and an id is exactly what attaching needs. Reported rather than
      // swallowed: the file IS on the record, and telling the rep it failed
      // would have them upload it twice.
      if (!stored) {
        setFailed(t("compose.fileStoredUnnamed"));
        return;
      }
      add(stored);
    },
  });

  const files = library.data?.data ?? [];
  return (
    <div className="compose-files-picker">
      <Heading size="medium" className="t-eyebrow">
        {t("compose.filesOnRecord")}
      </Heading>
      {library.isPending ? (
        <PendingBody label={t("compose.filesLoading")} lines={2} />
      ) : library.isError ? (
        <ErrorLine error={library.error} />
      ) : files.length === 0 ? (
        <p>{t("compose.filesNone")}</p>
      ) : (
        <ul className="compose-files-list">
          {files.map((file) => {
            const held = taken.has(file.id);
            return (
              <li key={file.id}>
                {/* One press each way: a file on the message comes off it. */}
                <Button
                  className="compose-files-row"
                  aria-pressed={held}
                  disabled={disabled || (full && !held)}
                  onClick={() => (held ? drop(file.id) : add(file))}
                >
                  <span className="compose-files-name">{file.filename}</span>
                  {file.byte_size != null && (
                    <span className="t-caption">
                      {formatBytes(file.byte_size, locale)}
                    </span>
                  )}
                  {held && <Check aria-hidden="true" />}
                </Button>
              </li>
            );
          })}
        </ul>
      )}
      <FileDropzone
        label={t("compose.fileUpload")}
        hint={t("compose.fileUploadHint")}
        emptyLabel={t("compose.fileUploadEmpty")}
        onPick={(picked) => upload.mutate(picked)}
        // A full message takes no more, and an upload still out may fill it.
        // The bytes are filed on the record before the list can refuse them.
        disabled={disabled || full || upload.isPending}
        accept={ACCEPTED_ATTACHMENT_ATTR}
      />
      <p className="t-caption">
        {t("compose.filesLimit", { most: formatNumber(MOST_FILES, locale) })}
      </p>
      {upload.isPending && (
        <p aria-live="polite">{t("compose.fileUploading")}</p>
      )}
      {failed && <ErrorLine>{failed}</ErrorLine>}
    </div>
  );
}

/**
 * The provider a channel reply goes out on: the answered message's own, however
 * the composer was opened, else the transport the reader picked. None for mail.
 */
export function replyProvider(
  isChannelReply: boolean,
  anchor: Readonly<{ channel_provider?: string | null }> | undefined,
  channel: Readonly<{ id: string }> | undefined,
): string | undefined {
  if (!isChannelReply) return undefined;
  return anchor?.channel_provider ?? channel?.id;
}

export type ReplyCarriage = Readonly<{
  blocks: readonly CarriageViolation[];
  takesFiles: boolean;
  channel?: string;
}>;

/**
 * Where this message breaks its channel's published carriage bounds, and
 * whether the channel takes files at all. Mail and an unnamed provider get no
 * blocks. The dispatcher's `carriageRefusal` decides; this warns before Send.
 */
export function useReplyCarriage(
  provider: string | undefined,
  files: readonly ChosenFile[],
  body: string,
  enabled = true,
): ReplyCarriage {
  const carriageFor = useProviderCarriage(enabled);
  const labelFor = useProviderLabel();
  const carriage = provider ? carriageFor(provider) : undefined;
  return {
    blocks: carriage ? carriageViolations(carriage, files, body) : [],
    takesFiles: carriage?.carries !== false,
    channel: provider ? labelFor(provider) : undefined,
  };
}

// carriageReason is one broken bound in the reader's own language. The wording
// lives here, where `t` does, and not in the pure check that found the
// violation — the check is language-free so a test can assert the bound rather
// than the sentence. Bytes read through `formatBytes` and counts through
// `formatNumber`, as everywhere a size or a tally reaches a reader.
function carriageReason(
  t: Translator,
  locale: Locale,
  channel: string,
  violation: CarriageViolation,
): string {
  switch (violation.kind) {
    case "carries":
      return translatePlural(
        locale,
        "compose.carriageCarries",
        violation.count,
        {
          channel,
          count: formatNumber(violation.count, locale),
        },
      );
    case "count":
      return t("compose.carriageCount", {
        channel,
        limit: formatNumber(violation.limit, locale),
        named: formatNumber(violation.named, locale),
      });
    case "perFile":
      return t("compose.carriagePerFile", {
        channel,
        filename: violation.filename,
        limit: formatBytes(violation.limit, locale),
      });
    case "aggregate":
      return t("compose.carriageAggregate", {
        channel,
        count: formatNumber(violation.count, locale),
        total: formatBytes(violation.total, locale),
        limit: formatBytes(violation.limit, locale),
      });
    case "caption":
      return t("compose.carriageCaption", {
        channel,
        limit: formatNumber(violation.limit, locale),
        length: formatNumber(violation.length, locale),
      });
  }
}

/**
 * Why the attached files cannot go as they are, beside the shelf they are on.
 *
 * `standing`: the bounds are re-read from the draft's own files and text on
 * every render, so this is true AS the shelf renders rather than an answer to
 * one press, and there is nothing to interrupt a reader for. Null when nothing
 * is wrong, or when there is no resolved channel to name — mail warns nowhere
 * here, holding to its own path's limits.
 */
export function CarriageNotice({
  channel,
  blocks,
}: Readonly<{ channel?: string; blocks: readonly CarriageViolation[] }>) {
  const t = useT();
  const { locale } = useLocale();
  if (!channel || blocks.length === 0) {
    return null;
  }
  return (
    <Callout
      tone="warning"
      kind="standing"
      title={t("compose.carriageTitle", { channel })}
    >
      <ul className="compose-carriage">
        {blocks.map((violation) => (
          <li
            key={
              violation.kind === "perFile"
                ? `perFile-${violation.filename}`
                : violation.kind
            }
          >
            {carriageReason(t, locale, channel, violation)}
          </li>
        ))}
      </ul>
    </Callout>
  );
}
