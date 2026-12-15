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

func TestAnAppTokenNeedsTheAppsOwnSecret(t *testing.T) {
	graph, client := whatsapptest.New(t)
	graph.Apps["app1"] = "right"
	graph.AppNames["app1"] = "Front desk"
	ctx := context.Background()

	token, err := client.AppToken(ctx, whatsapp.SignupApp{ID: "app1", Secret: "right"})
	if err != nil {
		t.Fatal(err)
	}
	if name, err := client.AppName(ctx, "app1", token); err != nil || name != "Front desk" {
		t.Errorf("the app token read the name %q, %v; want the app's name", name, err)
	}
	for _, app := range []whatsapp.SignupApp{{ID: "app1", Secret: "wrong"}, {ID: "unknown", Secret: "right"}} {
		_, err := client.AppToken(ctx, app)
		if !errors.Is(err, whatsapp.ErrRejected) || whatsapp.IsRetryable(err) {
			t.Errorf("an app token for %+v got %v, want a refusal that a retry cannot fix", app, err)
		}
	}
	graph.Unavailable = true
	if _, err := client.AppToken(ctx, whatsapp.SignupApp{ID: "app1", Secret: "right"}); !whatsapp.IsRetryable(err) {
		t.Errorf("Meta down got %v, want a retryable failure", err)
	}
}

func TestAppMessageFieldsJudgesEachFieldOnItsOwn(t *testing.T) {
	graph, client := whatsapptest.New(t)
	app := whatsapp.SignupApp{ID: "app1", Secret: "the-apps-secret"}
	graph.Apps[app.ID] = app.Secret
	ctx := context.Background()

	for _, tc := range []struct {
		fields []string
		want   whatsapp.AppMessageFields
	}{
		{fields: nil, want: whatsapp.AppMessageFields{}},
		{fields: []string{"smb_message_echoes"}, want: whatsapp.AppMessageFields{Echoes: true}},
		{fields: []string{"messages"}, want: whatsapp.AppMessageFields{Messages: true}},
		{fields: []string{"messages", "smb_message_echoes"}, want: whatsapp.AppMessageFields{Messages: true, Echoes: true}},
	} {
		delete(graph.AppFields, app.ID)
		if tc.fields != nil {
			graph.AppFields[app.ID] = tc.fields
		}
		if got, err := client.AppMessageFields(ctx, app); err != nil || got != tc.want {
			t.Errorf("fields %v: AppMessageFields = %+v, %v; want %+v", tc.fields, got, err, tc.want)
		}
	}
}

// Meta keeps a paused subscription in the list with active false, and sends
// it nothing, so it counts as no subscription.
func TestAnInactiveAppSubscriptionCountsAsNone(t *testing.T) {
	graph, client := whatsapptest.New(t)
	app := whatsapp.SignupApp{ID: "app1", Secret: "the-apps-secret"}
	graph.Apps[app.ID] = app.Secret
	graph.AppFields[app.ID] = []string{"messages", "smb_message_echoes"}
	graph.AppCallbacks[app.ID] = "https://crm.example/v1/channel-events/whatsapp"
	graph.AppInactive[app.ID] = true
	ctx := context.Background()

	if got, err := client.AppMessageFields(ctx, app); err != nil || got != (whatsapp.AppMessageFields{}) {
		t.Errorf("an inactive subscription's fields read %+v, %v; want none", got, err)
	}
	if callback, err := client.AppCallback(ctx, app); err != nil || callback != "" {
		t.Errorf("an inactive subscription's callback read %q, %v; want none", callback, err)
	}
	graph.AppInactive[app.ID] = false
	if callback, err := client.AppCallback(ctx, app); err != nil || callback == "" {
		t.Errorf("the active subscription's callback read %q, %v; want its address", callback, err)
	}
}
