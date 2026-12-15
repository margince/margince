// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Check Meta app: the stored Meta app read back from Meta before the first
// business logs in through it. A wrong secret would otherwise show only after
// a real login, as a failed code exchange.

import (
	"context"
	"errors"
	"fmt"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// MetaAppCheckName names one line of the check, in the order it is shown.
type MetaAppCheckName string

// The lines of the check.
const (
	// MetaCheckPair is whether Meta grants an app token for the stored id and secret.
	MetaCheckPair MetaAppCheckName = "app_secret"
	// MetaCheckMessages is the webhook field every number receives through.
	MetaCheckMessages MetaAppCheckName = "webhook_messages"
	// MetaCheckEchoes is the webhook field that carries replies typed in the
	// WhatsApp Business app, which a Coexistence number needs.
	MetaCheckEchoes MetaAppCheckName = "webhook_smb_message_echoes"
	// MetaCheckSignup is the configuration id and the return address, which
	// Meta checks only when its login dialog opens.
	MetaCheckSignup MetaAppCheckName = "signup_configuration"
)

// MetaAppCheckResult is what one line found.
type MetaAppCheckResult string

// The results of a line.
const (
	MetaCheckPassed  MetaAppCheckResult = "passed"
	MetaCheckFailed  MetaAppCheckResult = "failed"
	MetaCheckWarning MetaAppCheckResult = "warning"
	// MetaCheckNotRun is a line Meta did not answer for, or one an earlier
	// failed line left without the app token it reads with.
	MetaCheckNotRun MetaAppCheckResult = "not_run"
	// MetaCheckAtSignup is a value no Graph read returns: Meta's login dialog
	// judges it when the first business logs in.
	MetaCheckAtSignup MetaAppCheckResult = "at_first_signup"
)

// MetaAppCheckLine is one line of the check.
type MetaAppCheckLine struct {
	Check  MetaAppCheckName
	Result MetaAppCheckResult
}

// MetaAppCheck is what Meta said about the stored app. AppName is empty when
// the pair failed or Meta was not reached.
type MetaAppCheck struct {
	AppName string
	Lines   []MetaAppCheckLine
}

// ErrNoMetaApp refuses a check when no Meta app is stored.
var ErrNoMetaApp = fmt.Errorf("set up the Meta app with its app id and app secret before checking it: %w", apperrors.ErrConflict)

// ErrNoMetaGraph is a process composed without a Graph client, which is the
// operator's to fix and nothing the caller sent.
var ErrNoMetaGraph = errors.New("this process has no Graph client to check the Meta app with: restart the api with the WhatsApp surface composed")

// WithMetaGraph returns the store checking the Meta app through client.
func (s *ConnectorAppStore) WithMetaGraph(client *whatsapp.Client) *ConnectorAppStore {
	next := *s
	next.metaGraph = client
	return &next
}

// CheckMetaApp reads the stored Meta app back from Meta: the pair, the app's
// name and its webhook fields. Meta not answering is a line that did not run,
// never a refusal, so a save followed by a check still reads as saved.
func (s *ConnectorAppStore) CheckMetaApp(ctx context.Context) (MetaAppCheck, error) {
	if err := auth.Require(ctx, captureSettingsObject, principal.ActionUpdate); err != nil {
		return MetaAppCheck{}, err
	}
	if s.metaGraph == nil {
		return MetaAppCheck{}, ErrNoMetaGraph
	}
	stored, ok, err := s.Credentials(ctx, AppProviderMeta)
	if err != nil {
		return MetaAppCheck{}, err
	}
	if !ok {
		return MetaAppCheck{}, ErrNoMetaApp
	}
	app := whatsapp.SignupApp{ID: stored.ClientID, Secret: stored.ClientSecretRef}
	check := MetaAppCheck{Lines: []MetaAppCheckLine{
		{Check: MetaCheckPair, Result: MetaCheckNotRun},
		{Check: MetaCheckMessages, Result: MetaCheckNotRun},
		{Check: MetaCheckEchoes, Result: MetaCheckNotRun},
		{Check: MetaCheckSignup, Result: MetaCheckAtSignup},
	}}
	token, err := s.metaGraph.AppToken(ctx, app)
	if err != nil {
		s.logMetaCheckStep(ctx, "app token", err)
		if !whatsapp.IsRetryable(err) {
			check.set(MetaCheckPair, MetaCheckFailed)
		}
		return check, nil
	}
	check.set(MetaCheckPair, MetaCheckPassed)
	if check.AppName, err = s.metaGraph.AppName(ctx, app.ID, token); err != nil {
		s.logMetaCheckStep(ctx, "app name", err)
	}
	fields, err := s.metaGraph.AppMessageFields(ctx, app)
	if err != nil {
		s.logMetaCheckStep(ctx, "webhook fields", err)
		return check, nil
	}
	check.set(MetaCheckMessages, fieldResult(fields.Messages, MetaCheckFailed))
	check.set(MetaCheckEchoes, fieldResult(fields.Echoes, MetaCheckWarning))
	return check, nil
}

func (c MetaAppCheck) set(name MetaAppCheckName, result MetaAppCheckResult) {
	for i := range c.Lines {
		if c.Lines[i].Check == name {
			c.Lines[i].Result = result
		}
	}
}

// fieldResult passes a field the webhook takes and gives missing otherwise.
func fieldResult(taken bool, missing MetaAppCheckResult) MetaAppCheckResult {
	if taken {
		return MetaCheckPassed
	}
	return missing
}

// logMetaCheckStep keeps Meta's verdict for the operator: the answer says only
// which line failed. A Graph error names its codes and never the secret.
func (s *ConnectorAppStore) logMetaCheckStep(ctx context.Context, step string, err error) {
	var metaMessage string
	if graph, isGraph := errors.AsType[*whatsapp.GraphError](err); isGraph {
		metaMessage = graph.Message
	}
	s.log.WarnContext(ctx, "meta app check: a step did not pass", "step", step, "err", err, "meta_message", metaMessage)
}
