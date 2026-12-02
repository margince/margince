// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package whatsapp_test

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
)

func TestPhoneNumbersFollowsEveryPage(t *testing.T) {
	graph, client := whatsapptest.New(t)
	graph.Tokens["tok"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}}
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5"} {
		graph.Numbers["w1"] = append(graph.Numbers["w1"], whatsapp.PhoneNumber{ID: id, DisplayPhoneNumber: "+1 " + id})
	}

	numbers, err := client.PhoneNumbers(context.Background(), "tok", "w1")
	if err != nil {
		t.Fatal(err)
	}
	if len(numbers) != 5 || numbers[4].ID != "p5" {
		t.Errorf("listed %v, want all five numbers over three pages", numbers)
	}
}

func TestSetupCallsClassifyMetasRefusals(t *testing.T) {
	graph, client := whatsapptest.New(t)
	graph.Tokens["expired"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true}
	graph.Tokens["narrow"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, NoManagement: true}
	graph.Tokens["other"] = whatsapptest.Token{App: "app1", Accounts: []string{"w2"}}
	ctx := context.Background()

	if _, err := client.PhoneNumbers(ctx, "expired", "w1"); !errors.Is(err, whatsapp.ErrAuth) {
		t.Errorf("an expired token got %v, want ErrAuth", err)
	}
	if _, err := client.PhoneNumbers(ctx, "narrow", "w1"); !errors.Is(err, whatsapp.ErrPermission) {
		t.Errorf("a token without the management permission got %v, want ErrPermission", err)
	}
	var graphErr *whatsapp.GraphError
	if _, err := client.SubscribedApps(ctx, "other", "w1"); !errors.As(err, &graphErr) || graphErr.Code != 100 {
		t.Errorf("a token of another business got %v, want Graph code 100", err)
	}
}

func TestSubscribeAppIsListedAfterwards(t *testing.T) {
	graph, client := whatsapptest.New(t)
	graph.Tokens["tok"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}}
	ctx := context.Background()

	app, err := client.TokenApp(ctx, "tok")
	if err != nil || app != "app1" {
		t.Fatalf("TokenApp = %q, %v; want app1", app, err)
	}
	if err := client.SubscribeApp(ctx, "tok", "w1"); err != nil {
		t.Fatal(err)
	}
	apps, err := client.SubscribedApps(ctx, "tok", "w1")
	if err != nil || len(apps) != 1 || apps[0] != "app1" {
		t.Errorf("subscribed apps = %v, %v; want [app1]", apps, err)
	}
	graph.FailSubscribe = 1
	if err := client.SubscribeApp(ctx, "tok", "w1"); !whatsapp.IsRetryable(err) {
		t.Errorf("a 500 from Meta got %v, want a retryable error", err)
	}
}
