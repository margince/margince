import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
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
  // Each opening starts with no field sentence from the last one.
  const [faultsOpen, setFaultsOpen] = useState(open);
  if (open !== faultsOpen) {
    setFaultsOpen(open);
    faults.show(new Map());
  }
  const [subjectKind, setSubjectKind] = useState<AssignmentSubjectKind>("user");
  const [subject, setSubject] = useState<RecordPickerCandidate | null>(null);
  const [roleId, setRoleId] = useState("");
  // One id per OPENING of the modal. It is what tells a save that landed late
  // apart from the draft the reader is writing now; see submit().
  const [draftId, setDraftId] = useState(() => crypto.randomUUID());
  // The id as it is RIGHT NOW, readable from a callback that closed over an
  // older render. State would give submit() the value it captured when the
  // click happened, which is the one question it must not ask.
  const draftIdRef = useRef(draftId);
  draftIdRef.current = draftId;
  const roles = useRecordRoles().data;
  const create = useCreateRecordAssignment(recordType, recordId);
  const update = useUpdateRecordAssignment(recordType, recordId);
  const write = existing ? update : create;
  // Pulled out because the effect below depends on THESE functions rather than
  // on the mutation objects, which are new objects every render: depending on
  // the objects would reset the form under the reader mid-edit.
  const resetCreate = create.reset;
  const resetUpdate = update.reset;

  // Re-seeded on every opening, not once at mount. The modal stays mounted for
  // the life of the panel, so an initializer would answer a question about
  // whichever row was being edited the first time the panel rendered.
  useEffect(() => {
    if (!open) {
      return;
    }
    setSubjectKind(existing?.subject_kind ?? "user");
    setSubject(
      existing
        ? { id: existing.subject_id, name: existing.subject_name }
        : null,
    );
    setRoleId(existing?.role_id ?? "");
    setDraftId(crypto.randomUUID());
    resetCreate();
    resetUpdate();
  }, [open, existing, resetCreate, resetUpdate]);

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

  async function submit() {
    const blank = blankRequired(locale, {
      subject: [t("assignments.who"), subject?.id ?? ""],
      role: [t("assignments.role"), roleId],
    });
    if (faults.show(blank) || !subject) {
      return;
    }
    const submitted = draftId;
    if (existing) {
      await update.mutateAsync({
        id: existing.id,
        body: {
          subject_kind: subjectKind,
          subject_id: subject.id,
          role_id: roleId,
        },
      });
    } else {
      await create.mutateAsync({
        subject_kind: subjectKind,
        subject_id: subject.id,
        role_id: roleId,
      });
    }
    // Only close the draft that actually landed. A save over a slow link can
    // return AFTER the reader dismissed this modal — the backdrop closes it
    // even mid-save — and opened it again on another row. An unconditional
    // close there would wipe the new draft on the strength of the old request
    // finishing. The id is minted per opening, so comparing it is exactly the
    // question "is this still the assignment I was writing".
    if (submitted === draftIdRef.current) {
      close();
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
        <Button onClick={() => void submit()} disabled={write.isPending}>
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
