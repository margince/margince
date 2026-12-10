// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Camera, FileText, IdCard } from "lucide-react";
import { type ReactNode, useCallback, useId } from "react";
import { AppLink } from "../design-system/applink";
import { Badge, Field } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { FileDropzoneControl } from "../design-system/filedropzone";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import {
  CARD_PHOTO_MAX_CARDS,
  isCardPhoto,
  VCARD_ACCEPT,
  VCARD_FILE_ACCEPT,
} from "./vcardimport.files";
import { VCARD_IMPORT_HREF } from "./vcardimportlink";
import "./vcardimport.css";

/** What the drawer offers before a file is picked: the file field, then the two
 * ways in and what each does with a card. A company's import takes vCards only,
 * because a photo's cards are filed under no company. */
export function VCardIntake({
  companyId,
  onPick,
}: Readonly<{ companyId: string | undefined; onPick: (file: File) => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const waysId = useId();
  const forCompany = companyId !== undefined;
  return (
    <div className="vcard-import-intake">
      {/* The zone's own sentence says what the label would; the label stays the input's name. */}
      <Field
        label={t(
          forCompany ? "vcardImport.fileLabelVcard" : "vcardImport.fileLabel",
        )}
        labelHidden
      >
        {(control) => (
          <FileDropzoneControl
            control={control}
            icon={IdCard}
            pasteable
            emptyLabel={t(
              forCompany ? "vcardImport.dropVcard" : "vcardImport.drop",
            )}
            choose={t("vcardImport.choose")}
            hint={t(
              forCompany ? "vcardImport.acceptsVcard" : "vcardImport.accepts",
            )}
            accept={forCompany ? VCARD_FILE_ACCEPT : VCARD_ACCEPT}
            onPick={onPick}
          />
        )}
      </Field>
      <div className="vcard-import-ways-section">
        <p id={waysId} className="t-name">
          {t("vcardImport.ways")}
        </p>
        <ul className="vcard-import-ways" aria-labelledby={waysId}>
          <li>
            <FileText className="vcard-import-way-glyph" aria-hidden="true" />
            <div className="vcard-import-way">
              <p className="vcard-import-way-head">
                <span className="t-name">{t("vcardImport.way.vcard")}</span>
                <Badge job="status">{t("vcardImport.way.vcardBadge")}</Badge>
              </p>
              <p className="t-caption">{t("vcardImport.way.vcardBody")}</p>
            </div>
          </li>
          {forCompany ? (
            <li className="vcard-import-way-aside">
              <p className="t-caption">
                {t("vcardImport.way.photoCompany")}{" "}
                <AppLink href={VCARD_IMPORT_HREF}>
                  {t("vcardImport.way.photoCompanyLink")}
                </AppLink>
              </p>
            </li>
          ) : (
            <li>
              <Camera className="vcard-import-way-glyph" aria-hidden="true" />
              <div className="vcard-import-way">
                <p className="vcard-import-way-head">
                  <span className="t-name">{t("vcardImport.way.photo")}</span>
                  <Badge job="status" tone="ai">
                    {t("vcardImport.way.photoBadge")}
                  </Badge>
                </p>
                <p className="t-caption">
                  {t("vcardImport.way.photoBody", {
                    max: formatNumber(CARD_PHOTO_MAX_CARDS, locale),
                  })}
                </p>
              </div>
            </li>
          )}
        </ul>
      </div>
    </div>
  );
}

/** A card photo with what became of it beside it, so the reader sees which
 * picture the words are about. */
export function PhotoBeside({
  file,
  children,
}: Readonly<{ file: File; children: ReactNode }>) {
  const t = useT();
  const showPhoto = useCallback(
    (img: HTMLImageElement | null) => {
      if (!img) return;
      const url = URL.createObjectURL(file);
      img.src = url;
      return () => URL.revokeObjectURL(url);
    },
    [file],
  );
  return (
    <div className="vcard-import-reading">
      <img
        className="vcard-import-thumb"
        alt={t("vcardImport.photoAlt", { name: file.name })}
        ref={showPhoto}
      />
      {children}
    </div>
  );
}

/** The drawer while one file is being imported. A photo shows beside the
 * notice, so the reader sees which picture the minute of reading is for. */
export function VCardReading({ file }: Readonly<{ file: File }>) {
  const t = useT();
  if (!isCardPhoto(file)) {
    return (
      <Callout
        tone="info"
        kind="outcome"
        busy
        title={t("vcardImport.readingFile", { name: file.name })}
      />
    );
  }
  return (
    <PhotoBeside file={file}>
      <Callout
        tone="ai"
        kind="outcome"
        busy
        title={t("vcardImport.readingPhoto")}
      >
        {t("vcardImport.readingPhotoBody")}
      </Callout>
    </PhotoBeside>
  );
}
