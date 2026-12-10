// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Camera, FileText, IdCard } from "lucide-react";
import { Badge, Field } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { FileDropzoneControl } from "../design-system/filedropzone";
import { useT } from "../i18n";
import { isCardPhoto, VCARD_ACCEPT } from "./vcardimport.files";
import "./vcardimport.css";

/** What the drawer offers before a file is picked: the file field, then the two
 * ways in and what each does with a card. */
export function VCardIntake({
  companyId,
  onPick,
}: Readonly<{ companyId: string | undefined; onPick: (file: File) => void }>) {
  const t = useT();
  return (
    <div className="vcard-import-intake">
      {/* The zone's own sentence says what the label would; the label stays the input's name. */}
      <Field label={t("vcardImport.fileLabel")} labelHidden>
        {(control) => (
          <FileDropzoneControl
            control={control}
            icon={IdCard}
            pasteable
            emptyLabel={t("vcardImport.drop")}
            choose={t("vcardImport.choose")}
            hint={t("vcardImport.accepts")}
            accept={VCARD_ACCEPT}
            onPick={onPick}
          />
        )}
      </Field>
      <ul className="vcard-import-ways" aria-label={t("vcardImport.ways")}>
        <li>
          <FileText className="vcard-import-way-glyph" aria-hidden="true" />
          <div>
            <p className="vcard-import-way-head">
              <span className="t-name">{t("vcardImport.way.vcard")}</span>
              <Badge job="status">{t("vcardImport.way.vcardBadge")}</Badge>
            </p>
            <p className="t-caption">{t("vcardImport.way.vcardBody")}</p>
          </div>
        </li>
        <li>
          <Camera className="vcard-import-way-glyph" aria-hidden="true" />
          <div>
            <p className="vcard-import-way-head">
              <span className="t-name">{t("vcardImport.way.photo")}</span>
              <Badge job="status" tone="ai">
                {t("vcardImport.way.photoBadge")}
              </Badge>
            </p>
            <p className="t-caption">
              {t(
                companyId === undefined
                  ? "vcardImport.way.photoBody"
                  : "vcardImport.way.photoCompany",
              )}
            </p>
          </div>
        </li>
      </ul>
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
    <div className="vcard-import-reading">
      <img
        className="vcard-import-thumb"
        alt={t("vcardImport.photoAlt", { name: file.name })}
        ref={(img) => {
          if (!img) return;
          const url = URL.createObjectURL(file);
          img.src = url;
          return () => URL.revokeObjectURL(url);
        }}
      />
      <Callout
        tone="ai"
        kind="outcome"
        busy
        title={t("vcardImport.readingPhoto")}
      >
        {t("vcardImport.readingPhotoBody")}
      </Callout>
    </div>
  );
}
