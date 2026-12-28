// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	offersapi "github.com/margince/margince/backend/internal/contracts/offers"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListProducts implements GET /products.
func (h Handlers) ListProducts(w http.ResponseWriter, r *http.Request, params offersapi.ListProductsParams) {
	in := ListProductsInput{
		Cursor:          params.Cursor,
		Limit:           params.Limit,
		Query:           params.Q,
		Active:          params.Active,
		TaxCategory:     componentKindOf(params.TaxCategory),
		IncludeArchived: params.IncludeArchived != nil && *params.IncludeArchived,
		Sort:            params.Sort,
	}
	products, page, err := h.store.ListProducts(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, offersapi.ProductListResponse{Data: products, Page: page.PageInfo()})
}

// CreateProduct implements POST /products.
func (h Handlers) CreateProduct(w http.ResponseWriter, r *http.Request, _ offersapi.CreateProductParams) {
	var req offersapi.CreateProductRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	price, _ := httperr.PresentField(r, "unit_price_minor")
	in, err := productCreateInput(req, price != nil)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	product, err := h.store.CreateProduct(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/products/"+product.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, product)
}

// GetProduct implements GET /products/{id}.
func (h Handlers) GetProduct(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	product, err := h.store.GetProduct(r.Context(), pathID[ids.ProductKind](id), storekit.IncludeArchived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, product)
}

// UpdateProduct implements PATCH /products/{id}.
func (h Handlers) UpdateProduct(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ offersapi.UpdateProductParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var req offersapi.UpdateProductRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	in, err := productUpdateInput(req, httperr.ClearedFields(r), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	product, err := h.store.UpdateProduct(r.Context(), pathID[ids.ProductKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, product)
}

// ArchiveProduct preserves the request version through the native archive writer.
func (h Handlers) ArchiveProduct(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ offersapi.ArchiveProductParams) {
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	product, err := h.store.ArchiveProductAt(r.Context(), pathID[ids.ProductKind](id), ifVersion)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, product)
}

// billingClassificationOf turns the contract's generated enum types back into
// the plain pair the store validates.
//
// Generic over both because the generator gives EVERY schema its own named
// type for an enumerated field — CreateProductRequestBillingModel is a
// different type from UpdateProductRequestBillingModel and from
// ProductBillingModel, though all three hold the same four words. The store
// speaks in strings and ints so one shape rule serves products and offer lines
// alike, and this is the one place that conversion happens.
func billingClassificationOf[M ~string, I ~int](model *M, months *I) (*string, *int) {
	var outModel *string
	if model != nil {
		m := string(*model)
		outModel = &m
	}
	var outMonths *int
	if months != nil {
		v := int(*months)
		outMonths = &v
	}
	return outModel, outMonths
}

// ListDealProducts implements GET /deals/{id}/products.
func (h Handlers) ListDealProducts(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	products, err := h.store.ListDealProducts(r.Context(), pathID[ids.DealKind](id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, dealsapi.DealProductListResponse{Data: products, Tag: ProductSetTag(products)})
}

// ReplaceDealProducts implements PUT /deals/{id}/products.
func (h Handlers) ReplaceDealProducts(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req dealsapi.ReplaceDealProductsRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	products, err := h.store.ReplaceDealProducts(r.Context(), pathID[ids.DealKind](id), req.ExpectedTag, req.Products)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, dealsapi.DealProductListResponse{Data: products, Tag: ProductSetTag(products)})
}
