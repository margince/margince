/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { momentShort, ScheduleMenu } from "./composeschedule";
import { ScheduleDialog } from "./composescheduledialog";

const ZONE = "Europe/Berlin";
// Monday 14 September 2026, 14:30 in Berlin: 08:00, 09:00 and 13:00 are past.
const AFTERNOON = new Date("2026-09-14T12:30:00Z");
// 18:00 in Berlin: every hour today is past.
const EVENING = new Date("2026-09-14T16:00:00Z");

function Dialog({
  now,
  sendAt = "",
  zone = ZONE,
  sampledAt,
  onChoose = () => {},
}: Readonly<{
  now: Date;
  sendAt?: string;
  zone?: string;
  sampledAt?: number;
  onChoose?: (next: string) => void;
}>) {
  const [chosen, setChosen] = useState(sendAt);
  return (
    <LocaleProvider initial="en">
      <ScheduleDialog
        open
        onClose={() => {}}
        sendAt={chosen}
        timezone={zone}
        onChoose={(next) => {
          setChosen(next);
          onChoose(next);
        }}
        now={now}
        sampledAt={sampledAt}
      />
    </LocaleProvider>
  );
}

async function openPicker(
  now: Date,
  props: { sendAt?: string; zone?: string } = {},
) {
  vi.useFakeTimers({ now, toFake: ["Date", "setInterval", "clearInterval"] });
  const user = userEvent.setup();
  const onChoose = vi.fn();
  render(<Dialog now={now} onChoose={onChoose} {...props} />);
  await user.click(
    screen.getByRole("button", { name: englishCopy["compose.schedulePick"] }),
  );
  return { user, onChoose };
}

function hour(name: string): HTMLButtonElement {
  const chip = screen.getByRole("button", { name });
  if (!(chip instanceof HTMLButtonElement))
    throw new Error(`${name} is no button`);
  return chip;
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("the zone the dialog names", () => {
  // Not the runner's own zone, so a caption that read the browser's would differ.
  const away =
    browserZone() === "Pacific/Auckland"
      ? {
          zone: "America/Lima",
          caption: "Peru Standard Time",
          name: "Peru Standard Time · UTC-5",
        }
      : {
          zone: "Pacific/Auckland",
          caption: "New Zealand Time",
          name: "New Zealand Standard Time · UTC+12",
        };

  it("is the zone it schedules in, on the presets and under the picker", async () => {
    vi.useFakeTimers({
      now: AFTERNOON,
      toFake: ["Date", "setInterval", "clearInterval"],
    });
    const user = userEvent.setup();
    render(<Dialog now={AFTERNOON} zone={away.zone} />);
    expect(screen.getByText(away.caption)).toBeTruthy();

    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.schedulePick"] }),
    );
    expect(
      screen.getByText(
        new RegExp(`^Sends .* · ${away.name.replace("+", "\\+")}$`),
      ),
    ).toBeTruthy();
  });
});

describe("the presets", () => {
  // A preset is the design system's Button: its focus ring and press latch.
  it("are buttons of the design system", () => {
    render(<Dialog now={AFTERNOON} />);

    const preset = screen.getByRole("button", { name: /^Tomorrow morning/ });
    expect(preset.classList.contains("btn")).toBe(true);
  });

  // The zone is named once above them, so each preset is its day and hour alone.
  // It names no offset, which a preset past a clock change would contradict.
  it("name the weekday, day and hour, and the zone once", () => {
    render(<Dialog now={AFTERNOON} />);

    expect(
      screen.getByRole("button", {
        name: "Tomorrow morning Tue 15 Sept · 08:00",
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("button", {
        name: "Monday morning Mon 21 Sept · 08:00",
      }),
    ).toBeTruthy();
    expect(screen.getAllByText("Central European Time")).toHaveLength(1);
    expect(screen.queryByText(/UTC\+2/)).toBeNull();
  });

  it("write the year only for a moment in another year", () => {
    const newYearsEve = new Date("2026-12-31T12:00:00Z");
    expect(
      momentShort(new Date("2026-12-31T16:00:00Z"), "en", ZONE, newYearsEve),
    ).toBe("Thu 31 Dec · 17:00");
    expect(
      momentShort(new Date("2027-01-01T07:00:00Z"), "en", ZONE, newYearsEve),
    ).toBe("Fri 1 Jan 2027 · 08:00");
  });
});

describe("choosing a date and time to send", () => {
  it("refuses the days before today and keeps the day chosen", async () => {
    const { user } = await openPicker(AFTERNOON);

    const yesterday = screen.getByRole("button", {
      name: /^Sunday, 13 September 2026, Earliest date: /,
    });
    expect(yesterday.getAttribute("aria-disabled")).toBe("true");
    expect(
      screen
        .getByRole("button", { name: "Monday, 14 September 2026" })
        .getAttribute("aria-disabled"),
    ).toBeNull();

    await user.click(yesterday);
    expect(screen.getByText(/^Sends Mon 14 Sept · 17:00 · /)).toBeTruthy();
  });

  it("refuses the hours already past today and says why", async () => {
    await openPicker(AFTERNOON);

    const reason = screen.getByText(englishCopy["compose.scheduleHoursPast"]);
    for (const past of ["08:00", "09:00", "13:00"]) {
      expect(hour(past).disabled).toBe(true);
      expect(hour(past).getAttribute("aria-describedby")).toBe(reason.id);
    }
    expect(hour("17:00").disabled).toBe(false);
  });

  // The hours are one design-system strip, named for what they choose.
  it("offers the hours as one named group of options", async () => {
    await openPicker(AFTERNOON);

    const group = screen.getByRole("group", { name: "Time" });
    expect(group.classList.contains("segmented")).toBe(true);
    expect(group.contains(hour("17:00"))).toBe(true);
    expect(group.contains(hour("08:00"))).toBe(true);
  });

  it("opens on the next hour left today", async () => {
    await openPicker(AFTERNOON);

    expect(hour("17:00").getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByText(/^Sends Mon 14 Sept · 17:00 · /)).toBeTruthy();
  });

  it("opens on tomorrow's first hour once today has none left", async () => {
    await openPicker(EVENING);

    expect(hour("08:00").getAttribute("aria-pressed")).toBe("true");
    expect(hour("08:00").disabled).toBe(false);
    expect(screen.getByText(/^Sends Tue 15 Sept · 08:00 · /)).toBeTruthy();
    expect(
      screen
        .getByRole("button", { name: /^Monday, 14 September 2026, / })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  it("moves to the next hour left when today is picked over a past hour", async () => {
    const { user } = await openPicker(AFTERNOON, {
      sendAt: "2026-09-16T09:00",
    });
    expect(hour("09:00").getAttribute("aria-pressed")).toBe("true");

    await user.click(
      screen.getByRole("button", { name: "Monday, 14 September 2026" }),
    );

    expect(hour("17:00").getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByText(/^Sends Mon 14 Sept · 17:00 · /)).toBeTruthy();
  });

  it("refuses to schedule a time that passed while the dialog stayed open", async () => {
    const lateAfternoon = new Date("2026-09-14T14:30:00Z");
    const { user, onChoose } = await openPicker(lateAfternoon);
    expect(hour("17:00").getAttribute("aria-pressed")).toBe("true");

    act(() => {
      vi.advanceTimersByTime(60 * 60_000);
    });

    const confirm = screen.getByRole("button", {
      name: englishCopy["compose.scheduleSend"],
    });
    expect(confirm.getAttribute("aria-disabled")).toBe("true");
    const line = screen.getByText(englishCopy["compose.schedulePast"]);
    expect(confirm.getAttribute("aria-describedby")).toContain(line.id);
    await user.click(confirm);
    expect(onChoose).not.toHaveBeenCalled();
  });

  it("refuses a time that passed between two ticks of the clock", async () => {
    // 16:59:40 in Berlin: 17:00 is still ahead when the dialog opens.
    const { user, onChoose } = await openPicker(
      new Date("2026-09-14T14:59:40Z"),
    );
    expect(hour("17:00").getAttribute("aria-pressed")).toBe("true");

    act(() => {
      vi.advanceTimersByTime(30_000);
    });
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.scheduleSend"] }),
    );

    expect(onChoose).not.toHaveBeenCalled();
    expect(screen.getByText(englishCopy["compose.schedulePast"])).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it("counts the time its code took to load after `now` was sampled", async () => {
    // Sampled at 16:59:40 in Berlin; the dialog mounts 40 seconds later.
    const sampled = new Date("2026-09-14T14:59:40Z");
    vi.useFakeTimers({
      now: sampled,
      toFake: ["Date", "setInterval", "clearInterval"],
    });
    const user = userEvent.setup();
    act(() => {
      vi.advanceTimersByTime(40_000);
    });
    render(<Dialog now={sampled} sampledAt={sampled.getTime()} />);
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.schedulePick"] }),
    );

    // 17:00 has passed, so today is refused and the picker opens tomorrow.
    expect(screen.getByText(/^Sends Tue 15 Sept · 08:00 · /)).toBeTruthy();
    expect(
      screen
        .getByRole("button", { name: /^Monday, 14 September 2026, / })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  it("refuses a saved time that is already past", async () => {
    await openPicker(AFTERNOON, { sendAt: "2026-09-14T09:00" });

    expect(
      screen
        .getByRole("button", { name: englishCopy["compose.scheduleSend"] })
        .getAttribute("aria-disabled"),
    ).toBe("true");
    expect(screen.getByText(englishCopy["compose.schedulePast"])).toBeTruthy();
  });

  it("schedules the hour it opened on", async () => {
    const { user, onChoose } = await openPicker(AFTERNOON);

    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.scheduleSend"] }),
    );
    expect(onChoose).toHaveBeenCalledWith("2026-09-14T17:00");
  });
});

describe("the schedule send menu", () => {
  it("closes once it has opened the dialog", async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    render(
      <LocaleProvider initial="en">
        <ScheduleMenu onOpen={onOpen} />
      </LocaleProvider>,
    );

    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.sendOptions"] }),
    );
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.scheduleSend"] }),
    );

    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(
      screen.queryByRole("button", {
        name: englishCopy["compose.scheduleSend"],
      }),
    ).toBeNull();
    expect(
      screen
        .getByRole("button", { name: englishCopy["compose.sendOptions"] })
        .getAttribute("aria-expanded"),
    ).toBe("false");
  });

  it("hands focus back to its trigger when the dialog closes", async () => {
    vi.useFakeTimers({
      now: AFTERNOON,
      toFake: ["Date", "setInterval", "clearInterval"],
    });
    const user = userEvent.setup();
    render(<MenuAndDialog />);

    const trigger = screen.getByRole("button", {
      name: englishCopy["compose.sendOptions"],
    });
    await user.click(trigger);
    await user.click(
      screen.getByRole("button", { name: englishCopy["compose.scheduleSend"] }),
    );
    await screen.findByRole("dialog", {
      name: englishCopy["compose.scheduleSend"],
    });
    await user.keyboard("{Escape}");

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(trigger);
  });
});

describe("opening the dialog again", () => {
  it("starts from the next hour, not the day picked last time", async () => {
    vi.useFakeTimers({
      now: AFTERNOON,
      toFake: ["Date", "setInterval", "clearInterval"],
    });
    const user = userEvent.setup();
    render(<MenuAndDialog />);
    const pickAgain = async () => {
      await user.click(
        screen.getByRole("button", {
          name: englishCopy["compose.sendOptions"],
        }),
      );
      await user.click(
        screen.getByRole("button", {
          name: englishCopy["compose.scheduleSend"],
        }),
      );
      await user.click(
        await screen.findByRole("button", {
          name: englishCopy["compose.schedulePick"],
        }),
      );
    };

    await pickAgain();
    await user.click(
      screen.getByRole("button", { name: "Tuesday, 15 September 2026" }),
    );
    expect(screen.getByText(/^Sends Tue 15 Sept · 17:00 · /)).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    await pickAgain();
    expect(screen.getByText(/^Sends Mon 14 Sept · 17:00 · /)).toBeTruthy();
  });
});

// The dialog renders before the menu, as the composer renders it.
function MenuAndDialog() {
  const [open, setOpen] = useState(false);
  return (
    <LocaleProvider initial="en">
      <ScheduleDialog
        open={open}
        onClose={() => setOpen(false)}
        sendAt=""
        timezone={ZONE}
        onChoose={() => {}}
        now={AFTERNOON}
      />
      <ScheduleMenu onOpen={() => setOpen(true)} />
    </LocaleProvider>
  );
}
