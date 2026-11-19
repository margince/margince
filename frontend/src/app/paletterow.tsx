// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CornerDownLeft, Search, Sparkles } from "lucide-react";
import { Avatar, Badge, BusyMark } from "../design-system/atoms";
import { EmailReference } from "../design-system/emailreference";
import { Eyebrow } from "../design-system/eyebrow";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import type { Command } from "./palette";

const TYPE_KEY: Record<Command["type"], MessageKey> = {
  screen: "palette.typeScreen",
  setting: "palette.typeSetting",
  action: "palette.typeAction",
  record: "palette.typeRecord",
};

/**
 * One destination in the palette list, under the heading of its group when it
 * is the first of a run. The heading sits outside the row: the arrow keys walk
 * rows, and a heading is not somewhere to go.
 */
export function PaletteRow({
  command,
  previous,
  selected,
  onRun,
}: Readonly<{
  command: Command;
  // The row above, which decides whether this one opens a new group.
  previous: Command | undefined;
  selected: boolean;
  onRun: (command: Command) => void;
}>) {
  const t = useT();
  return (
    <>
      {!command.recent &&
        command.group &&
        command.group !== previous?.group && (
          <Eyebrow as="h2" size="xxsmall" className="palette-group">
            {command.group}
          </Eyebrow>
        )}
      <button
        type="button"
        disabled={command.pending}
        aria-busy={command.pending || undefined}
        className={
          selected ? "palette-row t-body selected" : "palette-row t-body"
        }
        onClick={() => onRun(command)}
        ref={(element) => {
          if (selected) {
            element?.scrollIntoView?.({ block: "nearest" });
          }
        }}
      >
        <RowGlyph command={command} />
        {command.cite ? (
          <EmailReference
            subject={command.cite.subject}
            occurredAt={command.cite.occurredAt}
          />
        ) : (
          <>
            <span className="label">{command.label}</span>
            {command.subtitle && (
              <span className="sub t-caption">{command.subtitle}</span>
            )}
          </>
        )}
        {!command.group && <Badge>{t(TYPE_KEY[command.type])}</Badge>}
      </button>
    </>
  );
}

// A record's mark where it has one. Not hidden: the row's name holds what the
// mark prints (WCAG 2.5.3).
function RowGlyph({ command }: Readonly<{ command: Command }>) {
  if (command.pending) return <BusyMark />;
  if (command.mark) {
    return (
      <span className="palette-mark">
        <Avatar
          name={command.mark.name}
          identity={command.mark.identity}
          src={command.mark.logo}
        />
      </span>
    );
  }
  if (command.id === "ask-ai") return <Sparkles aria-hidden />;
  // A saved search refills the box rather than going anywhere.
  if (command.recent?.kind === "query") return <Search aria-hidden />;
  return <CornerDownLeft aria-hidden />;
}
