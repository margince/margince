import { describe, expect, it, vi } from "vitest";
import { clearAll, type QueryDials } from "./listtable.query";

describe("clearAll", () => {
  it("empties the screen's own filters along with the list's", () => {
    const onChipChange = vi.fn();
    const onOwnChange = vi.fn();
    const dials: QueryDials = {
      chips: [],
      chosen: { stage: "s1" },
      onChipChange,
      views: [],
      scopeKey: "",
      own: {
        chips: [
          { key: "home_state", label: "State", allLabel: "Any", options: [] },
          { key: "home_next", label: "Next", allLabel: "Any", options: [] },
        ],
        chosen: { home_state: "stalled" },
        onChange: onOwnChange,
      },
    };
    clearAll(dials);
    expect(onChipChange).toHaveBeenCalledWith("stage", "");
    expect(onOwnChange.mock.calls).toEqual([["home_state", ""]]);
  });
});
