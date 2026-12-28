import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type RenderResult,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import type { UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import {
  type FilterSpec,
  type ListPage,
  type ListQuery,
  type ListState,
  ListTable,
  type SavedViewTab,
  useListQuery,
  type ViewSpec,
} from "../components/listquery";
import type { ListChip } from "../design-system/listsurface";
import { LocaleProvider } from "../i18n";
import { filtersStepName, labelled } from "./listview.names";
import {
  openView,
  openViewStep,
  viewButton,
  walkBack,
} from "./listview.testkit";
import { meFixture } from "./mefixture";

export function render(ui: ReactNode): RenderResult {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  // A list reads nothing until /me names its reader scope.
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

export type Row = { id: string; name: string };

export function emptyPage(): ListPage<Row> {
  return { data: [], page: { next_cursor: null, has_more: false } };
}

export function ListTableHarness({
  fetchPage,
  chips,
  action,
  views,
  dataViews,
  dataChips,
  scopeKey,
  initialFilters,
  title,
  emptyNote,
  hideShortChrome,
}: Readonly<{
  fetchPage: (
    query: ListQuery,
    cursor: string | null,
    signal: AbortSignal,
  ) => Promise<ListPage<Row>>;
  chips?: readonly FilterSpec[];
  action?: ReactNode;
  views?: readonly ViewSpec[];
  dataViews?: readonly SavedViewTab[];
  dataChips?: readonly ListChip[];
  scopeKey?: string;
  initialFilters?: Readonly<Record<string, string>>;
  title?: string;
  emptyNote?: (state: ListState<Row>) => ReactNode;
  hideShortChrome?: boolean;
}>) {
  const state = useListQuery<Row>({
    key: "list-table-harness",
    initialSort: "-created_at",
    initialFilters,
    fetchPage,
  });
  return (
    <ListTable
      title={title}
      emptyNote={emptyNote?.(state)}
      hideShortChrome={hideShortChrome}
      state={state}
      unit="nav.contacts"
      columns={[
        {
          key: "name",
          header: "contacts.name",
          cell: (row: Row) => row.name,
          sort: "full_name",
        },
      ]}
      rowKey={(row) => row.id}
      chips={chips}
      dataChips={dataChips}
      views={views}
      dataViews={dataViews}
      action={action}
      scopeKey={scopeKey}
    />
  );
}

/** Opens View, its Filters step and one attribute's values, and returns those. */
export async function openFilterValues(
  user: Pick<UserEvent, "click">,
  attribute: string,
  scope?: HTMLElement,
): Promise<HTMLElement> {
  const step = await openFiltersStep(user, scope);
  await user.click(
    within(step).getByRole("button", { name: labelled(attribute) }),
  );
  return screen.findByRole("group", { name: attribute });
}

// The Filters step: the drawer behind the toolbar's Filters button where the
// list has one, else the View panel's step.
export async function openFiltersStep(
  user: Pick<UserEvent, "click">,
  scope: HTMLElement = document.body,
): Promise<HTMLElement> {
  // Waits for the toolbar, which a list still loading may not have drawn.
  const toolbar = (await viewButton(scope)).closest<HTMLElement>(".lt-tools");
  const trigger =
    toolbar &&
    within(toolbar).queryByRole("button", {
      name: new RegExp(`^${filtersStepName()}`),
    });
  if (!trigger) {
    return openViewStep(user, filtersStepName(), scope);
  }
  await user.click(trigger);
  const drawer = await screen.findByRole("dialog", {
    name: filtersStepName(),
  });
  return within(drawer).findByRole("group", { name: filtersStepName() });
}

/**
 * Draws the list as `layout` through its switch. It stands on the toolbar's row
 * where the window is wide enough, else in View, whose panel then closes.
 */
export async function showLayout(
  user: Pick<UserEvent, "click" | "keyboard">,
  layout: string,
): Promise<void> {
  const toolbar = (await viewButton()).closest<HTMLElement>(".lt-tools");
  const inRow = toolbar?.querySelector<HTMLElement>(".lt-layout");
  if (inRow) {
    await user.click(within(inRow).getByRole("button", { name: layout }));
    return;
  }
  const panel = await openView(user);
  // A panel left on a step walks back to its rows, where the switch stands.
  await walkBack(panel, user);
  await user.click(within(panel).getByRole("button", { name: layout }));
  await user.keyboard("{Escape}");
}
