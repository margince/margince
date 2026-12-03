// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The areas of work a passport may act in, beside its scopes. A NULL column
// admits every area, those added later included; a list admits only its own.
// The code a consent writes, the grant it becomes and every passport the grant
// mints carry the same value, as they carry the scopes.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/workarea"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	auditFieldAreas = "work_areas"
	fieldAreas      = "areas"
)

// consentAllAreas is what the consent screen posts for a passport set to all areas.
const consentAllAreas = "all"

// ReachableAreas lists the areas the signed-in caller's role reaches, which a
// passport's areas are chosen from. Compose answers it from the tool registry.
type ReachableAreas func(ctx context.Context) []string

// WithReachableAreas binds the answer the passport page and the consent screen
// offer areas from. Nil offers none, so neither shows a choice.
func (h Handlers) WithReachableAreas(reach ReachableAreas) Handlers {
	h.reachableAreas = reach
	return h
}

func (h Handlers) reachable(ctx context.Context) []crmcontracts.WorkArea {
	out := []crmcontracts.WorkArea{}
	if h.reachableAreas == nil {
		return out
	}
	for _, area := range h.reachableAreas(ctx) {
		out = append(out, crmcontracts.WorkArea(area))
	}
	return out
}

// admitAreas refuses a choice no screen offers: an empty list, an area a user
// cannot choose, or one area named twice.
func admitAreas(areas principal.WorkAreas) error {
	if !areas.Limited {
		return nil
	}
	if len(areas.Chosen) == 0 {
		return &InvalidPassportFieldError{Field: fieldAreas, Code: "no_area_chosen", Message: "choose at least one area, or all areas"}
	}
	for i, area := range areas.Chosen {
		if !workarea.IsChoosable(area) {
			return &InvalidPassportFieldError{Field: fieldAreas, Code: "unknown_area", Message: fmt.Sprintf("%q is not an area a passport can be limited to", area)}
		}
		if slices.Contains(areas.Chosen[:i], area) {
			return &InvalidPassportFieldError{Field: fieldAreas, Code: "area_repeated", Message: fmt.Sprintf("%q is chosen twice", area)}
		}
	}
	return nil
}

// areasColumn is the stored form: NULL for all areas.
func areasColumn(areas principal.WorkAreas) []string {
	if !areas.Limited {
		return nil
	}
	return slices.Clone(areas.Chosen)
}

// areasFromColumn reads the stored form back.
func areasFromColumn(column []string) principal.WorkAreas {
	if column == nil {
		return principal.WorkAreas{}
	}
	return principal.WorkAreas{Limited: true, Chosen: column}
}

// areasFromWire reads a request's areas. A list beside all areas is refused
// rather than dropped, since the caller meant something by it.
func areasFromWire(wire crmcontracts.PassportAreas) (principal.WorkAreas, error) {
	switch wire.Mode {
	case crmcontracts.PassportAreasModeAll:
		if len(wire.Areas) > 0 {
			return principal.WorkAreas{}, &InvalidPassportFieldError{Field: fieldAreas, Code: "areas_with_all", Message: "all areas takes no list; send custom to choose areas"}
		}
		return principal.WorkAreas{}, nil
	case crmcontracts.PassportAreasModeCustom:
		chosen := make([]string, 0, len(wire.Areas))
		for _, area := range wire.Areas {
			chosen = append(chosen, string(area))
		}
		return principal.WorkAreas{Limited: true, Chosen: chosen}, nil
	default:
		return principal.WorkAreas{}, &InvalidPassportFieldError{Field: "mode", Code: "unknown_mode", Message: "say all or custom"}
	}
}

// admitReachable refuses an area the caller's role does not reach, which no
// screen offers them. It reads the list the screens show.
func (h Handlers) admitReachable(ctx context.Context, areas principal.WorkAreas) error {
	if !areas.Limited {
		return nil
	}
	var reachable []string
	if h.reachableAreas != nil {
		reachable = h.reachableAreas(ctx)
	}
	for _, area := range areas.Chosen {
		if !slices.Contains(reachable, area) {
			return &InvalidPassportFieldError{Field: fieldAreas, Code: "area_not_reachable", Message: fmt.Sprintf("your role reaches nothing in %q, so a passport cannot be limited to it", area)}
		}
	}
	return nil
}

// requestedAreas is a request's areas once both the wire and the caller's role
// admit them.
func (h Handlers) requestedAreas(ctx context.Context, wire crmcontracts.PassportAreas) (principal.WorkAreas, error) {
	areas, err := areasFromWire(wire)
	if err != nil {
		return areas, err
	}
	if err := admitAreas(areas); err != nil {
		return areas, err
	}
	return areas, h.admitReachable(ctx, areas)
}

func areasToWire(areas principal.WorkAreas) crmcontracts.PassportAreas {
	wire := crmcontracts.PassportAreas{Mode: crmcontracts.PassportAreasModeAll, Areas: []crmcontracts.WorkArea{}}
	if !areas.Limited {
		return wire
	}
	wire.Mode = crmcontracts.PassportAreasModeCustom
	for _, area := range areas.Chosen {
		wire.Areas = append(wire.Areas, crmcontracts.WorkArea(area))
	}
	return wire
}

// parseConsentedAreas reads the consent form's areas field. An absent field is
// all areas, the screen's default; any refusal is terminal, as a scope's is.
func parseConsentedAreas(raw string) (principal.WorkAreas, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 || (len(fields) == 1 && fields[0] == consentAllAreas) {
		return principal.WorkAreas{}, nil
	}
	areas := principal.WorkAreas{Limited: true, Chosen: fields}
	if err := admitAreas(areas); err != nil {
		return principal.WorkAreas{}, fmt.Errorf("%w: %w", err, apperrors.ErrInvalidArgument)
	}
	return areas, nil
}

// SetPassportAreas changes where one of the caller's own passports may act. A
// connection's passport carries the change to its grant, so the credential a
// renewal mints keeps it, even while the connection is between credentials.
// Another user's passport reads as absent. Whether the passport still works is
// the liveness rule's question, asked at every call, and not asked twice here.
func (s *Service) SetPassportAreas(ctx context.Context, id Identity, passportID ids.PassportID, areas principal.WorkAreas) error {
	// Asked of the caller as bound, before actorCtx restamps it as human.
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	if err := admitAreas(areas); err != nil {
		return err
	}
	ctx = actorCtx(ctx, id)
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		var grantID *ids.UUID
		err := tx.QueryRow(ctx, `SELECT oauth_grant_id FROM passport WHERE id = $1 AND on_behalf_of = $2`,
			passportID, id.UserID).Scan(&grantID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		column := areasColumn(areas)
		var before []string
		if grantID == nil {
			before, err = setOwnPassportAreasTx(ctx, tx, passportID, column)
		} else {
			before, err = setGrantAreasTx(ctx, tx, *grantID, column)
		}
		if err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "update", "passport", passportID.UUID,
			map[string]any{auditFieldAreas: before}, map[string]any{auditFieldAreas: column})
		return err
	})
}

// setOwnPassportAreasTx writes a passport a human minted and answers the areas
// it held. A chat app's passport also writes every live passport of its
// binding, since a renewal may have minted the one the app calls with. The
// binding's rows are locked in id order, so two changes to one binding cannot
// deadlock, and each other passport written gets its own audit row. The
// authorization lock comes first, as a renewal's does, so no passport is minted
// between the read of the binding and the write.
func setOwnPassportAreasTx(ctx context.Context, tx pgx.Tx, passportID ids.PassportID, column []string) ([]string, error) {
	if err := lockAuthorization(ctx, tx); err != nil {
		return nil, err
	}
	var issuer, subject *string
	var member ids.UserID
	if err := tx.QueryRow(ctx, `SELECT app_issuer, app_subject, on_behalf_of FROM passport WHERE id = $1`,
		passportID).Scan(&issuer, &subject, &member); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id, work_areas FROM passport
		WHERE id = $1 OR (app_issuer = $2 AND app_subject = $3 AND on_behalf_of = $4) ORDER BY id FOR UPDATE`,
		passportID, issuer, subject, member)
	if err != nil {
		return nil, err
	}
	held := map[ids.UUID][]string{}
	var locked []ids.UUID
	for rows.Next() {
		var id ids.UUID
		var areas []string
		if err := rows.Scan(&id, &areas); err != nil {
			rows.Close()
			return nil, err
		}
		held[id], locked = areas, append(locked, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	written, err := tx.Query(ctx, `UPDATE passport SET work_areas = $2
		 WHERE id = ANY($1) AND (id = $3 OR revoked_at IS NULL) RETURNING id`, locked, column, passportID)
	if err != nil {
		return nil, err
	}
	siblings, err := pgx.CollectRows(written, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range siblings {
		if id == passportID.UUID {
			continue
		}
		if _, err := storekit.Audit(ctx, tx, "update", "passport", id,
			map[string]any{auditFieldAreas: held[id]}, map[string]any{auditFieldAreas: column}); err != nil {
			return nil, err
		}
	}
	return held[passportID.UUID], nil
}

// setGrantAreasTx writes the grant and every live passport under it, so the
// next call and the next renewal read one value. The grant is locked first,
// the order revocation and renewal take.
func setGrantAreasTx(ctx context.Context, tx pgx.Tx, grantID ids.UUID, column []string) ([]string, error) {
	var before []string
	if err := tx.QueryRow(ctx, `SELECT work_areas FROM oauth_grant WHERE id = $1 FOR UPDATE`, grantID).Scan(&before); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE oauth_grant SET work_areas = $2 WHERE id = $1`, grantID, column); err != nil {
		return nil, err
	}
	_, err := tx.Exec(ctx,
		`UPDATE passport SET work_areas = $2 WHERE oauth_grant_id = $1 AND revoked_at IS NULL`, grantID, column)
	return before, err
}

// SetPassportAreas implements (PUT /passports/{id}/areas).
func (h Handlers) SetPassportAreas(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	identity, ok := identityFrom(r.Context())
	if !ok {
		httperr.Unauthorized(w, r, "a passport's areas are chosen by its signed-in human")
		return
	}
	var req crmcontracts.PassportAreas
	if !httperr.Decode(w, r, &req) {
		return
	}
	areas, err := h.requestedAreas(r.Context(), req)
	if err == nil {
		err = h.svc.SetPassportAreas(r.Context(), identity, ids.From[ids.PassportKind](ids.UUID(id)), areas)
	}
	if err != nil {
		writePassportRefusal(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, areasToWire(areas))
}

// writePassportRefusal answers a field the request got wrong as a 422 naming
// it, and anything else as itself.
func writePassportRefusal(w http.ResponseWriter, r *http.Request, err error) {
	if badField, ok := errors.AsType[*InvalidPassportFieldError](err); ok {
		httperr.Write(w, r, httperr.Validation(badField.Field, badField.Code, badField.Message))
		return
	}
	httperr.Write(w, r, err)
}
