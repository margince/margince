// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Avatar } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { CompanyLogo } from "../../design-system/companylogo";
import { ImageSlot, type ImageSlotVerbs } from "../../design-system/imageslot";
import { Panel, PanelBody } from "../../design-system/panel";
import { SettingDescription } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { storeCompany } from "../../lib/installationcompany";
import { postMultipart } from "../../lib/multipart";
import {
  ProblemError,
  problemCode,
  problemMessageOf,
  unwrap,
} from "../../lib/problem";
import "./companymark.css";

type CompanyProfile = components["schemas"]["CompanyProfile"];

// What the picker offers, and what the server will decode. Both lists say the
// same thing, and this one is the browser's filter only: a drop is not filtered
// by it, and the server refuses what it cannot read either way.
const ACCEPTED_IMAGES =
  "image/png,image/jpeg,image/gif,image/webp,image/svg+xml,image/x-icon";

/**
 * The installation's own marks: what they are now, and what a contact can do
 * about each.
 *
 * TWO of them, because the sidebar shows the company at two widths. The wide
 * mark heads the panel while it is open; the square icon stands in the 56px
 * rail when it is collapsed, where a wordmark is a row of illegible strokes.
 * They are chosen separately and cleared separately, and a company that fills
 * only the wide slot keeps drawing that mark in both — which is what every
 * installation did before the second slot existed.
 *
 * The wide mark is normally the one the website read resolved from the
 * company's own site. This is the other door — for an installation whose site
 * declares no icon, and for the read that resolved the wrong picture. Uploading
 * takes the field: while a contact's own mark stands, a later read leaves it
 * alone. Removing gives it back, so the record returns to its monogram and the
 * next read may resolve one again. Nothing but an upload ever fills the square
 * slot, so it has no read to hold off.
 */
export function CompanyMark({
  profile,
  canEdit,
}: Readonly<{
  profile: CompanyProfile;
  canEdit: boolean;
}>) {
  const t = useT();
  const client = useQueryClient();
  // The response IS the new profile, so it is written straight into the entry
  // this card reads, and /me is refreshed so the rail wears the new mark.
  const settle = (next: CompanyProfile) => {
    storeCompany(client, next);
  };
  const wide = useMarkWrites("/v1/company/logo", deleteWideMark, settle);
  const icon = useMarkWrites("/v1/company/logo/icon", deleteIconMark, settle);
  const hintId = useId();
  const wideRefusalId = useId();
  const iconRefusalId = useId();

  return (
    <Panel title={t("settings.brandTitle")}>
      <PanelBody>
        <div className="brand-slots">
          <MarkSlot
            profile={profile}
            canEdit={canEdit}
            src={profile.logo_url}
            shape="wide"
            name={t("settings.companyMarkWide")}
            hintId={hintId}
            emptyLabel={t("settings.companyMarkEmpty")}
            verbs={{
              edit: t("settings.imageEdit"),
              editLabel: t("settings.companyMarkEditWide"),
              upload: t("settings.companyMarkUploadWide"),
              remove: t("settings.companyMarkRemoveWide"),
            }}
            writes={wide}
            refusalId={wide.refusal ? wideRefusalId : undefined}
          />
          <MarkSlot
            profile={profile}
            canEdit={canEdit}
            src={profile.logo_icon_url}
            shape="square"
            name={t("settings.companyMarkIcon")}
            hintId={hintId}
            emptyLabel={t("settings.companyMarkIconEmpty")}
            verbs={{
              edit: t("settings.imageEdit"),
              editLabel: t("settings.companyMarkEditIcon"),
              upload: t("settings.companyMarkUploadIcon"),
              remove: t("settings.companyMarkRemoveIcon"),
            }}
            writes={icon}
            refusalId={icon.refusal ? iconRefusalId : undefined}
          />
        </div>
        {(wide.refusal || icon.refusal) && (
          <div className="brand-refusals">
            {wide.refusal && (
              <MarkRefusal
                id={wideRefusalId}
                refusal={wide.refusal}
                titles={{
                  upload: t("settings.companyMarkUploadFailedWide"),
                  remove: t("settings.companyMarkRemoveFailedWide"),
                }}
              />
            )}
            {icon.refusal && (
              <MarkRefusal
                id={iconRefusalId}
                refusal={icon.refusal}
                titles={{
                  upload: t("settings.companyMarkUploadFailedIcon"),
                  remove: t("settings.companyMarkRemoveFailedIcon"),
                }}
              />
            )}
          </div>
        )}
        <SettingDescription id={hintId}>
          {t("settings.brandHint")}
        </SettingDescription>
      </PanelBody>
    </Panel>
  );
}

// The removals, spelled at module scope because the typed client keys on the
// path LITERAL: a variable would leave the response `unknown` and the profile
// this write settles unchecked.
async function deleteWideMark(): Promise<CompanyProfile> {
  return unwrap(await api.DELETE("/company/logo"));
}

async function deleteIconMark(): Promise<CompanyProfile> {
  return unwrap(await api.DELETE("/company/logo/icon"));
}

type MarkWrites = ReturnType<typeof useMarkWrites>;

/**
 * The two writes one slot needs. Both slots take exactly the same shape — send
 * a file, or take the mark off — and differ only in which endpoint they reach,
 * so a second copy would be a second set of error and settle paths to keep in
 * step with the first.
 */
function useMarkWrites(
  uploadPath: string,
  removeMark: () => Promise<CompanyProfile>,
  settle: (next: CompanyProfile) => void,
) {
  // One mutation for both verbs, so a slot has one error and a new attempt of
  // either verb clears the last refusal. `null` is the removal.
  const write = useMutation({
    mutationFn: async (file: File | null): Promise<CompanyProfile> => {
      if (file === null) {
        return removeMark();
      }
      const payload = await postMultipart(uploadPath, { file });
      return payload as CompanyProfile;
    },
    onSuccess: settle,
  });
  const verb = write.variables === null ? "remove" : "upload";
  return {
    send: (file: File | null) => write.mutate(file),
    uploading: write.isPending && verb === "upload",
    removing: write.isPending && verb === "remove",
    refusal: write.error === null ? null : { verb, error: write.error },
  } as const;
}

type MarkRefusalState = NonNullable<MarkWrites["refusal"]>;

// The server's sentence is for an API reader; these codes get the reader's language.
const REFUSAL_COPY = new Map<string, MessageKey>([
  ["unsupported_media_type", "settings.companyMarkUnsupported"],
  ["body_too_large", "settings.companyMarkTooLarge"],
  ["svg_text_not_outlined", "settings.companyMarkSvgText"],
  ["svg_not_drawable", "settings.companyMarkSvgNotDrawable"],
  ["too_many_pixels", "settings.companyMarkTooManyPixels"],
]);

// Below the tiles, not inside a slot: a notice in a slot widens it and pushes
// the other tile onto its own row.
function MarkRefusal({
  id,
  refusal,
  titles,
}: Readonly<{
  id: string;
  refusal: MarkRefusalState;
  titles: Record<MarkRefusalState["verb"], string>;
}>) {
  const t = useT();
  const copy = REFUSAL_COPY.get(
    problemCode(
      refusal.error instanceof ProblemError ? refusal.error.problem : null,
    ) ?? "",
  );
  return (
    <div id={id}>
      <Callout tone="danger" kind="outcome" title={titles[refusal.verb]}>
        {copy ? t(copy) : problemMessageOf(refusal.error, t)}
      </Callout>
    </div>
  );
}

// Each slot names its own verbs, so two Edit pills are never one name twice.
function MarkSlot({
  profile,
  canEdit,
  src,
  shape,
  name,
  hintId,
  emptyLabel,
  verbs,
  writes,
  refusalId,
}: Readonly<{
  profile: CompanyProfile;
  canEdit: boolean;
  src?: string | null;
  shape: "wide" | "square";
  name: string;
  hintId: string;
  emptyLabel: string;
  verbs: ImageSlotVerbs;
  writes: MarkWrites;
  refusalId?: string;
}>) {
  return (
    <ImageSlot
      shape={shape}
      filled={Boolean(src)}
      preview={<MarkPreview profile={profile} src={src} />}
      editable={canEdit}
      name={name}
      describedBy={hintId}
      refusalId={refusalId}
      emptyLabel={emptyLabel}
      accept={ACCEPTED_IMAGES}
      verbs={verbs}
      uploading={writes.uploading}
      removing={writes.removing}
      onPick={writes.send}
      onRemove={() => writes.send(null)}
    />
  );
}

// The stored image over the record's own monogram, which is the floor under
// both slots: a company that has chosen no picture has a face rather than a gap.
function MarkPreview({
  profile,
  src,
}: Readonly<{ profile: CompanyProfile; src?: string | null }>) {
  const monogram = (
    <Avatar
      identity={profile.company_id}
      kind="company"
      name={profile.display_name}
      size="md"
    />
  );
  if (!src) {
    return monogram;
  }
  return (
    <CompanyLogo name={profile.display_name} src={src} fallback={monogram} />
  );
}
