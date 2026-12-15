/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider, translate } from "../i18n";
import { ProblemError } from "../lib/problem";
import { Button } from "./atoms";
import { QueryStates, WriteRefused } from "./querystates";

const t = (key: Parameters<typeof translate>[1]) => translate("en", key);

afterEach(() => {
  cleanup();
  window.location.hash = "";
  // Restored here rather than at the end of the case that installed a spy.
  // A case that fails its assertion never reaches its own teardown. A leaked
  // console spy then silences the rest of the file, which looks like a
  // suite that passes.
  vi.restoreAllMocks();
});

function render(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("QueryStates", () => {
  const failing = (error: unknown) => ({
    isPending: false,
    isError: true,
    error,
    refetch: () => undefined,
  });

  it("prints the server's detail for a failed query", () => {
    render(
      <QueryStates
        query={failing(new ProblemError({ detail: "no seat" }))}
        pendingLabel="Loading the section"
      >
        {null}
      </QueryStates>,
    );
    expect(screen.getByText("no seat")).toBeTruthy();
  });

  // A read that finds no record or link: a retry cannot help, so the screen's
  // own statement stands in for the failure card.
  for (const status of [404, 410, 422]) {
    it(`draws the screen's gone state, with no retry, for a ${status}`, () => {
      render(
        <QueryStates
          query={failing(new ProblemError({ status, detail: "not found" }))}
          pendingLabel="Loading the deal"
          gone={<p>The deal is gone</p>}
        >
          {null}
        </QueryStates>,
      );
      expect(screen.getByText("The deal is gone")).toBeTruthy();
      expect(screen.queryByText(t("common.error"))).toBeNull();
      expect(
        screen.queryByRole("button", { name: t("common.retry") }),
      ).toBeNull();
    });
  }

  for (const status of [403, 500, 503]) {
    it(`keeps the failure card and its retry for a ${status}, gone state or not`, () => {
      render(
        <QueryStates
          query={failing(new ProblemError({ status, detail: "boom" }))}
          pendingLabel="Loading the deal"
          gone={<p>The deal is gone</p>}
        >
          {null}
        </QueryStates>,
      );
      expect(screen.queryByText("The deal is gone")).toBeNull();
      expect(
        screen.getByRole("button", { name: t("common.retry") }),
      ).toBeTruthy();
    });
  }

  it("prints the shared line, not the message, when the failure is not a problem", () => {
    render(
      <QueryStates
        query={failing(new TypeError("Failed to fetch"))}
        pendingLabel="Loading the section"
      >
        {null}
      </QueryStates>,
    );
    expect(screen.getByText(t("common.errorNoCause"))).toBeTruthy();
    expect(screen.queryByText(/Failed to fetch/)).toBeNull();
  });

  // Every query-backed card in the product renders its failure through here.
  // A failure that does not reach a reader who cannot see the screen fails
  // them on most of the product at once.
  it("announces a failed load, headline and cause in one region", () => {
    render(
      <QueryStates
        query={failing(new ProblemError({ detail: "no seat" }))}
        pendingLabel="Loading the section"
      >
        {null}
      </QueryStates>,
    );
    const announced = screen.getByRole("alert");
    // Both, in the one region: a reader who hears only "Couldn't load this
    // view" has been told less than the screen says.
    expect(announced.textContent).toContain(t("common.error"));
    expect(announced.textContent).toContain("no seat");
    // Retry is a control to reach, not a sentence to hear.
    expect(
      within(announced).queryByRole("button", { name: t("common.retry") }),
    ).toBeNull();
    expect(
      screen.getByRole("button", { name: t("common.retry") }),
    ).toBeTruthy();
  });

  it("keeps a 404 a failed load with Retry when the screen draws no gone state, since it may be a scope refusal", () => {
    render(
      <QueryStates
        query={failing(new ProblemError({ status: 404, detail: "not found" }))}
        pendingLabel="Loading the section"
      >
        {null}
      </QueryStates>,
    );
    expect(screen.getByText(t("common.error"))).toBeTruthy();
    expect(
      screen.getByRole("button", { name: t("common.retry") }),
    ).toBeTruthy();
  });

  it("reports a load in progress as busy, since the shimmer bars say nothing", () => {
    render(
      <QueryStates
        pendingLabel="Loading the section"
        query={{
          isPending: true,
          isError: false,
          error: null,
          refetch: () => undefined,
        }}
      >
        {null}
      </QueryStates>,
    );
    const loading = screen.getByRole("status");
    expect(loading.getAttribute("aria-busy")).toBe("true");
    // And nothing claims to have failed while it is still loading.
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("QueryStates keep", () => {
  type Read = Parameters<typeof QueryStates>[0]["query"];
  const answered: Read = {
    isPending: false,
    isError: false,
    error: null,
    data: { rows: 1 },
    refetch: () => undefined,
  };
  const refreshFailed: Read = {
    ...answered,
    isError: true,
    error: new ProblemError({ status: 503, detail: "refresh down" }),
  };

  // Stands in for a row that holds an open dialog: its state is what a
  // remount would lose.
  function Counter() {
    const [count, setCount] = useState(0);
    return (
      <button type="button" onClick={() => setCount(count + 1)}>
        Pressed {count}
      </button>
    );
  }

  function Kept({ query }: Readonly<{ query: Read }>) {
    return (
      <QueryStates query={query} pendingLabel="Loading the rows" keep>
        <Counter />
      </QueryStates>
    );
  }

  it("draws the pending state while the first read is out", () => {
    render(
      <Kept
        query={{
          isPending: true,
          isError: false,
          error: null,
          refetch: () => undefined,
        }}
      />,
    );
    expect(screen.getByRole("status").getAttribute("aria-busy")).toBe("true");
    expect(screen.queryByRole("button", { name: /Pressed/ })).toBeNull();
  });

  it("keeps the children under a failure line when a refresh of a read that answered fails", () => {
    render(<Kept query={refreshFailed} />);
    expect(screen.getByRole("alert").textContent).toBe("refresh down");
    expect(screen.getByRole("button", { name: "Pressed 0" })).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: t("common.retry") }),
    ).toBeNull();
  });

  it("keeps a child's state through the step from answered to a failed refresh", async () => {
    const user = userEvent.setup();
    const client = new QueryClient();
    const drawn = (query: Read) => (
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <Kept query={query} />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const { rerender } = rtlRender(drawn(answered));
    await user.click(screen.getByRole("button", { name: "Pressed 0" }));
    rerender(drawn(refreshFailed));
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Pressed 1" })).toBeTruthy();
    rerender(drawn(answered));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: "Pressed 1" })).toBeTruthy();
  });

  it("keeps the children through a network failure", () => {
    render(
      <Kept query={{ ...refreshFailed, error: new TypeError("offline") }} />,
    );
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Pressed 0" })).toBeTruthy();
  });

  it.each([401, 403])(
    "drops the children for the failure card when a refresh answers %s",
    (status) => {
      render(
        <Kept
          query={{
            ...refreshFailed,
            error: new ProblemError({ status, detail: "access refused" }),
          }}
        />,
      );
      expect(screen.queryByRole("button", { name: /Pressed/ })).toBeNull();
      expect(
        screen.getByRole("button", { name: t("common.retry") }),
      ).toBeTruthy();
    },
  );

  it("falls back to the failure card and Retry when no read has answered", () => {
    const retry = vi.fn();
    render(
      <Kept
        query={{
          ...refreshFailed,
          data: undefined,
          refetch: retry,
        }}
      />,
    );
    expect(screen.queryByRole("button", { name: /Pressed/ })).toBeNull();
    screen.getByRole("button", { name: t("common.retry") }).click();
    expect(retry).toHaveBeenCalledOnce();
  });

  it("drops the children for the failure card without keep, data or not", () => {
    render(
      <QueryStates query={refreshFailed} pendingLabel="Loading the rows">
        <Counter />
      </QueryStates>,
    );
    expect(screen.queryByRole("button", { name: /Pressed/ })).toBeNull();
    expect(
      screen.getByRole("button", { name: t("common.retry") }),
    ).toBeTruthy();
  });
});

describe("WriteRefused", () => {
  const tooLong = new ProblemError({
    status: 422,
    code: "validation_error",
    detail: "a signature's html is at most 10000 characters, this one is 10001",
    details: {
      errors: [
        {
          field: "html",
          code: "too_long",
          message:
            "a signature's html is at most 10000 characters, this one is 10001",
          max: 10000,
        },
      ],
    },
  });

  it("names the field by the form's own label, and its limit, in the reader's language", async () => {
    const client = new QueryClient();
    rtlRender(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="de">
          <WriteRefused
            titleKey="common.error"
            error={tooLong}
            fieldLabels={{ html: "HTML-Signatur" }}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    expect(
      await screen.findByText("HTML-Signatur: höchstens 10.000 Zeichen."),
    ).toBeTruthy();
  });

  it("draws nothing while there is no cause to say", () => {
    const { container } = render(
      <WriteRefused titleKey="common.error" error={null} />,
    );
    expect(container.textContent).toBe("");
  });

  it("is an alert the refused control can name by its id", () => {
    render(
      <WriteRefused
        titleKey="common.error"
        message="The connection dropped."
        id="refusal"
      />,
    );
    const alert = screen.getByRole("alert");
    expect(alert.id).toBe("refusal");
    expect(within(alert).getByText(t("common.error"))).toBeTruthy();
    expect(within(alert).getByText("The connection dropped.")).toBeTruthy();
  });

  it("fills a parameterised heading with the caller's words", () => {
    render(
      <WriteRefused
        titleKey="create.notSavedNamed"
        titleValues={{ record: "Company" }}
        message="The server said no."
      />,
    );
    expect(screen.getByText("Company not saved")).toBeTruthy();
  });

  it("offers a failed read its retry", () => {
    const retry = vi.fn();
    render(
      <WriteRefused
        titleKey="common.error"
        error={new Error("network down")}
        actions={<Button onClick={retry}>{t("common.retry")}</Button>}
      />,
    );
    screen.getByRole("button", { name: t("common.retry") }).click();
    expect(retry).toHaveBeenCalledOnce();
  });
});
