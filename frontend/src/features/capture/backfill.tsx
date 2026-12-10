import { type ReactNode, useId, useState } from "react";
import type { components } from "../../api/schema";
import { Button, Modal } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import { useT } from "../../i18n";
import {
  type ImportWindow,
  isLiveRun,
  useBackfillRun,
} from "../../lib/backfill-run";
import { useDrawsImportRun } from "../../lib/import-onscreen";
import { labelFor } from "../../lib/labelfor";
import { ProblemError, problemCode, problemMessageOf } from "../../lib/problem";
import { EstimateLines } from "../../mail-history/estimate-lines";
import {
  IMPORT_WINDOW_LABELS,
  ImportWindowPicker,
} from "../../mail-history/window-picker";
import { RunView } from "./backfillrunview";
import { FolderChoice } from "./folderchoice";
import { useHistoryFile } from "./history-file";
import { HistoryFileImport } from "./historyfile";
import { InternalMailHistoryChoice } from "./internalmailhistorychoice";
import "../../components/backfill.css";

// The bounded connect-time backfill (ADR-0063). Pick a window, see the scope
// before anything spends (the estimate card is the consent surface), then watch
// real progress. Every number rendered here is a persisted-row count from the
// single-row status read. The scope preview auto-loads, but the spend waits for
// the explicit "Start the import" consent.
//
// It is the body of the Settings import dialog, opened from a connected
// account's Past email service. The account row seeds it with the run row
// embedded in `CaptureConnection.backfill`, so a live run shows with no extra
// request. Without a seed it fetches on mount.

type BackfillStatus = components["schemas"]["BackfillStatus"];
type Provider = components["schemas"]["CaptureConnection"]["provider"];

// Both preview and start can answer connector_unsupported (a provider with no
// Backfiller: IMAP today) or window_narrowing (start only, a widen-only
// re-run). Pull the RFC 7807 code out of a thrown ProblemError so the render
// can branch to its own sentence instead of the raw server detail.
function errorCodeOf(error: unknown): string | null {
  return error instanceof ProblemError ? problemCode(error.problem) : null;
}

// connector_unsupported is a structural fact about the provider, independent of
// the window picked. Either op can surface it, depending on whether the
// auto-preview or an explicit start round-trips first. window_narrowing only
// ever comes from start, because preview never enqueues a run.
function classifyBackfillErrors(
  previewError: unknown,
  startError: unknown,
): { unsupported: boolean; narrowing: boolean } {
  const previewCode = errorCodeOf(previewError);
  const startCode = errorCodeOf(startError);
  return {
    unsupported:
      previewCode === "connector_unsupported" ||
      startCode === "connector_unsupported",
    narrowing: startCode === "window_narrowing",
  };
}

/**
 * "Import older email" for one connected mailbox: the pick, the scope and the
 * start, or the last run with its own verbs. The panel mounts only while the
 * dialog is open, because its setup counts the scope the moment it renders.
 */
export function ImportPastEmailDialog({
  provider,
  connectionId,
  initial,
  baseline,
  fileFirst,
  open,
  onClose,
}: Readonly<{
  provider: Provider;
  /** The mailbox's row id, which names it among several of one provider. */
  connectionId?: string;
  initial?: BackfillStatus;
  baseline?: ReactNode;
  /** Opens on the Outlook data file step instead of the window pick. */
  fileFirst?: boolean;
  open: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const headingId = useId();
  return (
    <Modal open={open} onClose={onClose} labelledBy={headingId} intent="form">
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {t("connectors.menu.importOlder")}
      </Heading>
      {open && (
        <BackfillPanel
          provider={provider}
          connectionId={connectionId}
          initial={initial}
          baseline={baseline}
          fileFirst={fileFirst}
          onClose={onClose}
        />
      )}
    </Modal>
  );
}

// The offer counts only for the window it was priced for, and is taken only
// once the member ticked that exact offer.
function internalHistoryOffer(
  preview: ReturnType<typeof useBackfillRun>["preview"],
  window: string | null | undefined,
  consent: string | null,
) {
  const internalOffer =
    !preview.isPending && preview.data?.window === window
      ? preview.data?.internal_mail
      : undefined;
  const includeInternal =
    internalOffer !== undefined && consent === internalOffer.preview_token;
  return { internalOffer, includeInternal };
}

// A refused continuation belongs to the file it named, and a refused window
// start to a window run. A later run of the other kind must not show either.
export function resumeErrorOf(
  start: { error: unknown; isError: boolean },
  startFile: {
    error: unknown;
    isError: boolean;
    variables?: { fileRef: string };
  },
  fileRef: string | null | undefined,
  t: ReturnType<typeof useT>,
): string | null {
  const own = startFile.isError && startFile.variables?.fileRef === fileRef;
  // A window start's refusal says nothing about a file run.
  const failed = own ? startFile : fileRef ? null : start;
  return failed?.isError ? problemMessageOf(failed.error, t) : null;
}

export function BackfillPanel({
  provider,
  connectionId,
  initial,
  onClose,
  baseline,
  fileFirst = false,
}: {
  provider: Provider;
  connectionId?: string;
  /** Opens on the Outlook data file step, as the account menu's item asks. */
  fileFirst?: boolean;
  // The run row already embedded in GET /connectors (CaptureConnection.
  // backfill): seeds the first render so a live run shows immediately.
  initial?: BackfillStatus;
  /** Leaves the panel: "Not now", or a start the server accepted, after which
   *  the account row is where the run is watched. */
  onClose: () => void;
  /** The mailbox's history-baseline control, offered beside the window. */
  baseline?: ReactNode;
}) {
  const t = useT();
  const importRun = useBackfillRun({
    provider,
    connectionId,
    initial,
    offerFolders: true,
  });
  const { status, preview, start, cancel, window, setWindow } = importRun;
  const [internalConsent, setInternalConsent] = useState<string | null>(null);
  // The Outlook data file path, in place of the window pick.
  const [fileMode, setFileMode] = useState(fileFirst);
  // A failed file import starts again with the file it already stored.
  const { start: startFile } = useHistoryFile(
    { provider, id: connectionId },
    () => {},
  );
  const { internalOffer, includeInternal } = internalHistoryOffer(
    preview,
    window,
    internalConsent,
  );

  const { unsupported, narrowing } = classifyBackfillErrors(
    preview.error,
    start.error,
  );

  // This card draws the run in full, so the shell's capture chip stands down
  // while it is on screen rather than gauging the same import twice.
  useDrawsImportRun(isLiveRun(status.data?.state));

  if (status.isPending) {
    return <p>{t("backfill.loading")}</p>;
  }
  if (status.isError) {
    // The status read failing must not block the wizard: the nightly sweep
    // still runs; the user just loses the live view here.
    return <p>{t("backfill.statusUnavailable")}</p>;
  }

  const run = status.data;
  if (fileMode) {
    return (
      <HistoryFileImport
        mailbox={{ provider, id: connectionId }}
        onBack={() => setFileMode(false)}
        onStarted={() => {
          importRun.leaveSetup();
          setFileMode(false);
        }}
      />
    );
  }
  if (importRun.isSetup) {
    return (
      <BackfillSetup
        window={window}
        onWindowChange={setWindow}
        unsupported={unsupported}
        narrowing={narrowing}
        previewPending={preview.isPending || importRun.foldersLoading}
        previewData={preview.data}
        offeredWindows={run?.offered_windows}
        previewErrorMessage={
          preview.isError ? problemMessageOf(preview.error, t) : null
        }
        startPending={start.isPending}
        startBlocked={importRun.foldersLoading}
        startErrorMessage={
          start.isError ? problemMessageOf(start.error, t) : null
        }
        onStart={() =>
          importRun.begin(
            window,
            onClose,
            includeInternal ? internalOffer?.preview_token : undefined,
          )
        }
        folderChoice={
          <FolderChoice
            folders={importRun.folders}
            partial={importRun.foldersPartial}
            failed={importRun.foldersFailed}
            retrying={importRun.foldersRetrying}
            onRetry={importRun.retryFolders}
            picked={importRun.folderIds}
            disabled={start.isPending}
            onChange={importRun.setFolderIds}
          />
        }
        internalHistory={
          <InternalMailHistoryChoice
            offer={internalOffer}
            checked={includeInternal}
            disabled={start.isPending}
            onChange={(next) =>
              setInternalConsent(
                next ? (internalOffer?.preview_token ?? null) : null,
              )
            }
          />
        }
        onSkip={onClose}
        onPickFile={provider === "graph" ? () => setFileMode(true) : undefined}
        baseline={baseline}
      />
    );
  }

  return (
    <RunView
      run={run}
      cancelling={cancel.isPending}
      cancelError={cancel.isError ? problemMessageOf(cancel.error, t) : null}
      onCancel={() => cancel.mutate()}
      onRestart={() => importRun.restart(run)}
      onResume={() =>
        run.file_ref
          ? startFile.mutate({
              fileRef: run.file_ref,
              folderIds: run.folder_ids ?? [],
            })
          : importRun.resume(run)
      }
      resuming={start.isPending || startFile.isPending}
      resumeError={resumeErrorOf(start, startFile, run.file_ref, t)}
    />
  );
}

// The window-picker + scope-preview + explicit-start setup screen, shown
// while no run has ever started. Split out of BackfillPanel so the several
// independent honest states here (loading the scope, a generic preview/start
// failure, a refused narrowing, and the connector_unsupported capability
// statement) don't all pile into one function's complexity budget.
function BackfillSetup({
  window,
  onWindowChange,
  unsupported,
  narrowing,
  previewPending,
  previewData,
  offeredWindows,
  previewErrorMessage,
  startPending,
  startBlocked = false,
  startErrorMessage,
  onStart,
  onSkip,
  onPickFile,
  baseline,
  folderChoice,
  internalHistory,
}: {
  window: ImportWindow;
  onWindowChange: (w: ImportWindow) => void;
  unsupported: boolean;
  narrowing: boolean;
  previewPending: boolean;
  previewData: components["schemas"]["BackfillPreview"] | undefined;
  /** The windows this installation admits; absent means the whole set. */
  offeredWindows: readonly ImportWindow[] | undefined;
  previewErrorMessage: string | null;
  startPending: boolean;
  /** The folder listing is still on its way, so a start now would skip it. */
  startBlocked?: boolean;
  startErrorMessage: string | null;
  onStart: () => void;
  onSkip: () => void;
  /** Offers the Outlook data file path; absent for a provider with none. */
  onPickFile?: () => void;
  baseline?: ReactNode;
  folderChoice?: ReactNode;
  internalHistory?: ReactNode;
}) {
  const t = useT();

  // A provider with no Backfiller behind it (IMAP today) can't run this op at
  // all, whichever window is picked. The answer is a capability statement, not
  // a retryable error inside the rest of the setup form.
  if (unsupported) {
    return (
      <Panel>
        <PanelBody>
          <p>{t("backfill.unsupportedNote")}</p>
        </PanelBody>
      </Panel>
    );
  }

  return (
    <Panel actions={<Button onClick={onSkip}>{t("backfill.skip")}</Button>}>
      <PanelBody className="form-stack">
        <p>{t("backfill.intro")}</p>
        <ImportWindowPicker
          value={window}
          onChange={onWindowChange}
          preview={previewData}
          offered={offeredWindows}
        />
        <p className="t-caption">{t("backfill.extendNote")}</p>
        {baseline}
        {folderChoice}
        {internalHistory}
        {onPickFile && (
          <Button onClick={onPickFile}>{t("backfill.pstCta")}</Button>
        )}
        {previewErrorMessage && <ErrorLine>{previewErrorMessage}</ErrorLine>}
        <EstimateCard
          preview={previewData}
          window={window}
          counting={previewPending && !previewData}
          starting={startPending}
          blocked={startBlocked}
          onStart={onStart}
        />
        {startErrorMessage && (
          <ErrorLine>
            {narrowing ? t("backfill.narrowingNote") : startErrorMessage}
          </ErrorLine>
        )}
      </PanelBody>
    </Panel>
  );
}

// EstimateCard is the consent surface. It shows whatever is known about the
// scope, and the verb that acts on it.
//
// The verb stands in every scope state: counted, still counting, or refused.
// The window bounds the run and the estimate only describes it. A slow or
// failed count is a reason to say so, never to withhold the import.
export function EstimateCard({
  preview,
  window,
  counting,
  starting,
  blocked = false,
  onStart,
}: {
  preview: components["schemas"]["BackfillPreview"] | undefined;
  /** The period the reader picked: the scope the card leads with. */
  window: ImportWindow;
  /** No estimate for this window yet and one is on its way. A refused estimate
   *  is neither: its sentence is already above the card. */
  counting: boolean;
  starting: boolean;
  /** Start waits: something the import reads is still loading. */
  blocked?: boolean;
  onStart: () => void;
}) {
  const t = useT();
  return (
    <div className="backfill-estimate">
      {counting && <p>{t("backfill.previewLoading")}</p>}
      {/* THE WINDOW FIRST. What the mailbox owner consents to is a period of their own
          mailbox; the count describes that period and is not the thing being
          agreed to. It also degrades better: the scope sentence is true while
          the count is still arriving, or when it never does. */}
      <p>
        {t("backfill.scopeIs", {
          window: t(labelFor(IMPORT_WINDOW_LABELS, window)),
        })}
      </p>
      <EstimateLines preview={preview} />
      <Button
        variant="primary"
        pending={starting}
        disabled={blocked}
        busyLabel={t("backfill.starting")}
        onClick={onStart}
      >
        {t("backfill.startCta")}
      </Button>
    </div>
  );
}
