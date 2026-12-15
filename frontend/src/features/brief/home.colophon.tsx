// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { useT } from "../../i18n";
import "./home.colophon.css";

/** The verb the end line leads on to, such as "Work through 37". */
export type ColophonVerb = Readonly<{
  label: string;
  onPress?: () => void;
  href?: string;
}>;

/**
 * The foot of a paper, across its columns. First the line that says the edition
 * ends here and where the rest goes on. Then the imprint (when it was printed,
 * who wrote it, what it read) and a correction for every part that failed.
 */
export function EditionColophon({
  end,
  verb,
  imprint,
  corrections = [],
}: Readonly<{
  /** "End of today's edition". */
  end: string;
  verb?: ColophonVerb;
  /** Parts of the imprint, each a phrase, parted by a middle dot. */
  imprint: readonly string[];
  /** One sentence for each part of the edition that failed. */
  corrections?: readonly string[];
}>) {
  const t = useT();
  return (
    <footer className="edition-colophon">
      <p className="edition-colophon-end">
        <span>{end}</span>
        {verb && <ColophonLink verb={verb} />}
      </p>
      {imprint.length > 0 && (
        <p className="edition-colophon-imprint">
          {imprint.map((part) => (
            <span key={part}>{part}</span>
          ))}
        </p>
      )}
      {corrections.length > 0 && (
        <p className="edition-colophon-correction">
          <span className="sheet-caps edition-colophon-correction-head">
            {t("home.colophon.correction")}
          </span>{" "}
          {corrections.join(" ")}
        </p>
      )}
    </footer>
  );
}

function ColophonLink({ verb }: Readonly<{ verb: ColophonVerb }>) {
  const words = `${verb.label} ▸`;
  if (verb.href !== undefined) {
    return (
      <AppLink className="quiet-link" href={verb.href}>
        {words}
      </AppLink>
    );
  }
  return (
    <button type="button" className="quiet-link" onClick={verb.onPress}>
      {words}
    </button>
  );
}
