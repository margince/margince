// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { formatBytes } from "../format/format";
import { useLocale } from "../i18n";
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

/** Whether a stored file of `type` is a picture an <img> may draw. */
export function isPictureType(type: string | null | undefined): boolean {
  return PICTURE_TYPES.has(type ?? "");
}

// A chat network files a wordless message as its kind in brackets: "[image]",
// "[voice message]". Beside the file itself it says nothing.
const KIND_PLACEHOLDER = /^\[[\p{L} _-]+\]$/u;

/** Whether a message's text only names the kind of file it carried. */
export function isFilePlaceholder(body: string): boolean {
  return KIND_PLACEHOLDER.test(body.trim());
}

/**
 * MessageFiles draws a chat message's files in its thread. A photo is a
 * picture, a voice note a player, and any other file a `FileChip`.
 */
export function MessageFiles({
  files,
}: Readonly<{ files: readonly MessageFile[] }>) {
  const { locale } = useLocale();
  return (
    <span className="message-files">
      {files.map((file) => {
        const href = attachmentHref(file.id);
        const type = file.content_type ?? "";
        if (PICTURE_TYPES.has(type)) {
          return (
            <MessagePicture
              key={file.id}
              href={href}
              filename={file.filename}
            />
          );
        }
        if (type.startsWith("audio/")) {
          return (
            // biome-ignore lint/a11y/useMediaCaption: a chat network sends a voice note with no transcript to caption.
            <audio
              key={file.id}
              className="message-file-audio"
              controls
              preload="none"
              src={href}
              aria-label={file.filename}
            />
          );
        }
        return (
          <FileChip
            key={file.id}
            href={href}
            filename={file.filename}
            size={
              file.byte_size == null
                ? undefined
                : formatBytes(file.byte_size, locale)
            }
          />
        );
      })}
    </span>
  );
}

// A photo opens as a FileChip does: the preview where it can draw the kind.
function MessagePicture({
  href,
  filename,
}: Readonly<{ href: string; filename: string }>) {
  const onClick = useStoredFileClick(href, filename);
  return (
    <a
      className="message-file-picture"
      href={href}
      download={filename}
      onClick={onClick}
    >
      <img src={href} alt={filename} loading="lazy" />
    </a>
  );
}
