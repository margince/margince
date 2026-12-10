// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ACCEPTED_ATTACHMENT_EXTENSIONS } from "../lib/attachmentupload";

/** The photo types a card reading takes: the attachment types that are pictures
 * a model reads. TIFF is left out because no binding carries it, and HEIC and
 * HEIF because the server does not decode them. Each must stay one the
 * attachment mirror accepts, which the unit test holds. */
export const CARD_PHOTO_EXTENSIONS = [
  ".png",
  ".jpg",
  ".jpeg",
  ".gif",
  ".webp",
] as const satisfies readonly (typeof ACCEPTED_ATTACHMENT_EXTENSIONS)[number][];

/** The most cards one photo may yield; a reading with more is refused whole. */
export const CARD_PHOTO_MAX_CARDS = 20;

/** HEIC and HEIF are left out of the picker so an iPhone converts the photo to
 * JPEG when it is picked. A file dragged in still goes to the photo endpoint,
 * which refuses it with the instruction to save it as JPEG or PNG. */
const UNSERVED_PHOTO_EXTENSIONS = [".heic", ".heif"] as const;

/** The picker filter for vCard files alone, as a company's import takes. */
export const VCARD_FILE_ACCEPT = ".vcf,text/vcard";

export const VCARD_ACCEPT = [
  VCARD_FILE_ACCEPT,
  "image/jpeg",
  "image/png",
  "image/gif",
  "image/webp",
  ...CARD_PHOTO_EXTENSIONS,
].join(",");

/** isCardPhoto picks the endpoint from the file itself. A phone's photo often
 * arrives with no content type, so the extension decides as well. */
export function isCardPhoto(file: File): boolean {
  const name = file.name.toLowerCase();
  return (
    file.type.startsWith("image/") ||
    [...CARD_PHOTO_EXTENSIONS, ...UNSERVED_PHOTO_EXTENSIONS].some((extension) =>
      name.endsWith(extension),
    )
  );
}
