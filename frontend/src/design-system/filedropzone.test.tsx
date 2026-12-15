// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FileUp } from "lucide-react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { Field } from "./atoms";
import { FileDropzone, FileDropzoneControl } from "./filedropzone";

// The two ways in, and the one way out. A drop zone that only works with a
// mouse silently excludes every keyboard and screen-reader user, so the input
// is the control and the zone is chrome around it — which is also why these
// tests drive both paths.

afterEach(cleanup);

function show(onPick: (file: File) => void, file?: File) {
  return render(
    <LocaleProvider initial="en">
      <FileDropzone
        label="Document"
        hint="Up to 25 MB."
        emptyLabel="Drop a file here, or click to choose one"
        file={file}
        onPick={onPick}
      />
    </LocaleProvider>,
  );
}

function showMany(onPick: (file: File) => void, files: readonly File[] = []) {
  return render(
    <LocaleProvider initial="en">
      <FileDropzone
        label="Document"
        emptyLabel="Drop the files here, or click to choose some"
        multiple
        files={files}
        onPick={onPick}
      />
    </LocaleProvider>,
  );
}

const ORDER_FORM = () =>
  new File(["EUR 148,500.00"], "order_form.txt", { type: "text/plain" });

/** The box that carries the highlight. */
function zone() {
  const found = document.querySelector(".fdz");
  if (!found) {
    throw new Error("the dropzone did not render");
  }
  return found;
}

/** Where a drag actually lands: the input is stretched over the whole zone, and
 * it is the only element here with handlers on it. */
function target() {
  return screen.getByLabelText("Document");
}

describe("choosing a file", () => {
  it("takes a file from the picker", async () => {
    const user = userEvent.setup();
    const picked = vi.fn();
    show(picked);

    await user.upload(screen.getByLabelText(/Document/), ORDER_FORM());

    expect(picked).toHaveBeenCalledTimes(1);
    expect(picked.mock.calls[0][0].name).toBe("order_form.txt");
  });

  it("takes a file that was dropped on the zone", () => {
    const picked = vi.fn();
    show(picked);

    fireEvent.drop(target(), { dataTransfer: { files: [ORDER_FORM()] } });

    expect(picked).toHaveBeenCalledTimes(1);
    expect(picked.mock.calls[0][0].name).toBe("order_form.txt");
  });

  it("takes no file and lights nothing while disabled", () => {
    const picked = vi.fn();
    render(
      <LocaleProvider initial="en">
        <FileDropzone
          label="Document"
          emptyLabel="Drop a file here, or click to choose one"
          onPick={picked}
          disabled
        />
      </LocaleProvider>,
    );
    expect(target().hasAttribute("disabled")).toBe(true);
    fireEvent.dragOver(target(), { dataTransfer: { files: [] } });
    expect(zone().className).not.toContain("dragover");
    fireEvent.drop(target(), { dataTransfer: { files: [ORDER_FORM()] } });
    expect(picked).not.toHaveBeenCalled();
  });

  it("admits it will accept the file while one is held over it", () => {
    show(vi.fn());

    expect(zone().className).not.toContain("dragover");
    fireEvent.dragOver(target(), { dataTransfer: { files: [] } });
    // The CLASS is all this can prove: jsdom loads no stylesheet, so whether
    // anything is drawn for it is the story's job, not this one's. The old
    // screen-local copy toggled the same class with no rule behind it anywhere,
    // and a test at this level could not have told the difference.
    expect(zone().className).toContain("dragover");

    fireEvent.dragLeave(target());
    expect(zone().className).not.toContain("dragover");
  });

  it("leaves the current choice alone when a drop carries no file", () => {
    const picked = vi.fn();
    show(picked, ORDER_FORM());

    fireEvent.drop(target(), { dataTransfer: { files: [] } });

    // Cancelling a picker is not the act of clearing a field. Treating it as
    // one would discard a file the reader had already chosen.
    expect(picked).not.toHaveBeenCalled();
    expect(screen.getByText("order_form.txt")).toBeTruthy();
  });

  it("takes the SAME file again after the caller cleared the field", async () => {
    const user = userEvent.setup();
    const picked = vi.fn();
    show(picked);
    const input = screen.getByLabelText(/Document/);

    await user.upload(input, ORDER_FORM());
    await user.upload(input, ORDER_FORM());

    // A browser fires no change event when the same path is chosen twice in a
    // row, so the input's value is cleared after every pick. Without that, the
    // second choice is silently inert — and choosing the same file again is
    // exactly what a caller invites when it clears the field after a half-
    // failed upload.
    expect(picked).toHaveBeenCalledTimes(2);
  });

  it("names the control after its field, and never after the file in it", async () => {
    const user = userEvent.setup();
    show(vi.fn(), ORDER_FORM());
    const input = screen.getByLabelText("Document");

    // A <label> wrapping the zone would name the input a SECOND time and fold
    // the state text into it, so the control would announce as "Document
    // order_form.txt" — the value baked into the name, changing on every pick.
    expect(input.getAttribute("type")).toBe("file");
    expect(screen.queryByLabelText(/order_form/)).toBeNull();
    await user.upload(input, ORDER_FORM());
    expect(screen.getByLabelText("Document")).toBe(input);
  });

  it("shows the chosen file's name instead of the invitation", () => {
    show(vi.fn(), ORDER_FORM());

    expect(screen.getByText("order_form.txt")).toBeTruthy();
    expect(
      screen.queryByText("Drop a file here, or click to choose one"),
    ).toBeNull();
  });

  it("draws a caller's mark as decoration, outside the control's name", () => {
    render(
      <LocaleProvider initial="en">
        <Field label="Document">
          {(control) => (
            <FileDropzoneControl
              control={control}
              emptyLabel="Drop a file here, or click to choose one"
              icon={FileUp}
              onPick={vi.fn()}
            />
          )}
        </Field>
      </LocaleProvider>,
    );

    const mark = zone().querySelector(".fdz-icon");
    expect(mark?.getAttribute("aria-hidden")).toBe("true");
    expect(mark?.querySelector("svg")).toBeTruthy();
    expect(screen.getByLabelText("Document")).toBe(target());
  });

  it("reads its hint as the input's description beside the field's own", () => {
    render(
      <LocaleProvider initial="en">
        <Field label="Document" hint="Signed copies only.">
          {(control) => (
            <FileDropzoneControl
              control={control}
              emptyLabel="Drop a file here"
              choose="or choose a file"
              hint="PDF or Word"
              icon={FileUp}
              onPick={vi.fn()}
            />
          )}
        </Field>
      </LocaleProvider>,
    );

    const described = (target().getAttribute("aria-describedby") ?? "")
      .split(" ")
      .map((id) => document.getElementById(id)?.textContent);
    expect(described).toEqual(["Signed copies only.", "PDF or Word"]);
    expect(screen.getByLabelText("Document")).toBe(target());
  });

  it("drops the choose words once a file is held, and keeps them from the reading", () => {
    const { rerender } = render(
      <LocaleProvider initial="en">
        <Field label="Document">
          {(control) => (
            <FileDropzoneControl
              control={control}
              emptyLabel="Drop a file here"
              choose="or choose a file"
              onPick={vi.fn()}
            />
          )}
        </Field>
      </LocaleProvider>,
    );
    expect(
      screen.getByText("or choose a file").closest("[aria-hidden]"),
    ).toBeTruthy();

    rerender(
      <LocaleProvider initial="en">
        <Field label="Document">
          {(control) => (
            <FileDropzoneControl
              control={control}
              emptyLabel="Drop a file here"
              choose="or choose a file"
              file={ORDER_FORM()}
              onPick={vi.fn()}
            />
          )}
        </Field>
      </LocaleProvider>,
    );
    expect(screen.queryByText("or choose a file")).toBeNull();
  });

  // Dropping a folder's worth of files at once is the point of asking for
  // several. Taking only the first would look like it worked and quietly file
  // one of ten.
  it("takes EVERY file when the caller asked for several", () => {
    const picked = vi.fn();
    showMany(picked);

    fireEvent.drop(target(), {
      dataTransfer: {
        files: [
          new File(["a"], "capture.md", { type: "text/markdown" }),
          new File(["b"], "records.md", { type: "text/markdown" }),
          new File(["c"], "settings.md", { type: "text/markdown" }),
        ],
      },
    });

    expect(picked).toHaveBeenCalledTimes(3);
    expect(picked.mock.calls.map((call) => call[0].name)).toEqual([
      "capture.md",
      "records.md",
      "settings.md",
    ]);
  });

  // The single-file contract is unchanged by the new option: a browser hands a
  // FileList to every drop whatever the input says, so a caller with one slot
  // must still be given exactly one.
  it("still takes only the first when the caller did not ask for several", () => {
    const picked = vi.fn();
    show(picked);

    fireEvent.drop(target(), {
      dataTransfer: {
        files: [
          ORDER_FORM(),
          new File(["b"], "second.txt", { type: "text/plain" }),
        ],
      },
    });

    expect(picked).toHaveBeenCalledTimes(1);
    expect(picked.mock.calls[0][0].name).toBe("order_form.txt");
  });

  it("names every held file, so a short drop is visible before it is sent", () => {
    showMany(vi.fn(), [
      new File(["a"], "capture.md", { type: "text/markdown" }),
      new File(["b"], "records.md", { type: "text/markdown" }),
    ]);

    expect(screen.getByText("capture.md, records.md")).toBeTruthy();
  });

  // The zone is used for several kinds of file now, and a caller that narrows
  // the picker has no other way to tell whether it worked: a wrong or missing
  // `accept` still opens a dialog, just the wrong one.
  it("narrows the picker to what the caller asked for", () => {
    render(
      <LocaleProvider initial="en">
        <FileDropzone
          label="Document"
          emptyLabel="Select .vcf file"
          accept=".vcf,text/vcard"
          onPick={vi.fn()}
        />
      </LocaleProvider>,
    );

    expect(target().getAttribute("accept")).toBe(".vcf,text/vcard");
  });

  it("offers every file when the caller narrowed nothing", () => {
    show(vi.fn());

    expect(target().hasAttribute("accept")).toBe(false);
  });
});

// The prompt is a question until it is answered, and the answer takes the
// reader's own ink rather than the placeholder's. One class carries that, so
// nothing else fails when it goes.
it("marks the label as an answer once a file is chosen, and not before", () => {
  const { unmount } = show(vi.fn());
  expect(
    screen.getByText("Drop a file here, or click to choose one").className,
  ).not.toContain("chosen");
  unmount();

  show(vi.fn(), new File(["x"], "contract.pdf", { type: "application/pdf" }));
  expect(screen.getByText(/contract\.pdf/).className).toContain("chosen");
});

// A screenshot is pasted, not chosen: nothing focuses a file input to paste
// into, so an opted-in zone hears a paste on the whole page.
describe("pasting a file", () => {
  const SCREENSHOT = () =>
    new File(["png"], "image.png", { type: "image/png" });

  function paste(files: File[]) {
    const event = new Event("paste", { bubbles: true, cancelable: true });
    Object.defineProperty(event, "clipboardData", {
      value: { files, getData: () => "" },
    });
    document.body.dispatchEvent(event);
    return event;
  }

  function showPasteable(onPick: (file: File) => void, pasteable: boolean) {
    return render(
      <LocaleProvider initial="en">
        <FileDropzone
          label="Screenshot"
          emptyLabel="Paste a screenshot"
          onPick={onPick}
          pasteable={pasteable}
        />
      </LocaleProvider>,
    );
  }

  it("takes a pasted image when the zone asks for pastes", () => {
    const picked = vi.fn();
    showPasteable(picked, true);

    const event = paste([SCREENSHOT()]);

    expect(picked).toHaveBeenCalledTimes(1);
    expect(picked.mock.calls[0][0].name).toBe("image.png");
    expect(event.defaultPrevented).toBe(true);
  });

  it("leaves a paste of text alone", () => {
    const picked = vi.fn();
    showPasteable(picked, true);

    const event = paste([]);

    expect(picked).not.toHaveBeenCalled();
    expect(event.defaultPrevented).toBe(false);
  });

  it("ignores pastes unless the caller asked for them", () => {
    const picked = vi.fn();
    showPasteable(picked, false);

    paste([SCREENSHOT()]);

    expect(picked).not.toHaveBeenCalled();
  });
});
