// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CircleCheck, CircleX } from "lucide-react";
import type { HTMLAttributes, ReactNode } from "react";
import { formatPercent } from "../format/format";
import { useLocale, useT } from "../i18n";
import { ProbabilityRing } from "./probabilityring";
import { useTooltip, useTruncationTooltip } from "./tooltip";

// The stage's usual chance, at the head's far edge. It is the stage's default
// and each deal may carry its own, which the tip says.
export function StageChance({ percent }: Readonly<{ percent: number }>) {
  const t = useT();
  const { locale } = useLocale();
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(
    t("board.chanceTip"),
  );
  return (
    <span className="prob" ref={ref} {...trigger}>
      {t("board.chance", { percent: formatPercent(percent / 100, locale) })}
      {tip}
    </span>
  );
}

// The glyph before a stage's name: its usual chance as a ring, or what a closed
// stage holds. The head's far edge states the percent, so the glyph is silent.
export function StageMark({
  money,
}: Readonly<{ money: { probabilityPct: number; closed?: "won" | "lost" } }>) {
  if (money.closed) {
    const Glyph = money.closed === "won" ? CircleCheck : CircleX;
    return (
      <span className="board-col-mark" data-closed={money.closed}>
        <Glyph aria-hidden="true" />
      </span>
    );
  }
  return (
    <span className="board-col-mark">
      <ProbabilityRing percent={money.probabilityPct} glyph />
    </span>
  );
}

// A stage name is data of any length, so once its head cuts it short the head
// shows it whole on hover and on focus.
export function ColumnHead({
  label,
  fold,
  children,
}: Readonly<{
  label: string;
  fold: HTMLAttributes<HTMLDivElement>;
  children: ReactNode;
}>) {
  const { ref, trigger, tip } = useTruncationTooltip<HTMLDivElement>(label);
  return (
    <div
      ref={ref}
      className="board-col-head"
      {...trigger}
      {...fold}
      // A head that folds is a button named by this text already.
      aria-describedby={fold.role ? undefined : trigger["aria-describedby"]}
    >
      {children}
      {tip}
    </div>
  );
}
