import { useCallback, useEffect, useId, useMemo, useState } from "react";
import { api } from "../api/client";
import { Button, Field, Modal, SegmentedControl } from "../design-system/atoms";
import { DialogCancel } from "../design-system/dialogcancel";
import { ErrorLine } from "../design-system/errorline";
import { Heading } from "../design-system/heading";
import {
  RecordPicker,
  type RecordPickerCandidate,
} from "../design-system/recordpicker";
import { useFieldFaults } from "../design-system/savepage";
import { Select } from "../design-system/select";
import { useLocale, useT } from "../i18n";
import { blankRequired, throwProblem } from "../lib/problem";
import {
  type AssignmentRecordType,
  type AssignmentSubjectKind,
  assignableRoles,
  type RecordAssignment,
  useCreateRecordAssignment,
  useRecordRoles,
  useUpdateRecordAssignment,
} from "./recordassignments.queries";
import "../design-system/querystates.css";

const SUBJECT_KINDS: readonly AssignmentSubjectKind[] = ["user", "team"];

// Seeded at each opening, not at mount: the modal stays mounted between rows.
// `opening` names the row, so a refetch of it keeps what the reader picked.
function useAssignmentDraft(
  opening: string | null,
  existing: RecordAssignment | undefined,
  clearFaults: () => void,
) {
  const [subjectKind, setSubjectKind] = useState<AssignmentSubjectKind>("user");
  const [subject, setSubject] = useState<RecordPickerCandidate | null>(null);
  const [roleId, setRoleId] = useState("");
  const [seededFor, setSeededFor] = useState<string | null>(null);
  if (opening !== seededFor) {
    setSeededFor(opening);
    clearFaults();
    if (opening !== null) {
      setSubjectKind(existing?.subject_kind ?? "user");
      setSubject(
        existing
          ? { id: existing.subject_id, name: existing.subject_name }
          : null,
      );
      setRoleId(existing?.role_id ?? "");
    }
  }
  return {
    subjectKind,
    setSubjectKind,
    subject,
    setSubject,
    roleId,
    setRoleId,
  };
}

/**
 * Naming who is responsible for a record, or moving that responsibility.
 *
 * One modal for both verbs. Adding and reassigning ask the identical three
 * questions — colleague or team, which one, under which role — and the server
 * takes the same shape for each; two modals would be two places for that shape
 * to drift.
 *
 * The role list is filtered to what the server would actually accept for THIS
 * record type and THIS kind of assignee (`assignableRoles`), so a reader cannot
 * pick a combination whose only feedback is a refused save. Changing the
 * colleague/team choice can therefore invalidate a role already picked, which
 * is why the role clears with it rather than being carried into a list that no
 * longer offers it.
 */
export function RecordTeamAssign({
  open,
  onClose,
  recordType,
  recordId,
  existing,
}: Readonly<{
  open: boolean;
  onClose: () => void;
  recordType: AssignmentRecordType;
  recordId: string;
  // The assignment being moved, or undefined when naming a new one. Its
  // subject and role seed the form so a reader changing one of the two does
  // not have to restate the other.
  existing?: RecordAssignment;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const headingId = useId();
  const whoErrorId = useId();
  const [faults, faultsRoot] = useFieldFaults<HTMLDivElement>();
  const roles = useRecordRoles().data;
  const create = useCreateRecordAssignment(recordType, recordId);
  const update = useUpdateRecordAssignment(recordType, recordId);
  const write = existing ? update : create;
  const opening = open ? (existing?.id ?? "new") : null;
  const {
    subjectKind,
    setSubjectKind,
    subject,
    setSubject,
    roleId,
    setRoleId,
  } = useAssignmentDraft(opening, existing, () => faults.show(new Map()));
  // Pulled out because the effect below depends on THESE functions rather than
  // on the mutation objects, which are new objects every render.
  const resetCreate = create.reset;
  const resetUpdate = update.reset;
  // Also lets go of a save still in flight, so it cannot close this opening;
  // see submit().
  useEffect(() => {
    if (opening !== null) {
      resetCreate();
      resetUpdate();
    }
  }, [opening, resetCreate, resetUpdate]);
  const offered = useMemo(
    () => assignableRoles(roles, recordType, subjectKind),
    [roles, recordType, subjectKind],
  );
  const options = useMemo(
    () => offered.map((role) => ({ value: role.id, label: role.label })),
    [offered],
  );

  const searchTargets = useCallback(
    (q: string) => searchSubjects(subjectKind, q),
    [subjectKind],
  );

  function close() {
    onClose();
  }

  function pickKind(next: AssignmentSubjectKind) {
    setSubjectKind(next);
    setSubject(null);
    // A role applicable to a colleague need not be applicable to a team. Left
    // standing it would submit a combination the server refuses, so the reader
    // restates it against the list that now applies.
    setRoleId("");
  }

  function submit() {
    const blank = blankRequired(locale, {
      subject: [t("assignments.who"), subject?.id ?? ""],
      role: [t("assignments.role"), roleId],
    });
    if (faults.show(blank) || !subject) {
      return;
    }
    const body = {
      subject_kind: subjectKind,
      subject_id: subject.id,
      role_id: roleId,
    };
    // Only close the draft that actually landed. A save over a slow link can
    // return AFTER the reader dismissed this modal — the backdrop closes it
    // even mid-save — and opened it again on another row. An unconditional
    // close there would wipe the new draft on the strength of the old request
    // finishing. React Query calls these callbacks only while the mutation has
    // not been reset, and every opening resets it.
    const landed = { onSuccess: close };
    if (existing) {
      update.mutate({ id: existing.id, body }, landed);
    } else {
      create.mutate(body, landed);
    }
  }

  return (
    <Modal open={open} onClose={close} labelledBy={headingId} intent="form">
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {existing ? t("assignments.changeTitle") : t("assignments.addTitle")}
      </Heading>
      <div className="form-stack" ref={faultsRoot}>
        <SegmentedControl
          label={t("assignments.subjectKind")}
          options={SUBJECT_KINDS}
          value={subjectKind}
          onChange={pickKind}
          labels={{
            user: t("assignments.kindUser"),
            team: t("assignments.kindTeam"),
          }}
        />
        <div className="field">
          <span className="t-label">{t("assignments.who")}</span>
          <RecordPicker
            label={
              subjectKind === "team"
                ? t("assignments.findTeam")
                : t("assignments.findColleague")
            }
            searchTargets={searchTargets}
            noMatch={
              subjectKind === "user"
                ? t("assignments.noColleagueFound")
                : undefined
            }
            selected={subject}
            onPick={(next) => {
              setSubject(next);
              faults.edited("subject");
            }}
            disabled={write.isPending}
            required
            aria-invalid={faults.of("subject") ? true : undefined}
            aria-describedby={faults.of("subject") ? whoErrorId : undefined}
          />
          <ErrorLine id={whoErrorId}>{faults.of("subject")}</ErrorLine>
        </div>
        <Field label={t("assignments.role")} required error={faults.of("role")}>
          {(control) => (
            <Select
              {...control}
              options={options}
              value={roleId}
              onChange={(next) => {
                setRoleId(next);
                faults.edited("role");
              }}
              placeholder={t("assignments.rolePlaceholder")}
              disabled={write.isPending || options.length === 0}
            />
          )}
        </Field>
        <p className="t-caption">{t("assignments.noAccessNote")}</p>
        <ErrorLine error={write.error} />
      </div>
      <div className="actions">
        <DialogCancel
          variant="ghost"
          onClose={close}
          disabled={write.isPending}
        >
          {t("deals.cancel")}
        </DialogCancel>
        <Button onClick={submit} disabled={write.isPending}>
          {existing ? t("assignments.saveChange") : t("assignments.saveAdd")}
        </Button>
      </div>
    </Modal>
  );
}

// The contract's page cap (CAP-PAGE, default 50, max 200). Both rosters ask
// for a full page rather than the default: a workspace with sixty colleagues
// would otherwise hide everyone past the fiftieth from this picker — not
// slowly, but invisibly, with their exact name typed in.
const ROSTER_PAGE = 200;

/**
 * Colleagues and teams, as pickable candidates.
 *
 * Both rosters are searched on the server, which folds diacritics on both
 * sides. Narrowing one page here would leave somebody past the page boundary
 * unassignable however precisely their name was typed.
 */
async function searchSubjects(
  kind: AssignmentSubjectKind,
  q: string,
): Promise<RecordPickerCandidate[]> {
  const term = q.trim() || undefined;
  if (kind === "team") {
    const { data, error, response } = await api.GET("/teams", {
      params: { query: { q: term, limit: ROSTER_PAGE } },
    });
    if (error || !response.ok) {
      throwProblem(error);
    }
    return data.data.map((team) => ({ id: team.id, name: team.name }));
  }
  const { data, error, response } = await api.GET("/users", {
    params: {
      query: { q: term, limit: ROSTER_PAGE },
    },
  });
  if (error || !response.ok) {
    throwProblem(error);
  }
  return data.data
    .filter((user) => !user.is_agent && user.status === "active")
    .map((user) => ({ id: user.id, name: user.display_name }));
}
