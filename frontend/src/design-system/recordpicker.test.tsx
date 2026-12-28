/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { ProblemError } from "../lib/problem";
import { meFixture } from "../testing/mefixture";
import { steppedClock } from "../testing/steppedclock";
import { Field } from "./atoms";
import { SEARCH_DEBOUNCE_MS } from "./debouncedsearch";
import { RecordPicker, type RecordPickerCandidate } from "./recordpicker";

afterEach(cleanup);

const candidates: RecordPickerCandidate[] = [
  { id: "c-1", name: "Anna Weber" },
  { id: "c-2", name: "Otto Fischer" },
];

describe("RecordPicker", () => {
  it("lists default candidates on focus only when requested and collapses them after a pick", async () => {
    const user = steppedClock();
    const searchTargets = vi.fn().mockResolvedValue(candidates);
    const onPick = vi.fn();
    rtlRender(
      <RecordPicker
        label="Search…"
        searchOnFocus
        searchTargets={searchTargets}
        onPick={onPick}
      />,
    );
    expect(searchTargets).not.toHaveBeenCalled();
    await user.click(screen.getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "Anna Weber" }));
    expect(searchTargets).toHaveBeenCalledWith("");
    expect(onPick).toHaveBeenCalledWith(candidates[0]);
    expect(screen.queryByRole("option", { name: "Anna Weber" })).toBeNull();
    searchTargets.mockResolvedValue([{ id: "c3", name: "New company" }]);
    await user.click(screen.getByRole("combobox"));
    expect(
      await screen.findByRole("option", { name: "New company" }),
    ).toBeTruthy();
    expect(screen.queryByRole("option", { name: "Anna Weber" })).toBeNull();
  });

  it("says nothing about an empty default answer until a term is typed", async () => {
    const searchTargets = vi.fn().mockResolvedValue([]);
    rtlRender(
      <RecordPicker
        label="Search…"
        searchOnFocus
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
      await user.click(screen.getByRole("combobox"));
      await act(() => vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS));
      expect(searchTargets).toHaveBeenCalledWith("");
      expect(screen.queryByText("No match")).toBeNull();
      await user.type(screen.getByRole("combobox"), "acme");
      await act(() => vi.advanceTimersByTimeAsync(SEARCH_DEBOUNCE_MS));
      expect(screen.getByText("No match")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it("ignores a late default answer after the reader types a search", async () => {
    const user = steppedClock();
    let resolveDefault: ((rows: RecordPickerCandidate[]) => void) | undefined;
    const defaults = new Promise<RecordPickerCandidate[]>((resolve) => {
      resolveDefault = resolve;
    });
    const searchTargets = vi.fn((query: string) =>
      query ? Promise.resolve([{ id: "new", name: "Typed result" }]) : defaults,
    );
    rtlRender(
      <RecordPicker
        label="Search…"
        searchOnFocus
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );
    await user.click(screen.getByRole("combobox"));
    await waitFor(() => expect(searchTargets).toHaveBeenCalledWith(""));
    await user.type(screen.getByRole("combobox"), "typed");
    expect(
      await screen.findByRole("option", { name: "Typed result" }),
    ).toBeTruthy();
    const resolve = resolveDefault;
    if (!resolve) throw new Error("The default search has no resolver");
    await act(async () => {
      resolve([{ id: "old", name: "Old default" }]);
      await defaults;
    });
    expect(screen.queryByRole("option", { name: "Old default" })).toBeNull();
    expect(screen.getByRole("option", { name: "Typed result" })).toBeTruthy();
  });

  it("debounces the typed term and renders the resolved candidates", async () => {
    const searchTargets = vi.fn().mockResolvedValue(candidates);
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );

    vi.useFakeTimers();
    try {
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: "anna" },
      });
      // Not yet at the debounce boundary — no search fired.
      act(() => {
        vi.advanceTimersByTime(200);
      });
      expect(searchTargets).not.toHaveBeenCalled();
      act(() => {
        vi.advanceTimersByTime(50);
      });
    } finally {
      vi.useRealTimers();
    }

    await waitFor(() => expect(searchTargets).toHaveBeenCalledWith("anna"));
    expect(await screen.findByText("Anna Weber")).toBeTruthy();
    expect(screen.getByText("Otto Fischer")).toBeTruthy();
  });

  it("clears any candidates when the term is emptied instead of searching", async () => {
    const user = steppedClock();
    const searchTargets = vi.fn().mockResolvedValue(candidates);
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );

    await user.type(screen.getByRole("combobox"), "anna");
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());

    await user.clear(screen.getByRole("combobox"));
    await waitFor(() => expect(screen.queryByText("Anna Weber")).toBeNull());
    // The clear itself never re-invokes the search transport.
    expect(searchTargets).toHaveBeenCalledTimes(1);
  });

  it("fires onPick with the clicked candidate", async () => {
    const user = steppedClock();
    const onPick = vi.fn();
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={vi.fn().mockResolvedValue(candidates)}
        onPick={onPick}
      />,
    );

    await user.type(screen.getByRole("combobox"), "anna");
    await user.click(await screen.findByText("Anna Weber"));

    expect(onPick).toHaveBeenCalledWith({ id: "c-1", name: "Anna Weber" });
  });

  it("marks the selected candidate", async () => {
    const user = steppedClock();
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={vi.fn().mockResolvedValue(candidates)}
        onPick={vi.fn()}
        selected={{ id: "c-2", name: "Otto Fischer" }}
      />,
    );

    await user.type(screen.getByRole("combobox"), "o");
    const picked = await screen.findByRole("option", { name: "Otto Fischer" });
    expect(picked.getAttribute("aria-selected")).toBe("true");
    const notPicked = screen.getByRole("option", { name: "Anna Weber" });
    expect(notPicked.getAttribute("aria-selected")).toBe("false");
  });

  it("surfaces the current selection even with no active search", async () => {
    const search = vi.fn().mockResolvedValue(candidates);
    const user = steppedClock();
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={search}
        onPick={vi.fn()}
        selected={{ id: "c-1", name: "Anna Weber", detail: "example.org" }}
      />,
    );
    const field = screen.getByRole("combobox");
    expect(screen.getByDisplayValue("Anna Weber")).toBe(field);
    expect(screen.getByText("example.org")).toBeTruthy();
    await user.type(field, "ott");
    await screen.findByRole("option", { name: "Otto Fischer" });
    expect(search.mock.calls).toEqual([["ott"]]);
    await user.keyboard("{Escape}");
    expect(screen.getByDisplayValue("Anna Weber")).toBe(field);
    fireEvent.change(field, { target: { value: "abc" } });
    fireEvent.blur(field);
    expect(screen.getByDisplayValue("Anna Weber")).toBe(field);
  });

  it("clears the search once a candidate is picked", async () => {
    const user = steppedClock();
    const onPick = vi.fn();
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={vi.fn().mockResolvedValue(candidates)}
        onPick={onPick}
      />,
    );

    await user.type(screen.getByRole("combobox"), "anna");
    await user.click(await screen.findByRole("option", { name: "Anna Weber" }));

    expect(onPick).toHaveBeenCalledWith({ id: "c-1", name: "Anna Weber" });
    // The pick collapses the list and empties the field, so the resolved
    // selection reads cleanly instead of sitting under a stale result set.
    await waitFor(() =>
      expect(screen.queryByRole("option", { name: "Otto Fischer" })).toBeNull(),
    );
    expect((screen.getByRole("combobox") as HTMLInputElement).value).toBe("");
  });

  it("renders a rejected search inline instead of throwing", async () => {
    const user = steppedClock();
    const searchTargets = vi.fn().mockRejectedValue(new Error("search down"));
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );

    await user.type(screen.getByRole("combobox"), "anna");

    // A plain Error is a failure nobody phrased for a reader — "search down"
    // is a sentence written for whoever reads a stack trace. The line the
    // reader gets is the shared one, and the candidate list is emptied either
    // way, which is the part this spec has always been about.
    await waitFor(() =>
      expect(screen.getByRole("alert").textContent).toBe(
        englishCopy["common.errorNoCause"],
      ),
    );
    expect(screen.queryByText("search down")).toBeNull();
    expect(screen.queryByText("Anna Weber")).toBeNull();
  });

  // The disclosure this control used to make. `auth.Require` composes a
  // refusal's detail from the RBAC object and the verb, so rendering a caught
  // error's own text told the contact who was just refused which permission
  // they lack and on what — the shape of the authority model, handed to
  // whoever probed it.
  it("answers a refusal in the reader's words, never the server's", async () => {
    const user = steppedClock();
    const refused = new ProblemError({
      code: "permission_denied",
      detail: "your role does not grant update on contact",
    });
    rtlRender(
      <LocaleProvider initial="en">
        <RecordPicker
          label="Search…"
          searchTargets={vi.fn().mockRejectedValue(refused)}
          onPick={vi.fn()}
        />
      </LocaleProvider>,
    );

    await user.type(screen.getByRole("combobox"), "anna");

    await waitFor(() =>
      expect(screen.getByText(/do not have permission/)).toBeTruthy(),
    );
    expect(screen.queryByText(/contact\.update/)).toBeNull();
    expect(screen.queryByText(/permission denied/)).toBeNull();
  });

  // The server's OWN words, when it wrote any, still reach the reader
  // untouched — replacing a cause somebody composed for a user would be the
  // opposite defect.
  it("keeps a detail the server wrote for a reader", async () => {
    const user = steppedClock();
    const refused = new ProblemError({
      code: "schema_changed",
      detail:
        "this installation's schema changed while the connection serving this request was holding a plan made against the old one. Nothing in the request is wrong and nothing was written; send it again — the plan is rebuilt on the next attempt.",
    });
    rtlRender(
      <LocaleProvider initial="en">
        <RecordPicker
          label="Search…"
          searchTargets={vi.fn().mockRejectedValue(refused)}
          onPick={vi.fn()}
        />
      </LocaleProvider>,
    );

    await user.type(screen.getByRole("combobox"), "anna");

    await waitFor(() =>
      expect(screen.getByText(/the plan is rebuilt/)).toBeTruthy(),
    );
  });

  it("discards a stale search when the term changes before it resolves", async () => {
    const user = steppedClock();
    let resolveFirst: ((value: RecordPickerCandidate[]) => void) | undefined;
    const searchTargets = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<RecordPickerCandidate[]>((resolve) => {
            resolveFirst = resolve;
          }),
      )
      .mockResolvedValueOnce([{ id: "c-2", name: "Otto Fischer" }]);

    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );

    await user.type(screen.getByRole("combobox"), "ann");
    await waitFor(() => expect(searchTargets).toHaveBeenCalledTimes(1));

    await user.clear(screen.getByRole("combobox"));
    await user.type(screen.getByRole("combobox"), "otto");
    await waitFor(() => expect(searchTargets).toHaveBeenCalledTimes(2));

    // The first (stale) search resolves after the second has already fired —
    // its result must never overwrite the fresher list.
    resolveFirst?.([{ id: "c-1", name: "Anna Weber" }]);
    await waitFor(() => expect(screen.getByText("Otto Fischer")).toBeTruthy());
    expect(screen.queryByText("Anna Weber")).toBeNull();
  });

  it("offers no candidate of an earlier term once the term moves on", async () => {
    const searchTargets = vi.fn((term: string) =>
      Promise.resolve([{ id: `c-${term}`, name: `Answer to ${term}` }]),
    );
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={searchTargets}
        onPick={vi.fn()}
      />,
    );
    const type = (term: string) =>
      fireEvent.change(screen.getByRole("combobox"), {
        target: { value: term },
      });

    vi.useFakeTimers();
    try {
      type("ann");
      await act(async () => {
        await vi.advanceTimersByTimeAsync(250);
      });
      expect(
        screen.getByRole("option", { name: "Answer to ann" }),
      ).toBeTruthy();

      type("anna");
      expect(
        screen.queryByRole("option", { name: "Answer to ann" }),
      ).toBeNull();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(250);
      });
      expect(
        screen.getByRole("option", { name: "Answer to anna" }),
      ).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  // A NEW searchTargets is a new search SPACE, and the candidates on screen
  // answered the old one. Discarding the in-flight search is not enough: the
  // rows already rendered stay clickable through the next debounce and its
  // round trip, and a caller that changed the space — notes' filing control
  // changes it with the record TYPE — would take a pick of the wrong kind.
  it("drops the rendered candidates when the search space changes", async () => {
    const user = steppedClock();
    const contacts = vi
      .fn()
      .mockResolvedValue([{ id: "p-1", name: "Anna Weber" }]);
    const companies = vi
      .fn()
      .mockResolvedValue([{ id: "o-1", name: "Weber GmbH" }]);
    const { rerender } = rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={contacts}
        onPick={vi.fn()}
      />,
    );

    await user.type(screen.getByRole("combobox"), "weber");
    await waitFor(() => expect(screen.getByText("Anna Weber")).toBeTruthy());

    rerender(
      <RecordPicker
        label="Search…"
        searchTargets={companies}
        onPick={vi.fn()}
      />,
    );

    // Gone immediately — before the new search has answered, which is the
    // window a contact can click in.
    expect(screen.queryByText("Anna Weber")).toBeNull();
    expect(companies).not.toHaveBeenCalled();

    // The TERM survives, so the new space is searched for the same words and
    // the list refills without anybody retyping.
    expect(screen.getByRole<HTMLInputElement>("combobox").value).toBe("weber");
    await waitFor(() => expect(screen.getByText("Weber GmbH")).toBeTruthy());
  });

  // A failed search that is then made in a new space must not leave its line
  // behind: it described a question nobody is asking any more.
  it("drops a failed search's message when the search space changes", async () => {
    const user = steppedClock();
    const failing = vi.fn().mockRejectedValue(new Error("search unavailable"));
    const working = vi
      .fn()
      .mockResolvedValue([{ id: "o-1", name: "Weber GmbH" }]);
    const { rerender } = rtlRender(
      <RecordPicker label="Search…" searchTargets={failing} onPick={vi.fn()} />,
    );

    await user.type(screen.getByRole("combobox"), "weber");
    await waitFor(() =>
      expect(screen.getByText(englishCopy["common.errorNoCause"])).toBeTruthy(),
    );

    rerender(
      <RecordPicker label="Search…" searchTargets={working} onPick={vi.fn()} />,
    );
    expect(screen.queryByText(englishCopy["common.errorNoCause"])).toBeNull();
  });

  it("never submits an enclosing form when Enter is pressed in its search box", async () => {
    const submit = vi.fn();
    rtlRender(
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <RecordPicker
          label="Search…"
          searchTargets={vi.fn().mockResolvedValue(candidates)}
          onPick={vi.fn()}
        />
        <button type="submit">Open request</button>
      </form>,
    );

    const user = userEvent.setup();
    await user.type(screen.getByRole("combobox"), "anna{Enter}");
    expect(submit).not.toHaveBeenCalled();
  });

  it("leaves an IME's Enter alone, so the composed candidate still commits", () => {
    rtlRender(
      <RecordPicker
        label="Search…"
        searchTargets={vi.fn().mockResolvedValue(candidates)}
        onPick={vi.fn()}
      />,
    );
    const search = screen.getByRole("combobox");

    // fireEvent answers false when the handler cancelled the key.
    expect(fireEvent.keyDown(search, { key: "Enter" })).toBe(false);
    expect(fireEvent.keyDown(search, { key: "Enter", isComposing: true })).toBe(
      true,
    );
    expect(fireEvent.keyDown(search, { key: "Enter", keyCode: 229 })).toBe(
      true,
    );
  });

  it("takes its name from a Field's label, once, and from its own label standing alone", () => {
    rtlRender(
      <>
        <Field label="Employer">
          {(control) => (
            <RecordPicker
              {...control}
              searchTargets={vi.fn()}
              onPick={vi.fn()}
            />
          )}
        </Field>
        <RecordPicker
          label="Find a colleague"
          searchTargets={vi.fn()}
          onPick={vi.fn()}
        />
      </>,
    );

    const employer = screen.getByRole("combobox", { name: "Employer" });
    expect(employer.getAttribute("aria-label")).toBeNull();
    expect(employer.getAttribute("placeholder")).toBeNull();
    const colleague = screen.getByRole("combobox", {
      name: "Find a colleague",
    });
    expect(colleague.getAttribute("placeholder")).toBe("Find a colleague");
  });
});

const readOnlyMiddle: RecordPickerCandidate[] = [
  { id: "c-1", name: "Anna Weber", detail: "Brandt Automotive" },
  { id: "c-2", name: "Otto Fischer" },
  { id: "c-3", name: "Lena Brandt" },
];

function ReadOnlyMiddlePicker({
  onPick = vi.fn(),
  disabled,
}: Readonly<{
  onPick?: (candidate: RecordPickerCandidate) => void;
  disabled?: boolean;
}>) {
  return (
    <RecordPicker
      label="Colleague"
      searchTargets={searchReadOnlyMiddle}
      onPick={onPick}
      disabled={disabled}
      unavailableReason={(candidate) =>
        candidate.id === "c-2" ? "Read only" : undefined
      }
    />
  );
}

// One function, because a new one is a new search space.
const searchReadOnlyMiddle = () => Promise.resolve(readOnlyMiddle);

function activeName(): string | undefined {
  const id = screen.getByRole("combobox").getAttribute("aria-activedescendant");
  return id === null
    ? undefined
    : (document.getElementById(id)?.textContent ?? "no such row");
}

describe("RecordPicker as a combobox", () => {
  it("says it is expanded, and names its listbox, only while rows are listed", async () => {
    const user = steppedClock();
    rtlRender(<ReadOnlyMiddlePicker />);
    const field = screen.getByRole("combobox", { name: "Colleague" });
    expect(field.getAttribute("aria-expanded")).toBe("false");
    expect(field.getAttribute("aria-controls")).toBeNull();
    expect(field.getAttribute("aria-autocomplete")).toBe("list");
    expect(screen.queryByRole("listbox")).toBeNull();

    await user.type(field, "a");
    const list = await screen.findByRole("listbox", {
      name: "Colleague",
    });
    expect(field.getAttribute("aria-expanded")).toBe("true");
    expect(field.getAttribute("aria-controls")).toBe(list.id);
    expect(activeName()).toBeUndefined();
  });

  it("names its listbox by the Field's label, without the required mark", async () => {
    const user = steppedClock();
    rtlRender(
      <Field label="Employer" required>
        {(control) => (
          <RecordPicker
            {...control}
            searchTargets={searchReadOnlyMiddle}
            onPick={vi.fn()}
          />
        )}
      </Field>,
    );
    await user.type(screen.getByRole("combobox"), "a");
    const list = await screen.findByRole("listbox", { name: "Employer" });
    expect(list.getAttribute("aria-label")).toBe("Employer");
  });

  it("walks past an unavailable row with the arrows, Home and End, and picks on Enter", async () => {
    const user = steppedClock();
    const onPick = vi.fn();
    rtlRender(<ReadOnlyMiddlePicker onPick={onPick} />);
    await user.type(screen.getByRole("combobox"), "a");
    await screen.findByRole("listbox");

    await user.keyboard("{ArrowDown}");
    expect(activeName()).toContain("Anna Weber");
    await user.keyboard("{ArrowDown}");
    expect(activeName()).toBe("Lena Brandt");
    await user.keyboard("{ArrowUp}");
    expect(activeName()).toContain("Anna Weber");
    await user.keyboard("{End}");
    expect(activeName()).toBe("Lena Brandt");
    await user.keyboard("{Home}");
    expect(activeName()).toContain("Anna Weber");

    await user.keyboard("{Enter}");
    expect(onPick).toHaveBeenCalledExactlyOnceWith(readOnlyMiddle[0]);
    const field = screen.getByRole<HTMLInputElement>("combobox");
    expect(field.value).toBe("");
    expect(document.activeElement).toBe(field);
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("keeps an unavailable row listed with its sentence, and refuses its press", async () => {
    const user = steppedClock();
    const onPick = vi.fn();
    rtlRender(<ReadOnlyMiddlePicker onPick={onPick} />);
    await user.type(screen.getByRole("combobox"), "a");
    const row = await screen.findByRole("option", {
      name: /Otto Fischer.*Read only/,
    });
    expect(row.getAttribute("aria-disabled")).toBe("true");
    await user.click(row);
    expect(onPick).not.toHaveBeenCalled();
    expect(screen.getByRole("listbox")).toBeTruthy();
  });

  it("refuses every row while the caller's write is out", async () => {
    const user = steppedClock();
    const onPick = vi.fn();
    const { rerender } = rtlRender(<ReadOnlyMiddlePicker onPick={onPick} />);
    await user.type(screen.getByRole("combobox"), "a");
    await screen.findByRole("listbox");
    rerender(<ReadOnlyMiddlePicker onPick={onPick} disabled />);
    for (const row of screen.getAllByRole("option")) {
      expect(row.getAttribute("aria-disabled")).toBe("true");
      await user.click(row);
    }
    expect(onPick).not.toHaveBeenCalled();
  });

  it("forgets the active row when the reader types on", async () => {
    const user = steppedClock();
    rtlRender(<ReadOnlyMiddlePicker />);
    await user.type(screen.getByRole("combobox"), "a");
    await screen.findByRole("listbox");
    await user.keyboard("{End}");
    expect(activeName()).toBe("Lena Brandt");
    await user.type(screen.getByRole("combobox"), "n");
    await screen.findByRole("listbox");
    expect(activeName()).toBeUndefined();
  });

  it("makes a row active under a moving pointer, not one drawn under a resting one", async () => {
    const user = steppedClock();
    rtlRender(<ReadOnlyMiddlePicker />);
    await user.type(screen.getByRole("combobox"), "a");
    const row = await screen.findByRole("option", { name: "Lena Brandt" });
    fireEvent.mouseEnter(row);
    expect(activeName()).toBeUndefined();
    fireEvent.mouseMove(row);
    expect(activeName()).toBe("Lena Brandt");
  });

  it("puts the list away on Escape before the layer around it hears one, and an arrow brings it back", async () => {
    const user = steppedClock();
    const onEscape = vi.fn();
    const heard = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onEscape();
      }
    };
    document.addEventListener("keydown", heard);
    try {
      rtlRender(<ReadOnlyMiddlePicker />);
      const field = screen.getByRole<HTMLInputElement>("combobox");
      await user.type(field, "a");
      await screen.findByRole("listbox");

      await user.keyboard("{Escape}");
      expect(screen.queryByRole("listbox")).toBeNull();
      expect(field.value).toBe("a");
      expect(onEscape).not.toHaveBeenCalled();

      await user.keyboard("{ArrowDown}");
      expect(activeName()).toContain("Anna Weber");

      await user.keyboard("{Escape}{Escape}");
      expect(onEscape).toHaveBeenCalledTimes(1);
    } finally {
      document.removeEventListener("keydown", heard);
    }
  });

  it("leaves an input method its own arrows and Escape", async () => {
    const user = steppedClock();
    rtlRender(<ReadOnlyMiddlePicker />);
    const field = screen.getByRole("combobox");
    await user.type(field, "a");
    await screen.findByRole("listbox");
    for (const key of ["ArrowDown", "Escape"]) {
      expect(fireEvent.keyDown(field, { key, isComposing: true })).toBe(true);
    }
    expect(screen.getByRole("listbox")).toBeTruthy();
    expect(activeName()).toBeUndefined();
  });

  it("leaves Home and End to the caret while no row is listed, and a modified press always", async () => {
    const user = steppedClock();
    rtlRender(<ReadOnlyMiddlePicker />);
    const field = screen.getByRole("combobox");
    expect(fireEvent.keyDown(field, { key: "Home" })).toBe(true);
    await user.type(field, "a");
    await screen.findByRole("listbox");
    expect(fireEvent.keyDown(field, { key: "Home", shiftKey: true })).toBe(
      true,
    );
    expect(activeName()).toBeUndefined();
    expect(fireEvent.keyDown(field, { key: "Home" })).toBe(false);
  });

  it("announces the count and an empty answer through one standing live region", async () => {
    const user = steppedClock();
    const searchTargets = vi
      .fn()
      .mockResolvedValueOnce(candidates)
      .mockResolvedValue([]);
    const { container } = rtlRender(
      <LocaleProvider initial="en">
        <RecordPicker
          label="Search…"
          searchTargets={searchTargets}
          onPick={vi.fn()}
        />
      </LocaleProvider>,
    );
    const status = container.querySelector('[aria-live="polite"]');
    expect(status?.textContent).toBe("");
    await user.type(screen.getByRole("combobox"), "a");
    await waitFor(() => expect(status?.textContent).toBe("2 results"));
    await user.type(screen.getByRole("combobox"), "x");
    await waitFor(() => expect(status?.textContent).toBe("No match"));
  });
});

describe("RecordPicker under a changing reader scope", () => {
  it.each([
    { from: "own", to: "all" },
    { from: "all", to: "own" },
  ] as const)(
    "drops candidates read under the old row scope ($from to $to) and asks again",
    async ({ from, to }) => {
      const client = new QueryClient();
      client.setQueryData(["me"], meFixture({ rowScope: from }));
      const searchTargets = vi
        .fn()
        .mockResolvedValueOnce([candidates[0]])
        .mockResolvedValueOnce([candidates[1]]);
      rtlRender(
        <QueryClientProvider client={client}>
          <RecordPicker
            label="Search…"
            searchTargets={searchTargets}
            onPick={() => {}}
          />
        </QueryClientProvider>,
      );
      const user = userEvent.setup();
      await user.type(screen.getByRole("combobox"), "a");
      expect(
        await screen.findByRole("option", { name: "Anna Weber" }),
      ).toBeTruthy();

      act(() => {
        client.setQueryData(["me"], meFixture({ rowScope: to }));
      });

      expect(screen.queryByRole("option", { name: "Anna Weber" })).toBeNull();
      expect(
        await screen.findByRole("option", { name: "Otto Fischer" }),
      ).toBeTruthy();
      expect(searchTargets).toHaveBeenCalledTimes(2);
    },
  );
});
