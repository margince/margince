// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import type { components } from "../api/schema";
import { Button, EmptyState, Modal, PendingBody } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../design-system/drawerbands";
import { Heading } from "../design-system/heading";
import { WriteRefused } from "../design-system/querystates";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import { companyContactsListKey } from "../lib/companycontacts.keys";
import { postMultipart } from "../lib/multipart";
import { ProblemError } from "../lib/problem";
import { cardPhotoRefusalCopy } from "../lib/problemcodecopy";
import { useMeSettled } from "../lib/writerefusal";
import { EntityRef } from "./entityref";
import { useUnsavedGuard } from "./unsaved";
import { CARD_PHOTO_MAX_CARDS, isCardPhoto } from "./vcardimport.files";
import { PhotoBeside, VCardIntake, VCardReading } from "./vcardimport.intake";
import { takeAnswerFocus, VCardImportReport } from "./vcardimport.report";
import { useVCardImportRefusal } from "./vcardimportlink";
import "./vcardimport.css";

type VCardReport = components["schemas"]["VCardImportReport"];

/** isReport reports whether a body carries the one thing the report renderer
 * needs. It guards against a truncated or wrong answer, not against a server
 * that disagrees with the contract about a field. */
function isReport(body: unknown): body is VCardReport {
  if (typeof body !== "object" || body === null || !("results" in body)) {
    return false;
  }
  return Array.isArray(body.results);
}

/** The vCard import route; a company's Contacts tab names the company in the query. */
function vcardImportPath(companyId: string | undefined): string {
  return companyId === undefined
    ? "/v1/contacts/vcard-import"
    : `/v1/contacts/vcard-import?company_id=${encodeURIComponent(companyId)}`;
}

type ImportAsk = Readonly<{ file: File; companyId: string | undefined }>;

/** useImportVCards posts the file and refreshes the contact lists behind it. */
function useImportVCards() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({
      file,
      companyId,
    }: ImportAsk): Promise<VCardReport> => {
      const payload = await postMultipart(
        isCardPhoto(file)
          ? "/v1/contacts/card-photos"
          : vcardImportPath(companyId),
        { file },
      );
      // A 200 whose body is not a report is a transport fault. Drawn as a
      // report it would say "no cards" about a file whose cards were written.
      if (!isReport(payload)) {
        throw new Error(
          "the import answered with something this app cannot read",
        );
      }
      return payload;
    },
    onSuccess: async (_report, { companyId }) => {
      await client.invalidateQueries({ queryKey: ["contacts"] });
      if (companyId !== undefined) {
        // The company's Contacts tab and its counts read the new employment edges.
        await client.invalidateQueries({
          queryKey: [companyContactsListKey(companyId)],
        });
        await client.invalidateQueries({ queryKey: ["companies"] });
      }
    },
  });
}

/** The business-card import, as a drawer over the list that opened it. Closing
 * it discards the file and the report. */
export function VCardImportDrawer({
  open,
  onClose,
  companyId,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  companyId?: string;
}>) {
  const t = useT();
  const titleId = useId();
  const forId = useId();
  const title = useRef<HTMLHeadingElement>(null);
  return (
    <Modal
      open={open}
      onClose={onClose}
      labelledBy={titleId}
      describedBy={companyId === undefined ? undefined : forId}
      intent="drawer"
      initialFocusTo={() => title.current}
      unsavedBody={t("vcardImport.leaveBody")}
    >
      <DrawerHead>
        <Heading
          size="large"
          id={titleId}
          ref={title}
          tabIndex={-1}
          className="t-h2 modal-title vcard-import-landing"
        >
          {t("vcardImport.title")}
        </Heading>
        {companyId !== undefined && (
          <p id={forId} className="t-sub" data-testid="vcard-import-company">
            {t("vcardImport.forCompany")}{" "}
            <EntityRef kind="company" id={companyId} newTab />
          </p>
        )}
      </DrawerHead>
      <VCardImportFlow companyId={companyId} onClose={onClose} />
    </Modal>
  );
}

/** The drawer's body and foot, mounted afresh on each opening. */
function VCardImportFlow({
  companyId,
  onClose,
}: Readonly<{ companyId: string | undefined; onClose: () => void }>) {
  const t = useT();
  const refusal = useVCardImportRefusal();
  // No file field before the seat's access is read: a file picked then would
  // be sent at once.
  const settled = useMeSettled();
  const importer = useImportVCards();
  // The pick a company's photo refusal answers. Each refused pick draws the
  // callout afresh, so a second photo is announced like the first.
  const [refusedPick, setRefusedPick] = useState<number>();
  const picks = useRef(0);
  const refocus = useRef(false);
  // Leaving mid-flight does not stop the write; it only loses its report.
  useUnsavedGuard(importer.isPending);
  // isPending speaks for the last render, so two drops in one frame both read
  // idle. The ref, set in the handler, refuses the second.
  const inFlight = useRef(false);
  useEffect(() => {
    if (!importer.isPending) inFlight.current = false;
  }, [importer.isPending]);

  const pick = (file: File) => {
    if (importer.isPending || inFlight.current) return;
    // A photo goes to the approval queue, which files its contacts under no
    // company. Saying so beats an import that silently ignores the company.
    const refused = companyId !== undefined && isCardPhoto(file);
    picks.current += 1;
    setRefusedPick(refused ? picks.current : undefined);
    if (refused) {
      importer.reset();
    } else {
      inFlight.current = true;
      importer.mutate({ file, companyId });
    }
  };
  const startNext = () => {
    importer.reset();
    refocus.current = true;
  };
  // The file field is back only on the render after "Import another".
  const takeFocus = (field: HTMLDivElement | null) => {
    if (field && refocus.current) {
      refocus.current = false;
      field.querySelector("input")?.focus();
    }
  };
  const report = importer.isSuccess ? importer.data : undefined;
  const { imported, nothingImported } = outcomeOf(
    report,
    importer.isError || refusedPick !== undefined,
  );

  return (
    <>
      <DrawerBody className="vcard-import-body">
        {!settled ? (
          <PendingBody label={t("vcardImport.title")} />
        ) : importer.isPending ? (
          <VCardReading file={importer.variables.file} />
        ) : (
          <>
            {refusedPick !== undefined && (
              <CompanyPhotoRefused key={refusedPick} />
            )}
            {importer.isError && (
              <ImportFailure
                error={importer.error}
                file={importer.variables.file}
              />
            )}
            {importer.isSuccess && (
              <VCardImportReport
                report={importer.data}
                machineRead={isCardPhoto(importer.variables.file)}
              />
            )}
            {/* A refusal takes the file field's place only: an import already
                sent keeps its report, whatever /me says since. */}
            {refusal !== undefined ? (
              <div data-testid="vcard-import-file">
                <EmptyState>{refusal}</EmptyState>
              </div>
            ) : (
              !imported && (
                <div data-testid="vcard-import-file" ref={takeFocus}>
                  <VCardIntake companyId={companyId} onPick={pick} />
                </div>
              )
            )}
          </>
        )}
      </DrawerBody>
      {!importer.isPending && (imported || nothingImported) && (
        <FlowFoot
          imported={imported}
          onNext={refusal === undefined ? startNext : undefined}
          onClose={onClose}
        />
      )}
    </>
  );
}

/** The way out once the import answered. Nothing imported leaves nothing to be
 * done with, so the drawer offers only Close. */
function FlowFoot({
  imported,
  onNext,
  onClose,
}: Readonly<{
  imported: boolean;
  // Absent when the seat may no longer import.
  onNext: (() => void) | undefined;
  onClose: () => void;
}>) {
  const t = useT();
  if (!imported) {
    return (
      <DrawerFoot className="actions">
        <Button onClick={onClose}>{t("common.close")}</Button>
      </DrawerFoot>
    );
  }
  return (
    <DrawerFoot className="actions">
      {onNext && (
        <Button data-testid="vcard-import-next" onClick={onNext}>
          {t("vcardImport.next")}
        </Button>
      )}
      <Button variant="primary" onClick={onClose}>
        {t("vcardImport.done")}
      </Button>
    </DrawerFoot>
  );
}

/** A photo picked on a company's import, which files its cards under no company. */
function CompanyPhotoRefused() {
  const t = useT();
  return (
    <div
      data-testid="vcard-import-photo-refused"
      className="vcard-import-landing"
      tabIndex={-1}
      ref={takeAnswerFocus}
    >
      <Callout
        tone="warning"
        kind="outcome"
        title={t("vcardImport.companyPhotoTitle")}
      >
        {t("vcardImport.companyPhoto")}
      </Callout>
    </div>
  );
}

/** Why the import failed, beside the photo it was for when it was one. */
function ImportFailure({
  error,
  file,
}: Readonly<{ error: unknown; file: File }>) {
  const t = useT();
  const { locale } = useLocale();
  const photo = isCardPhoto(file);
  const photoCopy =
    photo && error instanceof ProblemError
      ? cardPhotoRefusalCopy(error.problem)
      : undefined;
  const refused = (
    <div
      data-testid="vcard-import-error"
      className="vcard-import-landing"
      tabIndex={-1}
      ref={takeAnswerFocus}
    >
      <WriteRefused
        titleKey="vcardImport.failed"
        error={error}
        message={
          photoCopy &&
          t(photoCopy, {
            max: formatNumber(CARD_PHOTO_MAX_CARDS, locale),
          })
        }
      />
    </div>
  );
  return photo ? <PhotoBeside file={file}>{refused}</PhotoBeside> : refused;
}

// A skipped card wrote nothing and waits on no one, so a report of skips alone
// imported nothing.
const LANDED: ReadonlySet<string> = new Set([
  "created",
  "updated",
  "needs_review",
  "proposed",
]);

/** Whether an answer landed any card, or came back with none landed. */
function outcomeOf(report: VCardReport | undefined, refused: boolean) {
  const imported = (report?.results ?? []).some((card) =>
    LANDED.has(card.outcome),
  );
  return {
    imported,
    nothingImported: refused || (report !== undefined && !imported),
  };
}

/** The import verb on a company's Contacts tab, which draws the drawer it
 *  opens; the import files each new contact under the company. */
export function CompanyVCardImportAction({
  onOpen,
}: Readonly<{ onOpen: () => void }>) {
  const t = useT();
  const refusalId = useId();
  const refusal = useVCardImportRefusal();
  return (
    <>
      <Button
        data-testid="vcard-import"
        reasonId={refusal === undefined ? undefined : refusalId}
        onClick={onOpen}
      >
        {t("vcardImport.action")}
      </Button>
      {refusal !== undefined && (
        <span className="t-caption" id={refusalId}>
          {refusal}
        </span>
      )}
    </>
  );
}
