// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useRef, useState } from "react";
import type { components } from "../../api/schema";
import { Button, Skeleton, TextInput } from "../../design-system/atoms";
import { Chapter } from "../../design-system/chapter";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { Check, Plus, X } from "../../design-system/icons";
import { QueryStates } from "../../design-system/querystates";
import { useT } from "../../i18n";
import {
  SiteReadAnswer,
  SiteReadVerb,
  useFactsAfterSiteRead,
  useLatestSiteRead,
} from "./companydeepread";
import { factElement, useFactActs } from "./companyfactacts";
import { AddFactDialog, stateable, useAddFact } from "./companyfactadd";
import { FactsCard, FactsPending, useFactView } from "./companyfactcard";
import { useCompanyFacts } from "./companyfacts.query";
import { isTechnicalFact } from "./companytechnical";
import { companyWebsite } from "./companywebsite";
import "./companyfacts.css";

type Company = components["schemas"]["Company"];

/**
 * The facts a website read found and a colleague stated, one row per kind. A
 * technical fact is left out, because the record-keeping chapter shows it.
 */
export function FactsChapter({
  company,
  canEdit,
  onOpenHistory,
}: Readonly<{
  company: Company;
  canEdit: boolean;
  onOpenHistory?: () => void;
}>) {
  const t = useT();
  const stored = useCompanyFacts(company.id);
  const latest = useLatestSiteRead(company.id);
  useFactsAfterSiteRead(company.id, latest.data);
  const view = useFactView();
  const status = useRef<HTMLParagraphElement>(null);
  const { acts, said, dialogs } = useFactActs({ company, anchor: status });
  const [adding, setAdding] = useState(false);
  const added = useRef<string>(null);
  const website = companyWebsite(company);
  const facts = (stored.data ?? []).filter((fact) => !isTechnicalFact(fact));
  return (
    <Chapter
      id="co-facts"
      title={t("co.chapter.facts")}
      answer={<ReadAnswer latest={latest} website={website} />}
      action={
        canEdit ? (
          <div className="co-fact-actions">
            {(website || latest.data) && (
              <SiteReadVerb companyId={company.id} />
            )}
            <Button
              onClick={() => {
                added.current = null;
                setAdding(true);
              }}
            >
              <Plus aria-hidden="true" />
              {t("co.facts.add")}
            </Button>
          </div>
        ) : undefined
      }
    >
      {stored.isPending ? (
        <FactsPending />
      ) : (
        <QueryStates query={stored} pendingLabel={t("co.chapter.facts")} keep>
          <FactsCard
            facts={facts}
            report={latest.data}
            view={view}
            canEdit={canEdit}
            acts={acts}
            onOpenHistory={onOpenHistory}
          />
        </QueryStates>
      )}
      <p className="sr-only" role="status" ref={status}>
        {said}
      </p>
      {canEdit && dialogs}
      {canEdit && (
        <AddFactDialog
          open={adding}
          company={{ id: company.id, is_anchor: company.is_anchor ?? false }}
          onClose={() => setAdding(false)}
          onAdded={(fact) => {
            added.current = fact.id;
            view.reveal(fact);
          }}
          returnFocusTo={() =>
            (added.current && factElement(status.current, added.current)) ||
            null
          }
        />
      )}
    </Chapter>
  );
}

function ReadAnswer({
  latest,
  website,
}: Readonly<{
  latest: ReturnType<typeof useLatestSiteRead>;
  website?: string;
}>) {
  const t = useT();
  if (latest.data === undefined) {
    return latest.isError ? (
      <ErrorLine
        inline
        error={latest.error}
        actions={
          <Button variant="link" onClick={() => latest.refetch()}>
            {t("common.retry")}
          </Button>
        }
      />
    ) : (
      <Skeleton inline width="16rem" label={t("common.loading")} />
    );
  }
  return <SiteReadAnswer website={website} report={latest.data} />;
}

/** One stated value of a kind the surrounding row already names. */
export function AddFactForm({
  companyId,
  anchor,
  canEdit,
  only,
  onDone,
}: Readonly<{
  companyId: string;
  anchor: boolean;
  canEdit: boolean;
  /** The kind, as `category:field`. */
  only: string;
  onDone: () => void;
}>) {
  const t = useT();
  const valueId = useId();
  const [value, setValue] = useState("");
  const add = useAddFact();
  const chosen = stateable(only);
  return (
    <div className="co-facts-add">
      <label className="sr-only" htmlFor={valueId}>
        {t("co.facts.addValue")}
      </label>
      <TextInput
        id={valueId}
        value={value}
        placeholder={t("co.facts.addValue")}
        onChange={(event) => setValue(event.target.value)}
      />
      <IconAction
        label={t("co.facts.addSave")}
        icon={<Check aria-hidden />}
        variant="primary"
        pending={add.isPending}
        reason={refusal(canEdit, value, t)}
        onClick={() => {
          if (!chosen) return;
          add.mutate(
            {
              company: { id: companyId, is_anchor: anchor },
              ...chosen,
              value,
            },
            { onSuccess: onDone },
          );
        }}
      />
      <IconAction
        label={t("co.facts.addCancel")}
        icon={<X aria-hidden />}
        onClick={onDone}
      />
      <ErrorLine inline error={add.error} />
    </div>
  );
}

// Authority first: a reader who may not write this record is not helped by
// being told their form is incomplete.
function refusal(
  canEdit: boolean,
  value: string,
  t: ReturnType<typeof useT>,
): string | undefined {
  if (!canEdit) {
    return t("record.notYoursToChange");
  }
  return value.trim() ? undefined : t("co.facts.addIncomplete");
}
