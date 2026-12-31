// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useRef, useState } from "react";
import { Modal } from "../../design-system/atoms";
import { ChipFace, chipClass } from "../../design-system/chipface";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Check, TriangleAlert } from "../../design-system/icons";
import { Popover } from "../../design-system/popover";
import { SourceReceipt } from "../../design-system/sourcereceipt";
import { formatDateAbbrev } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import {
  type FactCheck,
  factFieldLabelKey,
  isConfirmedFact,
} from "../../lib/factview";
import { useViewerZone } from "../../lib/viewerzone";
import { useFoldedViewport } from "../../lib/viewport";
import type { FactActs } from "./companyfactacts";
import {
  type CompanyFact,
  FactKindIcon,
  FactReason,
  FactVerbs,
  factWords,
  useFactSource,
} from "./companyfactparts";

export type FactFace = "chip" | "line";

/**
 * One fact as a press: a chip, or a line for a value that is a sentence. It
 * opens the fact's receipt and verbs beside it, or as a sheet on a phone.
 */
export function FactPress({
  fact,
  check,
  face,
  canEdit,
  acts,
  onOpenHistory,
}: Readonly<{
  fact: CompanyFact;
  check?: FactCheck;
  face: FactFace;
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
}>) {
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  const phone = useFoldedViewport();
  const titleId = useId();
  const press = useRef<HTMLButtonElement>(null);
  const change = (next: boolean) => {
    if (next) acts.forget();
    setOpen(next);
  };
  const look =
    face === "line"
      ? "co-fact-line"
      : `${chipClass({ "chip-wrap": true })} co-fact-chip`;
  const className = check ? `${look} co-fact-flagged` : look;
  const words = factWords(fact, locale);
  const about = {
    fact,
    check,
    canEdit,
    acts,
    onOpenHistory,
    onClose: () => setOpen(false),
  };
  const label = <FactLabel fact={fact} flagged={check !== undefined} />;
  if (!phone) {
    return (
      <Popover
        dialog
        width="wide"
        className={className}
        label={label}
        open={open}
        onOpenChange={change}
      >
        <FactAbout
          {...about}
          title={
            <Heading
              size="small"
              as="h3"
              id={titleId}
              className="co-fact-title"
            >
              {words}
            </Heading>
          }
        />
      </Popover>
    );
  }
  return (
    <>
      <button
        type="button"
        ref={press}
        className={face === "line" ? `popover-trigger ${className}` : className}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => change(true)}
      >
        {label}
      </button>
      <Modal
        intent="drawer"
        fit
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        // A tap does not always focus the chip, so it is named here.
        returnFocusTo={() => press.current}
      >
        <FactAbout
          {...about}
          title={
            <Heading
              size="large"
              as="h2"
              id={titleId}
              className="t-h2 modal-title"
            >
              {words}
            </Heading>
          }
        />
      </Modal>
    </>
  );
}

function FactLabel({
  fact,
  flagged,
}: Readonly<{ fact: CompanyFact; flagged: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const confirmed = isConfirmedFact(fact);
  let mark: ReactNode = null;
  if (flagged) {
    mark = <TriangleAlert size={14} aria-hidden="true" />;
  } else if (confirmed) {
    mark = <Check size={14} className="co-fact-tick" aria-hidden="true" />;
  }
  return (
    <ChipFace mark={mark}>
      {factWords(fact, locale)}
      {mark && (
        <span className="sr-only">
          {" "}
          {t(flagged ? "co.facts.stateToCheck" : "co.facts.stateConfirmed")}
        </span>
      )}
    </ChipFace>
  );
}

function FactAbout({
  fact,
  check,
  canEdit,
  acts,
  onOpenHistory,
  onClose,
  title,
}: Readonly<{
  fact: CompanyFact;
  check?: FactCheck;
  canEdit: boolean;
  acts: FactActs;
  onOpenHistory?: () => void;
  onClose: () => void;
  title: ReactNode;
}>) {
  const t = useT();
  const sourceOf = useFactSource();
  return (
    <div className="co-fact-about">
      <div className="co-fact-about-head">
        <p className="co-fact-of">
          <FactKindIcon field={fact.field} />
          {t(factFieldLabelKey(fact.field))}
        </p>
        {title}
      </div>
      {check && <FactReason check={check} />}
      <ConfirmedLine fact={fact} />
      <SourceReceipt
        source={sourceOf(fact)}
        onOpenHistory={onOpenHistory}
        onLeave={onClose}
      />
      {canEdit && (
        <div className="co-fact-about-foot">
          <FactVerbs
            fact={fact}
            acts={acts}
            flagged={check !== undefined}
            onConfirmed={onClose}
            onLeave={onClose}
          />
          <ErrorLine error={acts.refused.get(fact.id)} />
        </div>
      )}
    </div>
  );
}

// A value a colleague typed already says so in its receipt.
function ConfirmedLine({ fact }: Readonly<{ fact: CompanyFact }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  if (!fact.verified_at || fact.captured_by.startsWith("human:")) {
    return null;
  }
  return (
    <p className="co-fact-confirmed">
      <Check size={14} className="co-fact-tick" aria-hidden="true" />
      {t("evidence.confirmedAt", {
        when: formatDateAbbrev(fact.verified_at, locale, zone),
      })}
    </p>
  );
}
