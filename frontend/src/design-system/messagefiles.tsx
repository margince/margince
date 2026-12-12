// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type SyntheticEvent, useState } from "react";
import type { components } from "../api/schema";
import { formatBytes } from "../format/format";
import { useLocale, useT } from "../i18n";
import { attachmentHref } from "../lib/attachmentlink";
import { FileChip, useStoredFileClick } from "./filechip";
import "./messagefiles.css";

type MessageFile = components["schemas"]["EmailAttachmentSummary"];

// Raster types an <img> draws and cannot run script from. The type is the
// server's reading of the stored bytes, never the sender's claim.
const PICTURE_TYPES: ReadonlySet<string> = new Set([
  "image/jpeg",
  "image/png",
  "image/gif",
  "image/webp",
]);

// Voice formats a browser's player can start. A phone's AMR voice note is not
// one, so it stays a card to save.
const PLAYABLE_TYPES: ReadonlySet<string> = new Set([
  "audio/aac",
  "audio/mpeg",
  "audio/mp4",
  "audio/x-m4a",
  "audio/ogg",
  "audio/opus",
  "audio/wav",
  "audio/wave",
  "audio/webm",
  "application/ogg",
]);

/** Whether a stored file of `type` is a picture an <img> may draw. */
export function isPictureType(type: string | null | undefined): boolean {
  return PICTURE_TYPES.has(type ?? "");
}

// A chat network files a wordless message as its kind in brackets: "[image]",
// "[voice message]". Beside the file itself it says nothing. A caption such as
// "[urgent]" is the sender's words, so only the kinds capture writes match. A
// kind missing here only leaves its placeholder in view.
const KIND_PLACEHOLDERS: ReadonlySet<string> = new Set([
  "animation",
  "attachment",
  "audio",
  "document",
  "file",
  "gif",
  "image",
  "photo",
  "sticker",
  "video",
  "video note",
  "voice",
  "voice message",
]);

/** Whether a message's text only names the kind of file it carried. */
export function isFilePlaceholder(body: string): boolean {
  const trimmed = body.trim();
  return (
    trimmed.startsWith("[") &&
    trimmed.endsWith("]") &&
    KIND_PLACEHOLDERS.has(trimmed.slice(1, -1))
  );
}

/**
 * MessageFiles draws a chat message's files in its thread. A photo is a
 * picture, a voice note a player, and any other file a `FileChip`.
 */
export function MessageFiles({
  files,
}: Readonly<{ files: readonly MessageFile[] }>) {
  return (
    <span className="message-files">
      {files.map((file) => (
        <ChatFile key={file.id} file={file} />
      ))}
    </span>
  );
}

// A picture or player that cannot load its bytes falls back to the card, so
// the file can still be saved by name.
function ChatFile({ file }: Readonly<{ file: MessageFile }>) {
  const { locale } = useLocale();
  const t = useT();
  const [unloadable, setUnloadable] = useState(false);
  const href = attachmentHref(file.id);
  const type = file.content_type ?? "";
  const size =
    file.byte_size == null ? undefined : formatBytes(file.byte_size, locale);
  if (file.bytes_withheld) {
    return (
      <FileChip
        withheld={t(
          file.withheld_reason === "not_addressed"
            ? "email.detail.attachmentNotAddressed"
            : "email.detail.attachmentWithheld",
        )}
        filename={file.filename}
        size={size}
      />
    );
  }
  if (!unloadable && PICTURE_TYPES.has(type)) {
    return (
      <MessagePicture
        href={href}
        filename={file.filename}
        type={type}
        onUnloadable={() => setUnloadable(true)}
      />
    );
  }
  if (!unloadable && PLAYABLE_TYPES.has(type)) {
    return (
      <VoiceNote
        href={href}
        filename={file.filename}
        onUnloadable={() => setUnloadable(true)}
      />
    );
  }
  return <FileChip href={href} filename={file.filename} size={size} />;
}

// An Ogg voice note names no length in its header, so a browser reads it as
// endless until it has played to the end. Until then the player shows no time,
// not a false 0:00.
function VoiceNote({
  href,
  filename,
  onUnloadable,
}: Readonly<{ href: string; filename: string; onUnloadable: () => void }>) {
  // Unknown until the browser reads it; a player with preload="none" reads it on play.
  const [lengthless, setLengthless] = useState(true);
  const readLength = (event: SyntheticEvent<HTMLAudioElement>) =>
    setLengthless(!Number.isFinite(event.currentTarget.duration));
  return (
    // biome-ignore lint/a11y/useMediaCaption: a chat network sends a voice note with no transcript to caption.
    <audio
      className={
        lengthless
          ? "message-file-audio message-file-audio-lengthless"
          : "message-file-audio"
      }
      controls
      preload="none"
      src={href}
      aria-label={filename}
      onLoadedMetadata={readLength}
      onDurationChange={readLength}
      onError={onUnloadable}
    />
  );
}

// A photo opens as a FileChip does, in the preview. Its stored type decides
// the preview, so a photo sent without an extension still opens there.
function MessagePicture({
  href,
  filename,
  type,
  onUnloadable,
}: Readonly<{
  href: string;
  filename: string;
  type: string;
  onUnloadable: () => void;
}>) {
  const onClick = useStoredFileClick(href, filename, type);
  return (
    <a
      className="message-file-picture"
      href={href}
      download={filename}
      onClick={onClick}
    >
      <img src={href} alt={filename} loading="lazy" onError={onUnloadable} />
    </a>
  );
}
