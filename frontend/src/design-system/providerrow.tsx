// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type MouseEvent,
  type ReactNode,
  useContext,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { opensRow } from "../lib/linkclick";
import { type BADGE_TONES, Badge } from "./atoms";
import { ExpanderChevron } from "./disclosure";
import { Heading } from "./heading";
import { IconAction } from "./iconaction";
import "./providerrow.css";

/**
 * The states a connection can be in, as Badge tones. `ai`, `accent`, `info`
 * and `discovery` are left out because blue and violet never mean a status.
 * The caller supplies the words: Not connected is `default`, Syncing `default`
 * with `live`, Connected `success`, Needs attention `warning`, Failed `danger`.
 */
export const PROVIDER_ROW_TONES = [
  "default",
  "success",
  "warning",
  "danger",
] as const satisfies readonly (typeof BADGE_TONES)[number][];

export type ProviderRowTone = (typeof PROVIDER_ROW_TONES)[number];

type ProviderHeadingLevel = "h3" | "h4" | "h5";

// Unset outside a ProviderList, so a lone row stays out of the outline.
const ListHeadingLevel = createContext<ProviderHeadingLevel | undefined>(
  undefined,
);

/**
 * One connected account. It shows the vendor's mark, its name with a status,
 * the account it reads, what it brings in, and the verb that matters now.
 *
 * Use SettingRow for a decision (a label and the control that answers it).
 * Use this for a thing somebody connected. SettingRow cannot draw the mark
 * column or the status beside the name.
 *
 * Every slot is a node so a screen composes its own facts (chips, a sync time)
 * without the row learning what a mailbox is. Copy arrives translated.
 */
export function ProviderRow({
  mark,
  name,
  headingLevel,
  status,
  account,
  facts,
  reason,
  notice,
  attention,
  action,
  menu,
  children,
}: Readonly<{
  /** A ProviderMark, or a line icon for a source with no brand mark. */
  mark: ReactNode;
  name: string;
  /** Makes the name a heading; inside a ProviderList it is one already. */
  headingLevel?: ProviderHeadingLevel;
  status?: Readonly<{ tone: ProviderRowTone; label: string; live?: boolean }>;
  /** The address or account the connection reads, truncated on one line. */
  account?: ReactNode;
  /** One wrapping line of chips and quiet facts such as the last sync. */
  facts?: ReactNode;
  /**
   * Why the row needs someone, in one caption line under the facts. The only
   * place an unreachable account explains itself; its verb is `action`.
   */
  reason?: ReactNode;
  /**
   * A short line that stays on the row even while it is folded, such as the
   * result of a verb just pressed in its menu.
   */
  notice?: ReactNode;
  /**
   * Something under the row needs someone though its status reads fine, such
   * as files that could not be filed. In ProviderRowFolds the row starts open.
   */
  attention?: boolean;
  /** The visible verb: Connect, Reconnect, Set up. Two when both are short. */
  action?: ReactNode;
  /** An OverflowMenu holding every other verb, in words. */
  menu?: ReactNode;
  /** Whatever hangs under the row, aligned to its text column. */
  children?: ReactNode;
}>) {
  const listLevel = useContext(ListHeadingLevel);
  const folds = useContext(FoldContext);
  // An account someone set up has its menu. A row still to set up has none,
  // so it stays flat with what it needs to say before its first verb.
  const fold = useRowFold(
    folds,
    status?.tone,
    attention === true,
    present(menu) && [facts, reason, children].some(present),
  );
  const row = useRef<HTMLDivElement>(null);
  const foldOpen = fold?.open;
  // A row can close without a press, when its status clears. Focus inside it
  // would fall to the page, so it moves to the row's own chevron instead.
  useLayoutEffect(() => {
    const body = row.current?.querySelector<HTMLElement>(".provider-row-fold");
    if (foldOpen !== false || !body?.contains(document.activeElement)) return;
    row.current
      ?.querySelector<HTMLElement>(`[aria-controls="${body.id}"]`)
      ?.focus();
  }, [foldOpen]);
  const head = (
    <>
      <span className="provider-row-mark" aria-hidden="true">
        {mark}
      </span>
      <div className="provider-row-text">
        <div className="provider-row-head">
          {/* One look for the name whether or not it is a heading, so a list
              that mixes the two still reads as one list. */}
          <Heading size="xsmall" as={headingLevel ?? listLevel ?? "span"}>
            {name}
          </Heading>
          {status !== undefined && (
            <Badge tone={status.tone} live={status.live}>
              {status.label}
            </Badge>
          )}
        </div>
        {account !== undefined && (
          <span className="provider-row-account">{account}</span>
        )}
        {notice}
        {fold === undefined && <RowFacts facts={facts} reason={reason} />}
      </div>
    </>
  );
  if (fold === undefined || folds === undefined) {
    return (
      <div className="provider-row">
        {head}
        <RowActions action={action} menu={menu} />
        {children !== undefined && (
          <div className="provider-row-body">{children}</div>
        )}
      </div>
    );
  }
  // The verbs stay on the line, so a Set up or Reconnect never hides. What
  // folds is what the account reads and whatever hangs under it.
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: a pointer shortcut; the row's own chevron is the control.
    // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard reaches the same toggle through the row's chevron.
    <div
      ref={row}
      className="provider-row provider-row-folds"
      data-open={fold.open}
      onClick={(event: MouseEvent<HTMLDivElement>) => {
        if (opensRow(event)) fold.toggle();
      }}
    >
      {head}
      <RowActions
        action={action}
        menu={
          <>
            {menu}
            <IconAction
              label={folds.label(name, fold.open)}
              icon={<ExpanderChevron />}
              disclosure={{ expanded: fold.open, controls: fold.id }}
              onClick={fold.toggle}
            />
          </>
        }
      />
      <div id={fold.id} className="provider-row-fold" hidden={!fold.open}>
        <RowFacts facts={facts} reason={reason} />
        {children}
      </div>
    </div>
  );
}

// Callers gate a slot as `canX && <Button>`, so `false` means nothing there.
function present(slot: ReactNode): boolean {
  return slot !== undefined && slot !== null && slot !== false;
}

function RowFacts({
  facts,
  reason,
}: Readonly<{ facts?: ReactNode; reason?: ReactNode }>) {
  return (
    <>
      {facts !== undefined && <div className="provider-row-facts">{facts}</div>}
      {reason !== undefined && (
        <p className="provider-row-reason t-caption">{reason}</p>
      )}
    </>
  );
}

function RowActions({
  action,
  menu,
}: Readonly<{ action?: ReactNode; menu?: ReactNode }>) {
  if (!action && !menu) return null;
  return (
    <div
      className={
        action
          ? "provider-row-actions"
          : "provider-row-actions provider-row-actions-menu"
      }
    >
      {action}
      {menu}
    </div>
  );
}

type Folds = Readonly<{
  /** Bumped by every Expand all or Collapse all, so each row hears it once. */
  round: number;
  open: boolean;
  /** The chevron's name for one row: show or hide its details. */
  label: (name: string, open: boolean) => string;
}>;

// Unset outside ProviderRowFolds, so every other page keeps its flat rows.
const FoldContext = createContext<Folds | undefined>(undefined);

/**
 * Makes each account under it one line until the reader opens it. Mark, name,
 * status, account and verbs stay on the line. The facts and whatever hangs
 * under the row fold behind a chevron, except its notice. A row that needs
 * someone, by its status or its `attention`, starts open.
 * `open` with a new `round` opens or closes them all (an Expand all link).
 */
export function ProviderRowFolds({
  open,
  round,
  label,
  children,
}: Readonly<{
  open: boolean;
  round: number;
  label: (name: string, open: boolean) => string;
  children: ReactNode;
}>) {
  return (
    <FoldContext.Provider value={{ open, round, label }}>
      {children}
    </FoldContext.Provider>
  );
}

function useRowFold(
  folds: Folds | undefined,
  tone: ProviderRowTone | undefined,
  attention: boolean,
  hasFold: boolean,
) {
  const id = useId();
  // The reader's own press, kept until the next Expand all or Collapse all.
  const [own, setOwn] = useState<Readonly<{ round: number; open: boolean }>>({
    round: -1,
    open: false,
  });
  if (folds === undefined || tone === undefined || !hasFold) return undefined;
  // Before any Expand all, a row that needs someone stands open, also when it
  // turns that way later. After one, a row follows it until pressed.
  const needsSomeone = attention || tone === "warning" || tone === "danger";
  const unpressed = folds.round === 0 ? needsSomeone : folds.open;
  const open = own.round === folds.round ? own.open : unpressed;
  return {
    id,
    open,
    toggle: () => setOwn({ round: folds.round, open: !open }),
  };
}

/**
 * Rows of ProviderRow, with the hairline between them owned here, as SettingList
 * does. Each name is an `h3`, the level under a panel's title. A deeper list
 * says `h4`, or `h5` under a group head; a row's own `headingLevel` wins.
 */
export function ProviderList({
  headingLevel = "h3",
  verbsAtEnd = false,
  children,
}: Readonly<{
  headingLevel?: ProviderHeadingLevel;
  /** On a phone too, a row's verbs end at the right edge: beside the text
   *  where both fit, else under it. For rows whose verbs are short. */
  verbsAtEnd?: boolean;
  children: ReactNode;
}>) {
  return (
    <ListHeadingLevel.Provider value={headingLevel}>
      <div
        className={
          verbsAtEnd ? "provider-list provider-list-verbs-end" : "provider-list"
        }
      >
        {children}
      </div>
    </ListHeadingLevel.Provider>
  );
}

/** A line about the rows of a ProviderList, such as why they offer no verbs.
 *  It sits between the rows, so it takes a row's block padding. */
export function ProviderListNote({
  id,
  children,
}: Readonly<{ id?: string; children: ReactNode }>) {
  return (
    <p id={id} className="provider-list-note t-caption">
      {children}
    </p>
  );
}
