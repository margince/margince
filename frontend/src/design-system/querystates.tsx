import { type ReactNode, useRef } from "react";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  accessRefused,
  type FieldLabels,
  isGone,
  problemCodeOf,
  problemMessageOf,
  problemReferenceOf,
} from "../lib/problem";
import { Button, EmptyState, PendingBody } from "./atoms";
import { Callout } from "./callout";
import { ErrorLine } from "./errorline";
import { useLoadMoreFocus } from "./loadmorefocus";
import "./querystates.css";

// The minimal read surface QueryGate/QueryStates need. A real react-query
// `UseQueryResult<Data>` is structurally assignable to it, and a hook that
// merges several queries (e.g. the decided-approvals fan-out) can return a
// plain object of this shape, with no `as unknown as UseQueryResult` cast.
export interface QueryLike<Data> {
  isPending: boolean;
  isError: boolean;
  error: unknown;
  data: Data | undefined;
  refetch: () => unknown;
}

/** A timed-out secondary read keeps the rest of the record usable. */
export function ReadTimeout({
  query,
}: Readonly<{ query: Pick<QueryLike<unknown>, "error" | "refetch"> }>) {
  const t = useT();
  if (problemCodeOf(query.error) !== "request_timed_out") return null;
  return (
    <ErrorLine
      error={query.error}
      actions={
        <Button onClick={() => void query.refetch()}>
          {t("common.retry")}
        </Button>
      }
    />
  );
}

// The pending and error halves of the screen-state matrix: one skeleton
// spelling and one error+retry spelling for every query-backed screen.
// A useQuery and a useInfiniteQuery both expose this isPending/isError/error/refetch shape.
// Success rendering stays the caller's job. Some screens want QueryGate's empty
// check, and others (the History timelines) need grouping and pagination that
// no single success renderer could cover.
export function QueryStates({
  query,
  pendingLabel,
  pendingLines,
  gone,
  keep = false,
  failedLabel,
  children,
}: Readonly<{
  query: Readonly<{
    isPending: boolean;
    isError: boolean;
    error: unknown;
    data?: unknown;
    refetch: () => unknown;
  }>;
  // What this particular read is fetching, and how much room it will need.
  // Most screens answer the generic question, and the generic answer is true
  // for them. A screen whose body is a table or a timeline says so. Otherwise
  // its content lands in a third of the space the placeholder held and pushes
  // the page down as it arrives.
  pendingLabel: string;
  pendingLines?: number;
  // What a screen draws when its read finds no record or link (see `isGone`).
  // Without it such a failure keeps Retry, as its 404 may be a scope refusal.
  gone?: ReactNode;
  // A read that has answered keeps its children through a failed refresh. The
  // failure is a line above them, so a poll never closes a dialog they hold.
  // A 401 or 403 is no failed refresh: it drops them for the failure card.
  keep?: boolean;
  // The screen's own sentence for a failed read. It stands in for the generic
  // one and the server's cause; the request reference stays.
  failedLabel?: string;
  children: ReactNode;
}>) {
  const t = useT();
  if (query.isPending) {
    return (
      <PendingBody
        label={pendingLabel ?? t("common.loading")}
        lines={pendingLines}
      />
    );
  }
  if (query.isError && gone && isGone(query.error)) {
    return <>{gone}</>;
  }
  // A refusal of access takes back what the read showed: the reader may no
  // longer see it.
  const kept =
    query.isError &&
    keep &&
    query.data !== undefined &&
    !accessRefused(query.error);
  if (query.isError && !kept) {
    return (
      <EmptyState>
        {/* role="alert" (the assertive live region), because this subtree
            mounts carrying its message. A polite region inserted with its text
            is often never announced; an assertive one is announced on insertion.
            confirmmodal.tsx marks its mutation failure the same way. Headline
            and cause share one region so the reader hears a whole failure.
            Retry stays outside it: a live region reads out its contents, and
            the button is something to reach, not something to hear. */}
        <div role="alert">
          <p>{failedLabel ?? t("common.error")}</p>
          <p className="querygate-cause">
            {failedLabel === undefined
              ? problemMessageOf(query.error, t)
              : problemReferenceOf(query.error, t)}
          </p>
        </div>
        <Button onClick={() => query.refetch()} className="querygate-retry">
          {t("common.retry")}
        </Button>
      </EmptyState>
    );
  }
  // One shape with or without the line, so a failed refresh keeps the
  // children's state instead of mounting them again one slot down.
  return (
    <>
      {kept && <ErrorLine error={query.error} />}
      {children}
    </>
  );
}

/**
 * A refused write or failed read, beside the control that asked. The heading
 * is a catalog key. The cause is `message`, else derived from `error`; with
 * neither, it draws nothing.
 */
export function WriteRefused({
  titleKey,
  titleValues,
  message,
  error,
  fieldLabels,
  id,
  actions,
}: Readonly<{
  titleKey: MessageKey;
  /** The words a parameterised heading names, such as the record's name. */
  titleValues?: Readonly<Record<string, string>>;
  message?: string | null;
  error?: unknown;
  /** The form's own words for the fields a refusal may name. */
  fieldLabels?: FieldLabels;
  /** For the `aria-describedby` of the control that was refused. */
  id?: string;
  /** What the reader can do about it: a retry, a way back out. */
  actions?: ReactNode;
}>) {
  const t = useT();
  const cause =
    message ??
    (error === null || error === undefined
      ? null
      : problemMessageOf(error, t, undefined, fieldLabels));
  if (cause === null) {
    return null;
  }
  return (
    <RefusedCallout
      title={t(titleKey, titleValues)}
      cause={cause}
      id={id}
      actions={actions}
    />
  );
}

/** The card `WriteRefused` and `PanelNotices` draw, for a title already in words. */
export function RefusedCallout({
  title,
  cause,
  id,
  actions,
}: Readonly<{
  title: string;
  cause: string;
  id?: string;
  actions?: ReactNode;
}>) {
  return (
    <Callout
      kind="outcome"
      tone="danger"
      title={title}
      id={id}
      actions={actions}
    >
      {cause}
    </Callout>
  );
}

type LoadMoreProps = Readonly<{
  query: Readonly<{
    hasNextPage: boolean;
    isFetchingNextPage: boolean;
    fetchNextPage: () => unknown;
  }>;
  // A list that pages over something named can say what comes next.
  label?: string;
}>;

// The one "Load more" spelling for every keyset-paginated infinite query
// (record history, field history, the settings audit log). A small button
// fetches the next page and stays pending while it reads: focus stays on it
// and it shows the turning mark. It renders only while the query still
// reports another page.
export function LoadMoreButton(props: LoadMoreProps) {
  return props.query.hasNextPage ? <NextPageButton {...props} /> : null;
}

// Apart from the check above, so this unmounts with the last page whether the
// check or the caller takes the button away.
function NextPageButton({ query, label }: LoadMoreProps) {
  const t = useT();
  const button = useRef<HTMLButtonElement>(null);
  const keepPlace = useLoadMoreFocus(button);
  return (
    <Button
      ref={button}
      className="load-more"
      pending={query.isFetchingNextPage}
      onClick={(press) => {
        keepPlace(press);
        query.fetchNextPage();
      }}
    >
      {label ?? t("list.loadMore")}
    </Button>
  );
}

export function QueryGate<Data>({
  query,
  empty,
  pendingLabel,
  pendingLines,
  gone,
  children,
}: Readonly<{
  query: QueryLike<Data>;
  empty?: (data: Data) => boolean;
  // Forwarded to QueryStates: the gate adds the empty check, not a second
  // pending state, so there is one place a screen names its wait.
  pendingLabel: string;
  pendingLines?: number;
  gone?: ReactNode;
  children: (data: Data) => ReactNode;
}>) {
  const t = useT();
  // A QueryLike isn't a discriminated union, so TS can't narrow it. Past
  // QueryStates' pending/error guards `data` is present. So success rendering
  // keys off its presence, not a react-query `isSuccess` flag that the merged
  // fan-out hooks don't expose.
  const data = query.data;
  let success: ReactNode = null;
  if (data !== undefined) {
    success = empty?.(data) ? (
      <EmptyState>{t("common.empty")}</EmptyState>
    ) : (
      children(data)
    );
  }
  return (
    <QueryStates
      query={query}
      pendingLabel={pendingLabel}
      pendingLines={pendingLines}
      gone={gone}
    >
      {success}
    </QueryStates>
  );
}
