// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button } from "../../design-system/atoms";
import { Plus } from "../../design-system/icons";
import { Popover } from "../../design-system/popover";
import { useT } from "../../i18n";
import {
  type CoreLibraryType,
  type ObjectTab,
  useObjectTabs,
  useTabWords,
} from "../../lib/filtersaddress";
import { navigate } from "../../lib/router";
import { TypeGlyph } from "./librarykinds";

/**
 * The page's primary verb. With a record type pressed it starts that type's
 * filter. Otherwise it asks which records first: a filter is built over the
 * fields of one type, and there is no neutral one to start on.
 */
export function NewFilterAction({
  type,
}: Readonly<{ type: CoreLibraryType | "all" }>) {
  const t = useT();
  const wordsOf = useTabWords();
  if (type !== "all" && type !== "projects") {
    return (
      <Button variant="primary" onClick={() => startFilter(type)}>
        <Plus aria-hidden />
        {wordsOf(type).newFilter}
      </Button>
    );
  }
  return (
    <Popover
      variant="primary"
      label={
        <>
          <Plus aria-hidden />
          {t("filters.library.newFilter")}
        </>
      }
    >
      <RecordTypeChoices layout="stack" />
    </Popover>
  );
}

/** Which records a new filter is over, each a press that starts it. New
 * filter stacks them; the first-run note lays them out in a row. */
export function RecordTypeChoices({
  layout,
}: Readonly<{ layout: "stack" | "row" }>) {
  const t = useT();
  const wordsOf = useTabWords();
  const tabs = useObjectTabs();
  return (
    <>
      <p className="t-caption">{t("filters.library.whichRecords")}</p>
      <div className={`library-types library-types-${layout}`}>
        {tabs.map((tab) => (
          <Button key={tab} align="start" onClick={() => startFilter(tab)}>
            <TypeGlyph type={tab} />
            {wordsOf(tab).tab}
          </Button>
        ))}
      </div>
    </>
  );
}

function startFilter(tab: ObjectTab) {
  navigate({ screen: "filters", id: tab });
}
