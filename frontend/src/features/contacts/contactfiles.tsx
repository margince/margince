import { useInfiniteQuery } from "@tanstack/react-query";
import { useCallback, useRef, useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { AddDocumentDialog } from "../../components/adddocument";
import {
  AttachmentGrid,
  AttachmentTile,
  CATEGORY_LABELS,
  categoryCuts,
} from "../../components/attachmenttile";
import { ChatCapture } from "../../components/chatcapture";
import { FileVerbs } from "../../components/filerowverbs";
import { Button } from "../../design-system/atoms";
import { FilterPills } from "../../design-system/filterpills";
import { Panel, PanelBody } from "../../design-system/panel";
import { LoadMoreButton } from "../../design-system/querystates";
import {
  type SectionState,
  SurfaceState,
} from "../../design-system/surfacestate";
import { useT } from "../../i18n";
import { useCanWriteRecord } from "../../lib/capability";
import { labelFor } from "../../lib/labelfor";
import { unwrap } from "../../lib/problem";
import "./contact360.css";
import { contactFilesKey } from "../../lib/attachmentkeys";

// The contact's own files: unlike the sibling tabs in contacttabs.tsx, this one
// is not a read of the 360 composite — the 360 does not carry attachments —
// so it fetches its own page and classifies its own state rather than reusing
// `sectionState`, which exists for a section of a payload this tab never
// receives.
//
// It is also the one tab here that WRITES. The upload is the account library's
// own dialog (adddocument.tsx), anchored on this contact rather than on a
// company — a second upload form for the same endpoint would be a second set of
// answers about size limits, partial failures and what a category means.

type Attachment = components["schemas"]["Attachment"];
type Category = NonNullable<Attachment["category"]>;

// The most a reader is asked to scan at once on a record page: enough to
// recognise a contact that has been busy, and the rest is one button away.
const PAGE_LIMIT = 20;

// The cuts always offered; a category a contact's files seldom carry joins
// the row only when a file does.
const STEADY_CUTS: readonly Category[] = [
  "offer",
  "legal",
  "email_attachment",
  "other",
];

/**
 * The contact's files as the walk has read them so far. The tab and the tab
 * strip's count share it, so the count costs no second request. `hasMore` is
 * the server's statement, read off the newest page the walk has reached, not
 * `hasNextPage`. A page that reports more rows without a cursor is still cut.
 */
export function useContactFiles(contactId: string) {
  const query = useInfiniteQuery({
    queryKey: contactFilesKey(contactId),
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) => {
      return unwrap(
        await api.GET("/attachments", {
          params: {
            query: {
              entity_type: "contact",
              entity_id: contactId,
              limit: PAGE_LIMIT,
              ...(pageParam ? { cursor: pageParam } : {}),
            },
          },
        }),
      );
    },
    getNextPageParam: (last) => last.page.next_cursor ?? null,
  });
  const files = query.data?.pages.flatMap((page) => page.data) ?? [];
  const hasMore = query.data?.pages.at(-1)?.page.has_more ?? false;
  return { query, files, hasMore };
}

// Its own endpoint, so its own state: a failed read and an empty library are
// different sentences. `partial` keeps the rows read so far beside the
// sentence that says more remain. A page that fails part-way through the walk
// keeps the rows already read, and the Load more button is the retry.
function filesState(
  query: ReturnType<typeof useContactFiles>["query"],
  shown: number,
  hasMore: boolean,
): SectionState {
  if (query.isPending) return "loading";
  if (shown === 0) return query.isError ? "failed" : "empty";
  return hasMore ? "partial" : "ready";
}

export function ContactFilesTab({
  contactId,
  contactName,
  writable,
  refusedReasonId,
  onOpenEmail,
}: Readonly<{
  contactId: string;
  // The contact's own `writable`: Edit and Delete on a file run through the
  // contact's write gate, like the upload.
  writable?: boolean;
  // Named in the warning when a pasted chat shows someone else.
  contactName: string;
  /** Opens a mail in the page's drawer, from the line naming a file's mail. */
  onOpenEmail?: (activityId: string) => void;
  // The id of the page's sentence about why this contact takes no changes,
  // while it does not. The upload hangs a file on the contact through the
  // contact's own write gate. The same fact refuses it as every other write
  // on the page.
  refusedReasonId?: string;
}>) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const [capturing, setCapturing] = useState(false);
  const [category, setCategory] = useState<Category | "">("");
  const mayWrite = useCanWriteRecord("contact", { writable });
  const listRegion = useRef<HTMLDivElement | null>(null);
  const focusLanding = useCallback(() => listRegion.current, []);
  const { query, files, hasMore } = useContactFiles(contactId);
  const state = filesState(query, files.length, hasMore);
  const shown = category
    ? files.filter((file) => file.category === category)
    : files;

  return (
    <div className="record-stack">
      {capturing && (
        <ChatCapture
          record={{ type: "contact", id: contactId, name: contactName }}
          onClose={() => setCapturing(false)}
        />
      )}
      <Panel
        title={t("tab.documents")}
        // Offered in every state. An empty library is what the upload exists to
        // leave. Withholding it on an empty or failed read would hide the
        // control when it is wanted.
        titleAction={
          <>
            <Button
              variant="aiQuiet"
              reasonId={refusedReasonId}
              disabled={capturing}
              onClick={() => setCapturing(true)}
            >
              {t("chatCapture.action")}
            </Button>
            <Button reasonId={refusedReasonId} onClick={() => setAdding(true)}>
              {t("docs.add.action")}
            </Button>
          </>
        }
        // Passed only where another page exists: the band draws itself whenever
        // it is given anything.
        footer={
          query.hasNextPage ? <LoadMoreButton query={query} /> : undefined
        }
      >
        <AddDocumentDialog
          anchor={{ record: "contact", id: contactId }}
          open={adding}
          onClose={() => setAdding(false)}
        />
        {files.length > 0 && (
          <PanelBody>
            <FileCuts
              files={files}
              complete={!hasMore}
              value={category}
              onChange={setCategory}
            />
          </PanelBody>
        )}
        {shown.length > 0 && (
          <div ref={listRegion} tabIndex={-1}>
            <FilesGrid
              files={shown}
              mayWrite={mayWrite}
              focusLanding={focusLanding}
              onOpenEmail={onOpenEmail}
            />
          </div>
        )}
        {state !== "ready" || shown.length === 0 ? (
          <PanelBody>
            <SurfaceState
              loadingLabel={t("tab.documents")}
              state={state === "ready" ? "empty" : state}
              emptyLabel={t(
                category ? "docs.noneInCategory" : "contact.documents.empty",
              )}
              detail={
                state === "failed"
                  ? { onRetry: () => void query.refetch() }
                  : undefined
              }
            >
              {null}
            </SurfaceState>
          </PanelBody>
        ) : null}
      </Panel>
    </div>
  );
}

// The cuts through the files by category. A count only once the walk has
// read every page: before that it would be a floor printed as a count.
function FileCuts({
  files,
  complete,
  value,
  onChange,
}: Readonly<{
  files: readonly Attachment[];
  complete: boolean;
  value: Category | "";
  onChange: (next: Category | "") => void;
}>) {
  const t = useT();
  const countOf = (key: Category) =>
    files.filter((file) => file.category === key).length;
  const cuts = categoryCuts(files, STEADY_CUTS, value);
  return (
    <FilterPills
      label={t("docs.filterLabel")}
      value={value}
      onChange={onChange}
      pills={[
        {
          value: "",
          label: t("docs.category.all"),
          count: complete ? files.length : undefined,
        },
        ...cuts.map((key) => ({
          value: key,
          label: t(labelFor(CATEGORY_LABELS, key)),
          count: complete ? countOf(key) : undefined,
        })),
      ]}
    />
  );
}

// One tile per file. The NAME opens it, as it does on the account's own list:
// the title if somebody gave it one, else the filename.
function FilesGrid({
  files,
  mayWrite,
  focusLanding,
  onOpenEmail,
}: Readonly<{
  files: readonly Attachment[];
  mayWrite: boolean;
  focusLanding: () => HTMLElement | null;
  onOpenEmail?: (activityId: string) => void;
}>) {
  return (
    <PanelBody>
      <AttachmentGrid>
        {files.map((file) => (
          <li key={file.id}>
            <AttachmentTile
              file={file}
              onOpenEmail={onOpenEmail}
              verbs={
                mayWrite && (
                  <FileVerbs file={file} focusLanding={focusLanding} />
                )
              }
            />
          </li>
        ))}
      </AttachmentGrid>
    </PanelBody>
  );
}
