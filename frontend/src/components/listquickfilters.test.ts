import { describe, expect, it } from "vitest";
import type { ListChip } from "../design-system/listsurface";
import { chipStated } from "../design-system/listsurface.dials";
import { translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import type { QuickFilterSpec } from "./listquery";
import { groupedChips } from "./listqueryviews";
import { quickFilterRow } from "./listquickfilters";

const t = (key: MessageKey, params?: Record<string, string>) =>
  translate("en", key, params);

const CHIPS: readonly ListChip[] = [
  {
    key: "status",
    label: "Status",
    allLabel: "Any status",
    options: [{ value: "open", label: "Open" }],
  },
  {
    key: "close_day",
    label: "Close date",
    allLabel: "Any time",
    options: [{ value: "before_today", label: "Before today" }],
  },
  {
    key: "owner",
    label: "Owner",
    allLabel: "Anyone",
    options: [
      { value: "owner_id:me", label: "You" },
      { value: "unassigned:true", label: "Unassigned" },
    ],
  },
];

const OVERDUE: QuickFilterSpec = {
  label: "deals.quickOverdue",
  filters: { status: "open", close_day: "before_today" },
};
const UNASSIGNED: QuickFilterSpec = {
  label: "list.filterOwnerUnassigned",
  filters: { unassigned: "true" },
};
// No chip offers `stalled`, so a press could put on a filter nothing shows.
const STALLED: QuickFilterSpec = {
  label: "deals.filterStalled",
  filters: { stalled: "true" },
};

function row(
  filters: Readonly<Record<string, string>>,
  litTab?: Readonly<Record<string, string>>,
) {
  const next: Record<string, string>[] = [];
  const drawn = quickFilterRow({
    specs: [OVERDUE, UNASSIGNED, STALLED],
    chips: CHIPS,
    filters,
    litTab,
    t,
    onFilters: (step) => next.push(step(filters)),
  });
  return { ...drawn, next };
}

describe("a list's quick filters", () => {
  it("offers only a quick filter whose every filter has a chip", () => {
    expect(row({}).quick.map((quick) => quick.label)).toEqual([
      "Overdue",
      "Unassigned",
    ]);
  });

  it("is pressed only while every filter it stands for applies", () => {
    expect(row({ status: "open" }).quick[0]?.pressed).toBe(false);
    expect(
      row({ status: "open", close_day: "before_today" }).quick[0]?.pressed,
    ).toBe(true);
  });

  it("puts its filters on with a press, beside the ones already there", () => {
    const pressed = row({ owner_id: "me" });
    pressed.quick[0]?.onToggle();
    expect(pressed.next).toEqual([
      { owner_id: "me", status: "open", close_day: "before_today" },
    ]);
  });

  it("swaps a composite chip's parameter instead of stacking a second one", () => {
    const pressed = row({ owner_id: "me" });
    pressed.quick[1]?.onToggle();
    expect(pressed.next).toEqual([{ unassigned: "true" }]);
  });

  it("takes only its own filters off when pressed again", () => {
    const pressed = row({
      status: "open",
      close_day: "before_today",
      owner_id: "me",
    });
    pressed.quick[0]?.onToggle();
    expect(pressed.next).toEqual([{ owner_id: "me" }]);
  });

  it("states the lit tab's filters and each pressed quick filter's", () => {
    expect(
      row(
        { status: "open", close_day: "before_today", owner_id: "me" },
        {
          owner_id: "me",
        },
      ).stated,
    ).toEqual({ owner_id: "me", status: "open", close_day: "before_today" });
    expect(row({ status: "open" }).stated).toEqual({});
  });
});

describe("a stated filter's applied row", () => {
  const owner = CHIPS[2] as ListChip;

  it("reads a composite value under the parameter it names", () => {
    expect(chipStated(owner, "unassigned:true", { unassigned: "true" })).toBe(
      true,
    );
    expect(chipStated(owner, "unassigned:true", { owner_id: "me" })).toBe(
      false,
    );
  });

  it("reads a plain value under the chip's own key", () => {
    const status = CHIPS[0] as ListChip;
    expect(chipStated(status, "open", { status: "open" })).toBe(true);
    expect(chipStated(status, "open", {})).toBe(false);
  });
});

describe("the Filters step's groups", () => {
  it("orders the chips by the groups and puts the rest under Other", () => {
    const grouped = groupedChips(
      CHIPS,
      [
        { label: "deals.filterGroupOwnership", keys: ["owner"] },
        { label: "deals.filterGroupPipeline", keys: ["close_day"] },
      ],
      t,
    );
    expect(grouped.map((chip) => [chip.key, chip.group])).toEqual([
      ["owner", "Ownership"],
      ["close_day", "Pipeline"],
      ["status", "Other"],
    ]);
  });

  it("leaves a list with no groups as it was", () => {
    expect(groupedChips(CHIPS, [], t)).toBe(CHIPS);
  });
});
