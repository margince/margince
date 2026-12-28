// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// A product's name and description in further languages. An offer line added
// in one of them takes its text from here, once, when it is added. A later edit
// never reaches a line already on an offer.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const (
	productTranslationTable = "product_translation"
	languageField           = "language"
	translationNameLimit    = values.TextLabelCharacters
	translationTextLimit    = values.TextDocumentCharacters
)

// checkLanguage refuses a code the language table does not hold.
func checkLanguage(ctx context.Context, tx pgx.Tx, language string) error {
	return storekit.CheckLanguage(ctx, tx, languageField, language)
}

// checkLanguageShape takes any code of the stored shape, so a translation
// stored before the registry check can still be named and deleted.
func checkLanguageShape(language string) error {
	if !languageShape.MatchString(language) {
		return languageRefusal()
	}
	return nil
}

func languageRefusal() error {
	return &values.ParseError{Field: languageField, Code: "invalid_language", Message: "language is an ISO 639-1 code, for example de"}
}

// ListProductTranslations answers a product's text in every further language.
func (s *Store) ListProductTranslations(ctx context.Context, id ids.ProductID) ([]offersapi.ProductTranslation, error) {
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return nil, err
	}
	var out []offersapi.ProductTranslation
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := readProduct(ctx, tx, id, storekit.IncludeArchived); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT language, name, description, version, updated_at
			FROM product_translation WHERE product_id = $1 ORDER BY language`, id)
		if err != nil {
			return fmt.Errorf("list product translations: %w", err)
		}
		out, err = pgx.CollectRows(rows, scanProductTranslation)
		return err
	})
	if out == nil {
		out = []offersapi.ProductTranslation{}
	}
	return out, err
}

func scanProductTranslation(row pgx.CollectableRow) (offersapi.ProductTranslation, error) {
	var t offersapi.ProductTranslation
	var updated time.Time
	err := row.Scan(&t.Language, &t.Name, &t.Description, &t.Version, &updated)
	t.UpdatedAt = updated
	return t, err
}

// PutProductTranslation sets a product's text in one language.
func (s *Store) PutProductTranslation(ctx context.Context, id ids.ProductID, language, name string, description *string) (offersapi.ProductTranslation, error) {
	if err := auth.Require(ctx, "product", principal.ActionUpdate); err != nil {
		return offersapi.ProductTranslation{}, err
	}
	name, description, err := cleanProductTranslation(name, description)
	if err != nil {
		return offersapi.ProductTranslation{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return offersapi.ProductTranslation{}, err
	}
	var out offersapi.ProductTranslation
	err = s.Tx(ctx, func(tx pgx.Tx) error {
		if err := lockProductForTranslation(ctx, tx, id); err != nil {
			return err
		}
		if err := checkLanguage(ctx, tx, language); err != nil {
			return err
		}
		before, err := readProductTranslation(ctx, tx, id, language)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return err
		}
		if before == nil || before.Name != name {
			if err := httperr.RequireWithin(dealNameColumn, name, translationNameLimit); err != nil {
				return err
			}
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO product_translation (product_id, language, name, description, captured_by)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (product_id, language) DO UPDATE
			   SET name = EXCLUDED.name, description = EXCLUDED.description
			RETURNING language, name, description, version, updated_at`,
			id, language, name, description, by)
		var updated time.Time
		if err := row.Scan(&out.Language, &out.Name, &out.Description, &out.Version, &updated); err != nil {
			return fmt.Errorf("store a product translation: %w", err)
		}
		out.UpdatedAt = updated
		return auditTranslation(ctx, tx, id, before, &out)
	})
	return out, err
}

// cleanProductTranslation trims the name, drops a blank description, and
// refuses a missing name or an over-long description.
func cleanProductTranslation(name string, description *string) (string, *string, error) {
	name = strings.TrimSpace(name)
	if description != nil && strings.TrimSpace(*description) == "" {
		description = nil
	}
	if !values.HasVisibleText(name) {
		return "", nil, &RequiredFieldError{Field: dealNameColumn}
	}
	if description != nil {
		if err := httperr.RequireWithin("description", *description, translationTextLimit); err != nil {
			return "", nil, err
		}
	}
	return name, description, nil
}

// DeleteProductTranslation removes a product's text in one language.
func (s *Store) DeleteProductTranslation(ctx context.Context, id ids.ProductID, language string) error {
	if err := auth.Require(ctx, "product", principal.ActionUpdate); err != nil {
		return err
	}
	if err := checkLanguageShape(language); err != nil {
		return err
	}
	return s.Tx(ctx, func(tx pgx.Tx) error {
		if err := lockProductForTranslation(ctx, tx, id); err != nil {
			return err
		}
		before, err := readProductTranslation(ctx, tx, id, language)
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM product_translation WHERE product_id = $1 AND language = $2`, id, language); err != nil {
			return fmt.Errorf("remove a product translation: %w", err)
		}
		return auditTranslation(ctx, tx, id, before, nil)
	})
}

// lockProductForTranslation serializes the translation writes of one live
// product, so the before-image each write audits is the row it replaces.
func lockProductForTranslation(ctx context.Context, tx pgx.Tx, id ids.ProductID) error {
	if _, err := storekit.LockRow(ctx, tx, "product", id.UUID, storekit.LiveOnly); err != nil {
		return err
	}
	_, err := readProduct(ctx, tx, id, storekit.LiveOnly)
	return err
}

func readProductTranslation(ctx context.Context, tx pgx.Tx, id ids.ProductID, language string) (*offersapi.ProductTranslation, error) {
	rows, err := tx.Query(ctx, `SELECT language, name, description, version, updated_at
		FROM product_translation WHERE product_id = $1 AND language = $2`, id, language)
	if err != nil {
		return nil, fmt.Errorf("read a product translation: %w", err)
	}
	found, err := pgx.CollectRows(rows, scanProductTranslation)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, apperrors.ErrNotFound
	}
	return &found[0], nil
}

// auditTranslation records the change on the product, as a product edit is:
// the translation is part of what the product says about itself.
func auditTranslation(ctx context.Context, tx pgx.Tx, id ids.ProductID, before, after *offersapi.ProductTranslation) error {
	image := func(t *offersapi.ProductTranslation) map[string]any {
		if t == nil {
			return nil
		}
		return map[string]any{"translation_" + t.Language: map[string]any{dealNameColumn: t.Name, descriptionColumn: t.Description}}
	}
	language := ""
	switch {
	case after != nil:
		language = after.Language
	case before != nil:
		language = before.Language
	}
	beforeImage, afterImage := image(before), image(after)
	if beforeImage == nil {
		beforeImage = map[string]any{"translation_" + language: nil}
	}
	if afterImage == nil {
		afterImage = map[string]any{"translation_" + language: nil}
	}
	if _, err := storekit.Audit(ctx, tx, "update", "product", id.UUID, beforeImage, afterImage); err != nil {
		return fmt.Errorf("audit a product translation: %w", err)
	}
	return nil
}

// ListProductTranslations implements GET /products/{id}/translations.
func (h Handlers) ListProductTranslations(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	list, err := h.store.ListProductTranslations(r.Context(), pathID[ids.ProductKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, offersapi.ProductTranslationListResponse{Data: list})
}

// PutProductTranslation implements PUT /products/{id}/translations/{language}.
func (h Handlers) PutProductTranslation(w http.ResponseWriter, r *http.Request, id commonapi.Id, language string) {
	var req offersapi.PutProductTranslationRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	saved, err := h.store.PutProductTranslation(r.Context(), pathID[ids.ProductKind](id), language, req.Name, req.Description)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, saved)
}

// DeleteProductTranslation implements DELETE /products/{id}/translations/{language}.
func (h Handlers) DeleteProductTranslation(w http.ResponseWriter, r *http.Request, id commonapi.Id, language string) {
	if err := h.store.DeleteProductTranslation(r.Context(), pathID[ids.ProductKind](id), language); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// productNamesInTx answers each product's name in language: its translation
// where it has one, else product.name. It is the one resolver an offer line,
// the offer drafter and the approval preview take a product's name through.
func productNamesInTx(ctx context.Context, tx pgx.Tx, language string, products []ids.UUID) (map[ids.UUID]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT p.id, coalesce(t.name, p.name)
		  FROM product p
		  LEFT JOIN product_translation t ON t.product_id = p.id AND t.language = $2
		 WHERE p.id = ANY($1)`, products, language)
	if err != nil {
		return nil, fmt.Errorf("read product names in a language: %w", err)
	}
	out := map[ids.UUID]string{}
	var id ids.UUID
	var name string
	_, err = pgx.ForEachRow(rows, []any{&id, &name}, func() error {
		out[id] = name
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan product names in a language: %w", err)
	}
	return out, nil
}

// ProductNamesIn is productNamesInTx for a caller outside a transaction.
func (s *Store) ProductNamesIn(ctx context.Context, language string, products []ids.UUID) (map[ids.UUID]string, error) {
	if err := auth.Require(ctx, "product", principal.ActionRead); err != nil {
		return nil, err
	}
	var out map[ids.UUID]string
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = productNamesInTx(ctx, tx, language, products)
		return err
	})
	return out, err
}
