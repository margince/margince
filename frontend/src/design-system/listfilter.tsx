import { ChevronDown, MoreVertical, UserRound } from "lucide-react";
import {
  type ComponentProps,
  Fragment,
  type ReactNode,
  useId,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import { holdsEveryWord, searchWords } from "../format/collate";
import { useT } from "../i18n";
import { Radio } from "./atoms";
import { ChipValueList } from "./listfiltervalues";
import { Menu, useAnchoredMenu } from "./listmenu";
import type { FilterRowSegment, ListChip } from "./listsurface.dials";
import { useStepFocus, ValueRow, ViewStep } from "./listviewmenu";
import { PopoverSheet } from "./popover";
import "./listtable.css";
import { useTruncationTooltip } from "./tooltip";

/** Every attribute, an applied one showing its value, then the picked one's
 * values; a pick or a delete returns to the attributes. */
export function FilterStep({
  chips,
  chosen,
  labelFor,
  onPick,
  onDelete,
  back,
}: Readonly<{
  chips: readonly ListChip[];
  chosen: Readonly<Record<string, string>>;
  /** The label a searched value was picked under, while it still applies. */
  labelFor: (key: string, value: string) => string | undefined;
  onPick: (key: string, value: string, label: string) => void;
  onDelete: (key: string) => void;
  /** The way back to the View panel; absent where the step is the whole
   *  drawer, which names itself. */
  back?: () => void;
}>) {
  const t = useT();
  const [attributeKey, setAttributeKey] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const wrap = useRef<HTMLDivElement>(null);
  const arrive = useStepFocus(wrap, attributeKey, "data-filter-row");

  const enter = (key: string) => {
    arrive(key);
    setAttributeKey(key);
  };
  const leave = () => setAttributeKey(null);
  const attribute = chips.find((chip) => chip.key === attributeKey);
  const words = searchWords(query);
  const narrowed = chips.filter((chip) => holdsEveryWord(words, [chip.label]));

  if (attribute) {
    const value = chosen[attribute.key] ?? "";
    return (
      <div ref={wrap}>
        <ViewStep
          head={attribute.label}
          back={{ label: t("table.filterBack"), onBack: leave }}
        >
          <ChipValueList
            chip={attribute}
            value={value}
            onPick={(picked, label) => {
              onPick(attribute.key, picked, label);
              leave();
            }}
          />
          {value && (
            <DeleteFilter
              onDelete={() => {
                onDelete(attribute.key);
                leave();
              }}
            />
          )}
        </ViewStep>
      </div>
    );
  }
  const attributes = (
    <>
      <label className="lt-fsearch">
        <span className="sr-only">{t("table.filterSearch")}</span>
        <input
          type="search"
          className="lt-fsearch-input"
          value={query}
          placeholder={t("table.filterSearch")}
          onChange={(event) => setQuery(event.target.value)}
        />
      </label>
      {narrowed.map((chip, index) => {
        const value = chosen[chip.key] ?? "";
        const heading =
          chip.group !== undefined && chip.group !== narrowed[index - 1]?.group;
        return (
          <Fragment key={chip.key}>
            {heading && <p className="lt-fgroup t-caption">{chip.group}</p>}
            <ValueRow
              label={chip.label}
              value={
                value
                  ? appliedLabel(chip, value, labelFor(chip.key, value))
                  : undefined
              }
              changed={value !== ""}
              data-filter-row={chip.key}
              onClick={() => enter(chip.key)}
            />
          </Fragment>
        );
      })}
    </>
  );
  return (
    <div ref={wrap}>
      {back ? (
        <ViewStep
          head={t("table.filters")}
          back={{ label: t("list.viewMenuBack"), onBack: back }}
        >
          {attributes}
        </ViewStep>
      ) : (
        <fieldset className="lt-vstep" aria-label={t("table.filters")}>
          {attributes}
        </fieldset>
      )}
    </div>
  );
}

/** The words an applied value reads as, wherever the filter stands. */
function appliedLabel(
  chip: ListChip,
  value: string,
  pickedLabel: string | undefined,
): string {
  const active = chip.options.find((option) => option.value === value);
  return active?.label ?? pickedLabel ?? chip.appliedName ?? value;
}

/** Delete filter, in an applied row's menu and at the end of its value step. */
function DeleteFilter({ onDelete }: Readonly<{ onDelete: () => void }>) {
  const t = useT();
  return (
    <button type="button" className="lt-mi" onClick={onDelete}>
      {t("table.deleteFilter")}
    </button>
  );
}

/**
 * The condition segment of an applied filter row. Its menu offers one entry,
 * because the list endpoints compare for equality only. It is still a real
 * menu rather than a disabled label. A second condition can then join it
 * later without a shape change here.
 */
function FilterConditionMenu({
  open,
  onToggle,
  menuHost,
}: Readonly<{
  open: boolean;
  onToggle: () => void;
  menuHost: HTMLElement | null;
}>) {
  const t = useT();
  const group = useId();
  return (
    <MenuSegment
      host={menuHost}
      open={open}
      head={t("table.filterCondition")}
      trigger={
        <button
          type="button"
          className="lt-frow-seg"
          aria-expanded={open}
          onClick={onToggle}
        >
          {t("table.filterIs")}
        </button>
      }
    >
      {/* The one condition, standing. `defaultChecked` and not `checked`,
            because a group of one has no second answer for a change event to
            report: the press closes the menu and nothing else, and a controlled
            radio whose `onChange` can never fire would be a handler that lies
            about what runs. */}
      <Radio
        className="lt-mi"
        name={group}
        defaultChecked
        label={t("table.filterIs")}
        onClick={onToggle}
      />
    </MenuSegment>
  );
}

/**
 * An applied filter, read as one row: the attribute, its condition, its
 * value, and a "⋮" menu to delete it. It is a compound pill rather than a bare
 * chip. A second condition (already possible in FilterConditionMenu) then has
 * somewhere to live without the row changing shape again.
 */
export function FilterRow({
  chip,
  value,
  pickedLabel,
  openSegment,
  onToggleSegment,
  onPick,
  onDelete,
  menuHost = null,
}: Readonly<{
  chip: ListChip;
  value: string;
  /**
   * What the reader picked, when the chip searched for it rather than listing
   * it. A searched chip carries no `options` to look the value back up in, so
   * without this the row would name a company by its id.
   */
  pickedLabel?: string;
  openSegment: FilterRowSegment | null;
  onToggleSegment: (segment: FilterRowSegment) => void;
  onPick: (value: string, label: string) => void;
  onDelete: () => void;
  /**
   * Where the row's menus are drawn instead of under their segments: a row in
   * a sideways scroller would clip them.
   */
  menuHost?: HTMLElement | null;
}>) {
  const t = useT();
  const valueLabel = appliedLabel(chip, value, pickedLabel);
  const { ref, trigger, tip } =
    useTruncationTooltip<HTMLButtonElement>(valueLabel);
  const more = (
    <MenuSegment
      host={menuHost}
      open={openSegment === "menu"}
      head={chip.label}
      align="right"
      trigger={
        <button
          type="button"
          className="lt-frow-more"
          aria-label={t("table.filterMore", { filter: chip.label })}
          aria-expanded={openSegment === "menu"}
          onClick={() => onToggleSegment("menu")}
        >
          <MoreVertical size={14} strokeWidth={1.8} aria-hidden="true" />
        </button>
      }
    >
      <DeleteFilter onDelete={onDelete} />
    </MenuSegment>
  );
  // A flag has one value, its own name, so "Stalled is Stalled" says it once.
  if (chip.flag) {
    return (
      <fieldset className="lt-frow lt-frow-flag" aria-label={chip.label}>
        <span className="lt-frow-attr">{chip.label}</span>
        {more}
      </fieldset>
    );
  }
  return (
    <fieldset className="lt-frow" aria-label={`${chip.label}: ${valueLabel}`}>
      <span className="lt-frow-attr">{chip.label}</span>
      <FilterConditionMenu
        open={openSegment === "cond"}
        onToggle={() => onToggleSegment("cond")}
        menuHost={menuHost}
      />
      <MenuSegment
        host={menuHost}
        open={openSegment === "value"}
        head={chip.label}
        trigger={
          <button
            type="button"
            className="lt-frow-seg lt-frow-value"
            ref={ref}
            {...trigger}
            aria-expanded={openSegment === "value"}
            onClick={() => onToggleSegment("value")}
          >
            <span className="lt-frow-valuetext">
              <WholeWords text={valueLabel} />
            </span>
            {tip}
          </button>
        }
      >
        <ChipValueList chip={chip} value={value} onPick={onPick} />
      </MenuSegment>
      {more}
    </fieldset>
  );
}

// One segment of the row and its menu. The menu is drawn under the folded line
// when the row gives a `host`, and otherwise portalled and fixed beside the
// segment (`useAnchoredMenu`).
function MenuSegment({
  host,
  trigger,
  align = "left",
  children,
  ...menu
}: Readonly<
  {
    host: HTMLElement | null;
    trigger: ReactNode;
  } & Omit<ComponentProps<typeof Menu>, "anchored">
>) {
  const { holdTrigger, layer, anchored } = useAnchoredMenu(
    menu.open && !host,
    align,
  );
  const drawn = (
    <Menu {...menu} align={align} anchored={host ? undefined : anchored}>
      {children}
    </Menu>
  );
  const into = host ?? layer;
  return (
    <span className="lt-menu-wrap" ref={holdTrigger}>
      {trigger}
      {into && createPortal(drawn, into)}
    </span>
  );
}

// A short line may break the value only at its spaces: "1001–5000" would
// otherwise break at its dash and read as two figures.
function WholeWords({ text }: Readonly<{ text: string }>) {
  let offset = 0;
  return text.split(" ").map((word, index) => {
    const key = offset;
    offset += word.length + 1;
    return (
      <Fragment key={key}>
        {index > 0 && " "}
        <span className="lt-frow-word">{word}</span>
      </Fragment>
    );
  });
}

/**
 * A filter that stands on the toolbar as its own button (Owner), naming the
 * value it holds. Its panel is the same value list an applied row opens.
 */
export function PinnedFilter({
  chip,
  value,
  pickedLabel,
  open,
  onOpenChange,
  onPick,
}: Readonly<{
  chip: ListChip;
  value: string;
  pickedLabel?: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onPick: (value: string, label: string) => void;
}>) {
  const face = value ? appliedLabel(chip, value, pickedLabel) : chip.label;
  // In a menu wrap, so the surface's outside-click close spares its trigger.
  return (
    <span className="lt-menu-wrap">
      <PopoverSheet
        label={
          <>
            <UserRound strokeWidth={1.5} aria-hidden="true" />
            <span className="lt-pin-face">{face}</span>
            <span className="sr-only">{value ? `, ${chip.label}` : ""}</span>
            <ChevronDown className="lt-caret" aria-hidden="true" />
          </>
        }
        title={chip.label}
        variant="ghost"
        className={value ? "lt-pin on" : "lt-pin"}
        panelClassName="lt-vpopover"
        fit
        open={open}
        onOpenChange={onOpenChange}
      >
        <div className="lt-vpanel">
          <ChipValueList
            chip={chip}
            value={value}
            onPick={(picked, label) => {
              onPick(picked, label);
              onOpenChange(false);
            }}
          />
        </div>
      </PopoverSheet>
    </span>
  );
}
