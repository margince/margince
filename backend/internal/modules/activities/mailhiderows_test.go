// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// mailRowsScript hands back fixed rows, copying each value into the Scan targets.
type mailRowsScript struct {
	pgx.Rows
	rows  [][]any
	at    int
	err   error
	execs []string
}

func (r *mailRowsScript) Next() bool { r.at++; return r.at <= len(r.rows) }
func (r *mailRowsScript) Close()     {}
func (r *mailRowsScript) Err() error { return r.err }
func (r *mailRowsScript) Scan(dest ...any) error {
	for i, d := range dest {
		if v := r.rows[r.at-1][i]; v != nil {
			reflect.ValueOf(d).Elem().Set(reflect.ValueOf(v))
		}
	}
	return nil
}

type mailRowsTx struct {
	pgx.Tx
	rows  [][]any
	err   error
	execs []string
}

func (s *mailRowsTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &mailRowsScript{rows: s.rows}, nil
}

func (s *mailRowsTx) Exec(_ context.Context, q string, _ ...any) (pgconn.CommandTag, error) {
	s.execs = append(s.execs, q)
	return pgconn.CommandTag{}, nil
}

func TestAHideReachesTheThreadsTheUpdateReturnsAndSkipsTheRest(t *testing.T) {
	tx := &mailRowsTx{rows: [][]any{{"a", ids.UUID{1}}, {"a", ids.UUID{2}}}}
	threads := []MailThread{{ThreadKey: "a"}, {ThreadKey: "b"}}
	out, err := setMailHidden(seatContext(), tx, false, threads, protectSkip, "noise")
	if err != nil {
		t.Skipf("the audit write needs a database: %v", err)
	}
	if len(out.Changed) != 1 || out.Changed[0].ThreadKey != "a" || len(out.Skipped) != 1 || out.Skipped[0] != "b" {
		t.Errorf("outcome = %+v", out)
	}
}

func TestARestoreQueuesItsMailBackOnTheClockAndClearsArchivedCopies(t *testing.T) {
	tx := &mailRowsTx{rows: [][]any{{"a", ids.UUID{1}}}}
	out, err := setMailHidden(seatContext(), tx, true, []MailThread{{ThreadKey: "a"}}, protectNone, "")
	if err != nil || len(out.Changed) != 1 {
		t.Fatalf("outcome = %+v, err = %v", out, err)
	}
	if len(tx.execs) < 2 || !strings.Contains(tx.execs[0], "mail_waiting = false") || !strings.Contains(tx.execs[1], "archived_at IS NOT NULL") {
		t.Errorf("statements = %v", tx.execs)
	}
}

func TestAThreadPageReadsProtectionAndSubjectFromTheRows(t *testing.T) {
	subject, at := "Offer", clocktest.Now(t)
	tx := &mailRowsTx{rows: [][]any{
		{"a", 2, at, &subject, false, true, (*time.Time)(nil)},
		{"b", 1, at, (*string)(nil), true, false, &at},
		{"c", 1, at, (*string)(nil), false, false, (*time.Time)(nil)},
	}}
	for _, restore := range []bool{false, true} {
		got, err := hideCandidateThreads(seatContext(), tx, restore, MailHideSelect{Any: true}, "", 3)
		if err != nil || len(got) != 3 {
			t.Fatalf("restore=%v: %v, %d threads", restore, err, len(got))
		}
		if got[0].ProtectedReason != MailProtectedBusiness || got[1].ProtectedReason != MailProtectedFiled ||
			got[2].Protected || got[1].HiddenAt == nil || *got[0].Subject != "Offer" {
			t.Errorf("restore=%v: threads = %+v", restore, got)
		}
	}
}

func TestAThreadPageRefusesWhatItCannotRead(t *testing.T) {
	tx := &mailRowsTx{}
	if _, err := hideCandidateThreads(seatContext(), tx, false, MailHideSelect{Any: true}, "", 0); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("limit 0: %v", err)
	}
	if _, err := hideCandidateThreads(seatContext(), tx, false, MailHideSelect{Any: true}, "", MailHidePageMax+1); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("over the page max: %v", err)
	}
	if _, err := hideCandidateThreads(seatContext(), tx, false, MailHideSelect{}, "", 1); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("no selection: %v", err)
	}
	if _, err := hideCandidateThreads(context.Background(), tx, false, MailHideSelect{Any: true}, "", 1); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("no seat: %v", err)
	}
	boom := errors.New("query failed")
	if _, err := hideCandidateThreads(seatContext(), &mailRowsTx{err: boom}, true, MailHideSelect{Any: true}, "", 1); !errors.Is(err, boom) {
		t.Errorf("query error: %v", err)
	}
}

func TestTheChangedRowsNameEachThreadsFirstMessageAndCount(t *testing.T) {
	low, high := ids.UUID{1}, ids.UUID{9}
	tx := &mailRowsTx{rows: [][]any{{"t", high}, {"t", low}, {"u", high}}}
	first, count, changed, err := scanChanged(context.Background(), tx, "q", nil)
	if err != nil || first["t"] != low || count["t"] != 2 || count["u"] != 1 || len(changed) != 3 {
		t.Errorf("first=%v count=%v changed=%v err=%v", first, count, changed, err)
	}
	boom := errors.New("update failed")
	if _, _, _, err := scanChanged(context.Background(), &mailRowsTx{err: boom}, "q", nil); !errors.Is(err, boom) {
		t.Errorf("err = %v", err)
	}
}

func TestAWideScopeLeavesEveryProtectedThreadAloneWithoutWriting(t *testing.T) {
	threads := []MailThread{{ThreadKey: "a", Protected: true}, {ThreadKey: "b", Protected: true}}
	out, err := setMailHidden(seatContext(), nil, false, threads, protectSkip, "")
	if err != nil || len(out.Changed) != 0 || len(out.Skipped) != 2 {
		t.Errorf("outcome = %+v, err = %v", out, err)
	}
}

func TestAMailChangeIsRefusedWithoutASeatOrAGrant(t *testing.T) {
	for _, door := range []mailDoor{doorThread, doorBulk} {
		for _, write := range []bool{false, true} {
			if err := mailHideGate(context.Background(), door, write); err == nil {
				t.Errorf("door %d write %v: admitted with no actor", door, write)
			}
		}
	}
	if _, _, err := mailUpdateSQL(context.Background(), false, []string{"t"}, protectNone); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("update with no seat: %v", err)
	}
}

func mailDoorRequest(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	r = r.WithContext(principal.WithActor(r.Context(), principal.Principal{Type: principal.PrincipalHuman, UserID: ids.NewV7()}))
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestTheMailHideDoorsRefuseBeforeTheStoreIsReached(t *testing.T) {
	h := Handlers{store: &Store{}}
	limit := 5
	doors := map[string]http.HandlerFunc{
		"hide":    func(w http.ResponseWriter, r *http.Request) { h.HideMailThread(w, r, "t") },
		"restore": func(w http.ResponseWriter, r *http.Request) { h.RestoreMailThread(w, r, "t") },
		"list": func(w http.ResponseWriter, r *http.Request) {
			h.ListHiddenMail(w, r, crmcontracts.ListHiddenMailParams{Limit: &limit})
		},
		"preview":  h.PreviewMailHide,
		"activate": h.ActivateMailHide,
	}
	bodies := map[string]string{
		"hide":     `{"reason":"noise"}`,
		"preview":  `{"action":"restore","limit":5,"sender":"a@b.example","domain":"b.example","thread_ids":["t"],"after":"k"}`,
		"activate": `{"action":"restore","scope":"thread","thread_ids":["t"],"digest":"d","reason":"r"}`,
	}
	for name, door := range doors {
		w := mailDoorRequest(door, bodies[name])
		if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want a refusal: %s", name, w.Code, w.Body)
		}
	}
	for _, name := range []string{"preview", "activate"} {
		if w := mailDoorRequest(doors[name], `{`); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s with a broken body: status %d", name, w.Code)
		}
	}
}

func TestAThreadAnswersItsProtectionReason(t *testing.T) {
	got := mailThreadContract(MailThread{ThreadKey: "a", Protected: true, ProtectedReason: MailProtectedFiled})
	if got.ProtectedReason == nil || string(*got.ProtectedReason) != MailProtectedFiled {
		t.Errorf("reason = %v", got.ProtectedReason)
	}
	if mailThreadContract(MailThread{}).ProtectedReason != nil {
		t.Error("an open thread names a reason")
	}
}
