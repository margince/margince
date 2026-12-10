// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var colleagueWords = struct {
	NamedOne, NamedMany, UnnamedOne, UnnamedMany, Several, TheirsNow, OpenTasks langcopy.Phrase
}{
	NamedOne:    langcopy.Phrase{En: "%s has 1 open task here", De: "%s hat hier 1 offene Aufgabe", Vi: "%s có 1 việc đang mở ở đây"},
	NamedMany:   langcopy.Phrase{En: "%s has %d open tasks here", De: "%s hat hier %d offene Aufgaben", Vi: "%s có %d việc đang mở ở đây"},
	UnnamedOne:  langcopy.Phrase{En: "A colleague has 1 open task here", De: "Ein Teammitglied hat hier 1 offene Aufgabe", Vi: "Một đồng nghiệp có 1 việc đang mở ở đây"},
	UnnamedMany: langcopy.Phrase{En: "A colleague has %d open tasks here", De: "Ein Teammitglied hat hier %d offene Aufgaben", Vi: "Một đồng nghiệp có %d việc đang mở ở đây"},
	Several:     langcopy.Phrase{En: "%d colleagues have %d open tasks here", De: "%d Teammitglieder haben hier %d offene Aufgaben", Vi: "%d đồng nghiệp có %d việc đang mở ở đây"},
	TheirsNow:   langcopy.Phrase{En: "Colleagues hold this open work.", De: "Diese offene Arbeit liegt bei Teammitgliedern.", Vi: "Các đồng nghiệp đang giữ việc đang mở này."},
	OpenTasks:   langcopy.Phrase{En: "Open the tasks", De: "Aufgaben öffnen", Vi: "Mở danh sách việc"},
}

// WhoseFor is how both record cards split a record's promises between the
// reader and their colleagues. The reader is the actor's user, which for an
// agent is the user it acts for.
func WhoseFor(ctx context.Context, recordOwner *openapi_types.UUID) owedwork.Whose {
	var whose owedwork.Whose
	if actor, ok := principal.Actor(ctx); ok {
		whose.Reader = actor.UserID
	}
	if recordOwner != nil {
		whose.RecordOwner = ids.UUID(*recordOwner)
	}
	return whose
}

// ColleagueWork turns a quiet card into one line about the open work that
// falls to colleagues. The line counts that work and opens the record's task
// list; it never headlines a colleague's task as if the reader owed it.
func ColleagueWork(
	ctx context.Context, tx pgx.Tx, said langcopy.Spoken, theirs owedwork.Colleagues,
	record crmcontracts.ContactMomentDestinationEntityType, recordID openapi_types.UUID,
	moment *crmcontracts.ContactMoment,
) error {
	if len(theirs.Work) == 0 {
		return nil
	}
	headline, err := colleagueHeadline(ctx, tx, said, theirs)
	if err != nil {
		return err
	}
	moment.Headline = headline
	moment.WhyNow = said.Say(colleagueWords.TheirsNow)
	moment.RecommendedAction = crmcontracts.ContactMomentAction{
		Kind:  crmcontracts.ContactMomentActionKindOpenRecord,
		Label: said.Say(colleagueWords.OpenTasks),
		State: crmcontracts.ContactMomentActionStateAvailable,
		Destination: &crmcontracts.ContactMomentDestination{
			Surface:    crmcontracts.ContactMomentDestinationSurfaceTaskList,
			EntityType: &record,
			EntityId:   &recordID,
		},
	}
	return nil
}

func colleagueHeadline(ctx context.Context, tx pgx.Tx, said langcopy.Spoken, theirs owedwork.Colleagues) (string, error) {
	if theirs.Holders > 1 {
		return fmt.Sprintf(said.Say(colleagueWords.Several), theirs.Holders, len(theirs.Work)), nil
	}
	name, err := liveMemberName(ctx, tx, theirs.Only)
	if err != nil {
		return "", err
	}
	switch {
	case name == "" && len(theirs.Work) == 1:
		return said.Say(colleagueWords.UnnamedOne), nil
	case name == "":
		return fmt.Sprintf(said.Say(colleagueWords.UnnamedMany), len(theirs.Work)), nil
	case len(theirs.Work) == 1:
		return fmt.Sprintf(said.Say(colleagueWords.NamedOne), name), nil
	default:
		return fmt.Sprintf(said.Say(colleagueWords.NamedMany), name, len(theirs.Work)), nil
	}
}

// liveMemberName names a colleague while they are a live member, the rule the
// task list's assignee names follow. A departed member is left unnamed.
func liveMemberName(ctx context.Context, tx pgx.Tx, member ids.UUID) (string, error) {
	var name string
	err := tx.QueryRow(ctx,
		`SELECT display_name FROM app_user u WHERE u.id = $1 AND `+identity.LiveMemberSQL("u"), member).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("name the colleague who holds open work: %w", err)
	}
	return name, nil
}
