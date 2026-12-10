// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button } from "../../design-system/atoms";
import { ChoiceList } from "../../design-system/choicelist";
import { ErrorLine } from "../../design-system/errorline";
import { FileDropzone } from "../../design-system/filedropzone";
import { Panel, PanelBody } from "../../design-system/panel";
import { ProgressBar } from "../../design-system/progressbar";
import { useFieldFaults } from "../../design-system/savepage";
import { formatBytes, formatNumber, formatPercent } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { Mailbox } from "../../lib/backfill-run";
import {
  blankRequired,
  problemCodeOf,
  problemMessageOf,
  problemStatus,
} from "../../lib/problem";
import { type HistoryFilePreview, useHistoryFile } from "./history-file";

// The "Import a PST file" path of the import dialog (Outlook only). Three
// steps, one screen each: choose the file, read what it holds and tick its
// folders, then the explicit start. Nothing is stored until the start.

function refusalText(error: unknown, t: ReturnType<typeof useT>): string {
  if (problemStatus(error) === 413) return t("backfill.pstError.tooLarge");
  const code = problemCodeOf(error);
  if (code === "connector_unsupported")
    return t("backfill.pstError.unsupported");
  if (code === "backfill_running") return t("backfill.pstError.running");
  return problemMessageOf(error, t);
}

export function HistoryFileImport({
  mailbox,
  onBack,
  onStarted,
}: Readonly<{
  mailbox: Mailbox;
  onBack: () => void;
  /** The run was accepted; the dialog's run view takes over. */
  onStarted: () => void;
}>) {
  const t = useT();
  const { upload, start, progress } = useHistoryFile(mailbox, onStarted);
  const preview = upload.data;
  return (
    <Panel actions={<Button onClick={onBack}>{t("backfill.pstBack")}</Button>}>
      <PanelBody className="form-stack">
        {preview && !upload.isPending ? (
          <FilePreview
            key={preview.file_ref}
            preview={preview}
            starting={start.isPending}
            startError={start.isError ? refusalText(start.error, t) : null}
            onStart={(folderIds) =>
              start.mutate({ fileRef: preview.file_ref, folderIds })
            }
          />
        ) : (
          <FilePick
            uploading={upload.isPending ? upload.variables : undefined}
            progress={progress}
            error={upload.isError ? refusalText(upload.error, t) : null}
            onPick={(file) => upload.mutate(file)}
          />
        )}
      </PanelBody>
    </Panel>
  );
}

export function FilePick({
  uploading,
  progress,
  error,
  onPick,
}: Readonly<{
  uploading: File | undefined;
  progress: number;
  error: string | null;
  onPick: (file: File) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <>
      <p>{t("backfill.pstIntro")}</p>
      <FileDropzone
        label={t("backfill.pstFileLabel")}
        emptyLabel={t("backfill.pstDrop")}
        accept=".pst"
        file={uploading}
        disabled={uploading !== undefined}
        onPick={onPick}
      />
      {uploading && (
        <>
          <ProgressBar
            fraction={progress}
            label={t("backfill.pstUploadProgress")}
            valueText={formatPercent(progress, locale)}
          />
          <p className="t-caption" role="status">
            {t("backfill.pstUploading", { file: uploading.name })}
          </p>
        </>
      )}
      {error && <ErrorLine>{error}</ErrorLine>}
    </>
  );
}

export function FilePreview({
  preview,
  starting,
  startError,
  onStart,
}: Readonly<{
  preview: HistoryFilePreview;
  starting: boolean;
  startError: string | null;
  onStart: (folderIds: string[]) => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [faults] = useFieldFaults<HTMLDivElement>();
  const [ticked, setTicked] = useState<string[]>(() =>
    preview.folders.filter((f) => f.selected).map((f) => f.id),
  );
  const count = (n: number) => formatNumber(n, locale);
  const selectedMessages = preview.folders
    .filter((f) => ticked.includes(f.id))
    .reduce((sum, f) => sum + f.messages, 0);
  return (
    <>
      <p>
        <strong>{preview.file_name}</strong>
      </p>
      <p className="t-caption">
        {t("backfill.pstSize", {
          size: formatBytes(preview.size_bytes, locale),
        })}{" "}
        {plural("backfill.pstTotal", preview.total_messages, {
          count: count(preview.total_messages),
        })}
      </p>
      <ChoiceList
        multiple
        legend={t("backfill.pstFolders")}
        choices={preview.folders.map((folder) => ({
          value: folder.id,
          label: `${folder.path} (${count(folder.messages)})`,
          // A start refuses a folder with no messages, so it cannot be ticked.
          disabled: folder.messages === 0,
        }))}
        value={ticked}
        onChange={(next) => {
          faults.edited("folders");
          setTicked(next);
        }}
        disabled={starting}
      />
      <p className="t-caption">
        {plural("backfill.pstSelected", selectedMessages, {
          count: count(selectedMessages),
        })}
      </p>
      {faults.of("folders") && <ErrorLine>{faults.of("folders")}</ErrorLine>}
      {startError && <ErrorLine>{startError}</ErrorLine>}
      <Button
        variant="primary"
        pending={starting}
        busyLabel={t("backfill.starting")}
        onClick={() => {
          const blank = blankRequired(locale, {
            folders: [t("backfill.pstFolders"), ticked.join(",")],
          });
          if (!faults.show(blank)) onStart(ticked);
        }}
      >
        {t("backfill.pstStartCta")}
      </Button>
    </>
  );
}
