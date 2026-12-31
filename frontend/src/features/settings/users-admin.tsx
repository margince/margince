import { useDeferredValue, useId, useMemo, useState } from "react";
import {
  Button,
  EmptyState,
  Field,
  Modal,
  SearchField,
} from "../../design-system/atoms";
import { DataTable, type DataTableColumn } from "../../design-system/datatable";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryStates } from "../../design-system/querystates";
import { ScrollSentinel } from "../../design-system/scrollsentinel";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useMemberRefresh } from "../../lib/memberrefresh";
import { useMe } from "../../lib/session";
import "./users-admin.css";
import { PageHeadAction } from "../../components/pageheadaction";
import { useRoster } from "../../components/roster";
import { InviteUserForm } from "../../components/users-invite-form";
import {
  PasswordLinkModal,
  usePasswordLink,
} from "../../components/users-password-link";
import { ErrorLine } from "../../design-system/errorline";
import { FilterBar } from "../../design-system/filterbar";
import { useCan, useCanWrite } from "../../lib/capability";
import {
  type AssignableRole,
  useAssignableRoles,
} from "../../lib/roles.queries";
import { usePageReadOnly } from "./settingsnav";
import { useEntityColumn } from "./users-entitycell";
import {
  MemberActivity,
  MemberIdentity,
  MemberTeams,
} from "./users-membercells";
import { matchingMembers, type User, useMembers } from "./users-members";
import { MemberVerbs } from "./users-memberverbs";
import { MemberRole, roleRefusal, withRoles } from "./users-rolecell";

export function UsersAdminCard() {
  const me = useMe();
  // `useCanWrite`: the seat ceiling refuses a read seat holding the grant. Every
  // verb needs the read too, or a role change replaces roles the reader cannot see.
  const administersRoster = useCan("user_admin", "read");
  const mayInvite = useCanWrite("user_admin", "create");
  const mayChangeRole = useCanWrite("user_admin", "update");
  return (
    <MembersCard
      me={me.data?.user.id}
      probeSettled={me.isSuccess}
      probing={me.isPending}
      // Only where no email channel exists; elsewhere the invite mail carries it.
      canIssueLink={me.data?.admin_password_link ?? false}
      management={administersRoster}
      canInvite={administersRoster && mayInvite}
      canChangeRole={administersRoster && mayChangeRole}
      readOnlyPage={usePageReadOnly("members")}
    />
  );
}

function MembersCard({
  me,
  probeSettled,
  probing,
  canIssueLink,
  management,
  canInvite,
  canChangeRole,
  readOnlyPage,
}: Readonly<{
  me: string | undefined;
  probeSettled: boolean;
  probing: boolean;
  canIssueLink: boolean;
  management: boolean;
  canInvite: boolean;
  canChangeRole: boolean;
  readOnlyPage: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const members = useMembers();
  const [search, setSearch] = useState("");
  const read = withRoles(
    members,
    useAssignableRoles(canChangeRole),
    canChangeRole,
  );
  // A reader who may change nothing gets the page's read-only notice. The card
  // speaks only for the partial posture that notice cannot see.
  const posture =
    probeSettled && !readOnlyPage && management && !canChangeRole
      ? t("users.role.withheld")
      : null;
  const loaded = read.data !== undefined && !probing;
  // The field repaints on every key; the list follows when React has time. A
  // roster of hundreds made each letter wait for every row to draw again.
  const shownSearch = useDeferredValue(search);
  // The query's own list, not `read.data.list`. `read` is handed on below, so
  // the React Compiler cannot keep a memo that depends on it.
  const roster = members.data;
  const matching = useMemo(
    () => (roster ? matchingMembers(roster, shownSearch) : []),
    [roster, shownSearch],
  );
  return (
    <>
      {loaded && canInvite && (
        <PageHeadAction>
          <InviteAction canIssueLink={canIssueLink} />
        </PageHeadAction>
      )}
      <FilterBar
        label={t("users.search")}
        actions={
          search ? (
            <Button variant="ghost" onClick={() => setSearch("")}>
              {t("users.clearSearch")}
            </Button>
          ) : null
        }
        caption={
          read.data
            ? t("users.resultCount", {
                matching: formatNumber(matching.length, locale),
                total: formatNumber(read.data.list.length, locale),
              })
            : undefined
        }
      >
        <Field label={t("users.search")}>
          {(control) => (
            <SearchField
              {...control}
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t("users.searchPlaceholder")}
            />
          )}
        </Field>
      </FilterBar>
      <Panel>
        {read.isError && read.data !== undefined && (
          <PanelBody>
            <ErrorLine error={read.error} />
            <Button variant="ghost" onClick={() => void read.refetch?.()}>
              {t("common.retry")}
            </Button>
          </PanelBody>
        )}
        {posture && (
          <PanelBody>
            <PanelIntro>{posture}</PanelIntro>
          </PanelBody>
        )}
        {/* Until /me answers the role picker's read is not known to be needed, and
            drawing the roster early would drop back to pending once it is. */}
        {read.data === undefined || probing ? (
          <PanelBody>
            <QueryStates
              query={probing ? { ...read, isPending: true } : read}
              pendingLabel={t("users.membersTitle")}
            >
              {null}
            </QueryStates>
          </PanelBody>
        ) : read.data.list.length === 0 ? (
          <PanelBody>
            <EmptyState>{t("users.empty")}</EmptyState>
          </PanelBody>
        ) : (
          <MembersTable
            list={matching}
            search={shownSearch}
            allMembers={read.data.list}
            roles={read.data.roles}
            management={management}
            canChangeRole={canChangeRole}
            refusalOf={(member, list, roles) =>
              roleRefusal(member, {
                roster: list,
                roles,
                canChangeRole,
                meId: me,
                t,
              })
            }
          />
        )}
      </Panel>
    </>
  );
}

// Server order is join order (created_at, id), which the Added line reads
// back; re-sorting the first page here would misstate the pages after it.
function MembersTable({
  list,
  search,
  allMembers,
  roles,
  management,
  canChangeRole,
  refusalOf,
}: Readonly<{
  list: User[];
  /** The search the list answers. A new one starts again at the first batch. */
  search: string;
  allMembers: User[];
  roles: readonly AssignableRole[];
  management: boolean;
  canChangeRole: boolean;
  refusalOf: (
    member: User,
    list: readonly User[],
    roles: readonly AssignableRole[],
  ) => ReturnType<typeof roleRefusal>;
}>) {
  const t = useT();
  const teamNames = useTeamNames(management);
  // Back to the first batch on every change of search, a return to an
  // earlier one included. Clearing a narrow search must not redraw at once
  // every row a wider one had loaded.
  const [drawn, setDrawn] = useState({ search, count: MEMBER_BATCH });
  if (drawn.search !== search) {
    setDrawn({ search, count: MEMBER_BATCH });
  }
  const count = drawn.search === search ? drawn.count : MEMBER_BATCH;
  const entity = useEntityColumn(management, canChangeRole);
  const member: DataTableColumn<User> = {
    key: "member",
    header: t("users.col.member"),
    render: (u) => <MemberIdentity member={u} />,
  };
  const activity: DataTableColumn<User> = {
    key: "activity",
    header: t("users.col.activity"),
    render: (u) => <MemberActivity member={u} management={management} />,
  };
  // Without `user_admin:read` the roster omits roles, teams, last activity and
  // verbs, so that reader sees only who each member is and when they joined.
  const columns: DataTableColumn<User>[] = management
    ? [
        member,
        {
          key: "role",
          header: t("users.roleLabel"),
          render: (u) => (
            <MemberRole
              member={u}
              roles={roles}
              refusal={refusalOf(u, allMembers, roles)}
            />
          ),
        },
        {
          key: "teams",
          header: t("users.teamsLabel"),
          render: (u) => <MemberTeams ids={u.team_ids} names={teamNames} />,
        },
        ...(entity
          ? [
              {
                ...entity,
                render: (u: User) => (
                  <span className="users-entity">{entity.render(u)}</span>
                ),
              },
            ]
          : []),
        activity,
        {
          key: "verbs",
          header: t("table.actions"),
          headerHidden: true,
          fold: "end",
          render: (u) => <MemberVerbs member={u} members={allMembers} />,
        },
      ]
    : [member, activity];
  if (list.length === 0)
    return (
      <PanelBody>
        <EmptyState>{t("users.noSearchResults")}</EmptyState>
      </PanelBody>
    );
  // The sentinel's cursor is where the next batch starts: an index, never shown.
  const nextBatch = count < list.length ? `row-${count}` : undefined;
  // Drawn a batch at a time: every row is a handful of cells with verbs. A
  // roster of a thousand drew tens of thousands of nodes before the first
  // paint. The caption above still counts every match.
  return (
    <>
      <div className="users-members-table">
        <DataTable
          fold
          bleed
          label={t("users.membersTitle")}
          columns={columns}
          rows={list.length > count ? list.slice(0, count) : list}
          rowKey={(u) => u.id}
        />
      </div>
      <ScrollSentinel
        list={search}
        cursor={nextBatch}
        loading={false}
        failed={false}
        onLoadMore={() => setDrawn({ search, count: count + MEMBER_BATCH })}
      />
    </>
  );
}

/** How many member rows are drawn at once. */
export const MEMBER_BATCH = 100;

function useTeamNames(enabled: boolean): ReadonlyMap<string, string> {
  // roster-failure: names a member's teams only; nothing here is picked.
  const teams = useRoster("team", enabled);
  const names = new Map<string, string>();
  for (const entry of teams.data ?? []) {
    if ("name" in entry) {
      names.set(entry.id, entry.name);
    }
  }
  return names;
}

// Inviting is four decisions committed together, so the header carries the
// verb and the form (shared with the setup journey) lives in the dialog.
function InviteAction({ canIssueLink }: Readonly<{ canIssueLink: boolean }>) {
  const t = useT();
  const refresh = useMemberRefresh();
  const formTitleId = useId();
  const [open, setOpen] = useState(false);
  // With no email channel the invite alone leaves a member who cannot sign in,
  // so the link is minted at once. The member's menu keeps the verb.
  const [invited, setInvited] = useState<{ id: string; name: string } | null>(
    null,
  );
  const passwordLink = usePasswordLink();

  return (
    <>
      {/* Named for what it opens: the dialog's own submit reads "Invite". */}
      <Button onClick={() => setOpen(true)}>{t("users.inviteOpen")}</Button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={formTitleId}
        intent="form"
      >
        <InviteUserForm
          titleId={formTitleId}
          onInvited={(member) => {
            // Closes on the write that landed: a refused invite keeps what was typed.
            setOpen(false);
            void refresh();
            if (canIssueLink) {
              setInvited(member);
              void passwordLink.mint(member.id);
            }
          }}
        />
      </Modal>
      {invited && (
        <PasswordLinkModal
          memberName={invited.name}
          link={passwordLink.state.link}
          pending={passwordLink.state.pending}
          error={passwordLink.state.error}
          onRetry={() => void passwordLink.mint(invited.id)}
          onClose={() => {
            // Drop the credential with the dialog, never merely hide it.
            passwordLink.clear();
            setInvited(null);
          }}
        />
      )}
    </>
  );
}
