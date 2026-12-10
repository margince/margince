// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Checkbox } from "../../design-system/atoms";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";

type Folder = components["schemas"]["BackfillFolder"];

/** The mailbox's own folders a history import may read besides Inbox and Sent
 *  Items. Absent when the installation offers none, so the import reads what it
 *  always did. */
export function FolderChoice({
  folders,
  partial = false,
  picked,
  disabled,
  onChange,
}: Readonly<{
  folders: readonly Folder[];
  /** The mailbox has more folders than the list reached. */
  partial?: boolean;
  picked: readonly string[];
  disabled: boolean;
  onChange: (ids: string[]) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  if (folders.length === 0) return null;
  const toggle = (id: string) =>
    onChange(
      picked.includes(id) ? picked.filter((p) => p !== id) : [...picked, id],
    );
  return (
    <section className="form-stack" aria-label={t("backfill.foldersTitle")}>
      <p>{t("backfill.foldersNote")}</p>
      {partial && <p role="status">{t("backfill.foldersPartial")}</p>}
      {folders.map((folder) => (
        <Checkbox
          key={folder.id}
          label={t("backfill.folderOption", {
            path: folder.path,
            size: formatNumber(folder.message_count, locale),
          })}
          checked={picked.includes(folder.id)}
          disabled={disabled}
          onChange={() => toggle(folder.id)}
        />
      ))}
    </section>
  );
}
