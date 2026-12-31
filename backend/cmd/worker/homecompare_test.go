// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var homeCompareRequired = []string{"--dsn", "postgres://app@db.invalid:1/demo", "--routing", "missing.yaml", "--reader", "rep@demo.test", "--reviewer", "admin@demo.test"}

func TestHomeCompareRefusesRecordsNobodyCalledMadeUp(t *testing.T) {
	t.Parallel()
	handled, err := runDebugSubcommand(t.Context(), append([]string{"homecompare"}, homeCompareRequired...), io.Discard)
	if !handled || !errors.Is(err, errNotMadeUp) {
		t.Fatalf("handled=%t err=%v, want the made-up records refusal before any connection", handled, err)
	}
}

func TestHomeCompareNeedsTheDatabaseRoutingAndBothMembers(t *testing.T) {
	t.Parallel()
	for i := 0; i < len(homeCompareRequired); i += 2 {
		args := append([]string{"--made-up-records"}, homeCompareRequired[:i]...)
		args = append(args, homeCompareRequired[i+2:]...)
		if _, err := parseHomeCompareFlags(args, time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)); err == nil || !strings.Contains(err.Error(), homeCompareRequired[i]) {
			t.Errorf("without %s: %v", homeCompareRequired[i], err)
		}
	}
}

func TestHomeCompareStartsWithSmallLimits(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	f, err := parseHomeCompareFlags(append([]string{"--made-up-records"}, homeCompareRequired...), now)
	if err != nil {
		t.Fatal(err)
	}
	if f.tier != "frontier" || f.role != "rep" || !f.at.Equal(now) || f.window != time.Hour || f.limit != 1 || f.minimum != 1 ||
		f.callMicros != 50_000 || f.budgetMicros != 200_000 {
		t.Fatalf("defaults %+v", f)
	}
	if _, err := parseHomeCompareFlags(append([]string{"--made-up-records", "--at", "tomorrow"}, homeCompareRequired...), now); err == nil {
		t.Fatal("accepted a time that is not RFC 3339")
	}
}

func TestHomeCompareNamesEachSettingThePlanWouldRefuse(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	refusals := map[string][]string{
		"--at":              {"--at", now.Add(time.Minute).Format(time.RFC3339)},
		"--role":            {"--role", "director"},
		"--window":          {"--window", "73h"},
		"--minimum":         {"--minimum", "2", "--limit", "1"},
		"--max-call-micros": {"--budget-micros", "10", "--max-call-micros", "20"},
		"--reviewer":        {"--reviewer", "REP@demo.test"},
	}
	for setting, values := range refusals {
		args := append(append([]string{"--made-up-records"}, homeCompareRequired...), values...)
		if _, err := parseHomeCompareFlags(args, now); err == nil || !strings.HasPrefix(err.Error(), setting) {
			t.Errorf("%v: %v, want a refusal that starts with %s", values, err, setting)
		}
	}
	for _, values := range [][]string{{"--window", "0s"}, {"--minimum", "0", "--limit", "0"}, {"--max-call-micros", "0"}} {
		if _, err := parseHomeCompareFlags(append(append([]string{"--made-up-records"}, homeCompareRequired...), values...), now); err == nil {
			t.Errorf("%v was accepted", values)
		}
	}
}

func TestHomeComparePlanCoversTheWindowFromTheChosenTime(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 6, 17, 4, 0, 0, 0, time.UTC)
	f, err := parseHomeCompareFlags(append([]string{"--made-up-records", "--at", at.Format(time.RFC3339), "--window", "30m", "--role", "manager"}, homeCompareRequired...), at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	members := map[string]ids.UUID{"rep@demo.test": ids.NewV7(), "admin@demo.test": ids.NewV7()}
	plan, err := homeComparePlan(f, func(email string) (ids.UUID, error) { return members[email], nil })
	if err != nil {
		t.Fatal(err)
	}
	if plan.Reader != members["rep@demo.test"] || plan.Reviewer != members["admin@demo.test"] || plan.Role != "manager" || plan.ID.IsZero() ||
		!plan.Start.Equal(at) || !plan.End.Equal(at.Add(30*time.Minute)) || plan.MaxCallMicros != 50_000 || plan.Directory != f.dir {
		t.Fatalf("plan %+v", plan)
	}
	missing := errors.New("no such member")
	if _, err := homeComparePlan(f, func(string) (ids.UUID, error) { return ids.Nil, missing }); !errors.Is(err, missing) {
		t.Fatalf("a missing member became a plan: %v", err)
	}
}
