// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the library says in place of its rows: a read that failed, nothing
// saved yet, or nothing left under the cut.

import { Button, EmptyState } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { type Translator, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { NO_TYPE_HITS_LABEL } from "../../lib/filtersaddress";
import { labelFor } from "../../lib/labelfor";
import { ProblemError, problemMessageOf } from "../../lib/problem";
import { isRecord } from "../../lib/problembody";
import { currentParams, replaceDial, replaceParams } from "../../lib/urlstate";
import {
  ARCHIVED_PARAM,
  type LibraryReads,
  SEARCH_PARAM,
  TYPE_PARAM,
} from "./filterslibrary.reads";
import { hiddenBy, type LibraryCut } from "./library";
import { KeptAsLines } from "./librarykinds";
import { RecordTypeChoices } from "./newfilter";

/** Each failed read in its own callout, or both in one whose Retry asks both
 * again: one cause said twice reads as two problems. */
export function ReadsFailed({ reads }: Readonly<{ reads: LibraryReads }>) {
  const t = useT();
  if (reads.viewsFailed && reads.listsFailed) {
    return (
      <ReadFailed
        title={t("filters.library.readsFailed")}
        error={reads.viewsError}
        onRetry={() => {
          reads.retryViews();
          reads.retryLists();
        }}
      />
    );
  }
  return (
    <>
      {reads.viewsFailed && (
        <ReadFailed
          title={t("filters.library.viewsFailed")}
          error={reads.viewsError}
          onRetry={reads.retryViews}
        />
      )}
      {reads.listsFailed && (
        <ReadFailed
          title={t("filters.library.listsFailed")}
          error={reads.listsError}
          onRetry={reads.retryLists}
        />
      )}
    </>
  );
}

function ReadFailed({
  title,
  error,
  onRetry,
}: Readonly<{ title: string; error: unknown; onRetry: () => void }>) {
  const t = useT();
  return (
    <Callout
      tone="danger"
      kind="event"
      title={title}
      actions={<Button onClick={onRetry}>{t("common.retry")}</Button>}
    >
      {causeOf(error, t)}
    </Callout>
  );
}

// Not the problem's title: the server writes the HTTP reason phrase there,
// which names no cause and no way out.
function causeOf(error: unknown, t: Translator): string {
  const generic = t("filters.library.readFailedCause");
  const read =
    error instanceof ProblemError && isRecord(error.problem)
      ? new ProblemError({ ...error.problem, title: undefined })
      : error;
  return problemMessageOf(read, t, generic);
}

/** The live read cannot say whether archived lists exist, so their way in
 * stays here, and `onShowArchived` hands focus to the toggle that then draws. */
export function FirstRun({
  listsOn,
  archivedAsked,
  onShowArchived,
}: Readonly<{
  listsOn: boolean;
  archivedAsked: boolean;
  onShowArchived: () => void;
}>) {
  const t = useT();
  return (
    <EmptyState
      title={t(
        listsOn
          ? "filters.library.firstRunTitle"
          : "filters.library.viewsEmptyTitle",
      )}
      action={
        <>
          <RecordTypeChoices layout="row" />
          {listsOn && !archivedAsked && (
            <p className="library-firstrun-foot">
              <Button
                variant="link"
                onClick={() => {
                  replaceDial(ARCHIVED_PARAM, "1");
                  onShowArchived();
                }}
              >
                {t("filters.library.showArchivedLists")}
              </Button>
            </p>
          )}
        </>
      }
    >
      <p>
        {t(
          listsOn
            ? "filters.library.firstRunBody"
            : "filters.library.viewsEmptyBody",
        )}
      </p>
      <KeptAsLines listsOn={listsOn} />
    </EmptyState>
  );
}

const UNDO_LABEL: Record<"search" | "type" | "both", MessageKey> = {
  search: "filters.library.clearSearch",
  type: "list.showAll",
  both: "filters.library.clearSearchAndType",
};

/** What the library says when the cut leaves nothing, or null when uncut. */
export function useNoHitsSentence(): (cut: LibraryCut) => string | null {
  const t = useT();
  return (cut) => {
    const hidden = hiddenBy(cut);
    if (hidden === null) {
      return null;
    }
    return hidden === "type" && cut.type !== "all"
      ? t(labelFor(NO_TYPE_HITS_LABEL, cut.type))
      : t("filters.library.noHits", { q: cut.q.trim() });
  };
}

/** The undo verb leaves with the row it sits in, so `onUndone` names where
 * focus lands. */
export function NoHits({
  cut,
  onUndone,
}: Readonly<{ cut: LibraryCut; onUndone: () => void }>) {
  const t = useT();
  const said = useNoHitsSentence()(cut);
  const hidden = hiddenBy(cut);
  if (hidden === null || said === null) {
    return null;
  }
  const undo = () => {
    const next = new Map(currentParams());
    if (hidden !== "type") {
      next.delete(SEARCH_PARAM);
    }
    if (hidden !== "search") {
      next.delete(TYPE_PARAM);
    }
    replaceParams(next);
    onUndone();
  };
  return (
    <EmptyState>
      <span className="library-nohits">
        {said}
        <Button variant="link" onClick={undo}>
          {t(UNDO_LABEL[hidden])}
        </Button>
      </span>
    </EmptyState>
  );
}
