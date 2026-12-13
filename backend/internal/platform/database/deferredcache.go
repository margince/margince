// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package database

import (
	"reflect"
	"unsafe"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// pgx keeps the descriptions of the statements it prepared on a connection in
// two caches, one per query mode that uses them, and offers no accessor for
// either. A lane's savepoint may ride with its first statement only when that
// statement is already in the cache the connection's mode reads, because a
// batch prepares every statement it does not hold before it runs any, and a
// prepare that fails there would fail before the savepoint exists.
//
// The cache is pgx's own, so what it holds is exactly what pgx will not
// prepare again: an eviction, DeallocateAll, a failed prepare and a cached plan
// the server refused each drop the entry, and the statement is then not
// certain. Anything this file cannot establish answers false, and the savepoint
// goes first on its own exchange.
const (
	statementCacheField   = "statementCache"
	descriptionCacheField = "descriptionCache"
)

// cacheOf is the field of pgx.Conn that holds the cache the connection's
// default query mode reads, or "" for a mode with none.
func cacheOf(mode pgx.QueryExecMode) string {
	switch mode {
	case pgx.QueryExecModeCacheStatement:
		return statementCacheField
	case pgx.QueryExecModeCacheDescribe:
		return descriptionCacheField
	case pgx.QueryExecModeDescribeExec, pgx.QueryExecModeExec, pgx.QueryExecModeSimpleProtocol:
		return ""
	}
	return ""
}

// allCached is whether every statement is in the cache pgx will read when it
// sends them as one batch on conn.
func allCached(conn *pgx.Conn, sqls []string) bool {
	if len(sqls) == 0 {
		return false
	}
	name := cacheOf(conn.Config().DefaultQueryExecMode)
	if name == "" {
		return false
	}
	cache, ok := cacheValue(conn, name)
	if !ok {
		return false
	}
	get := cache.MethodByName("Get")
	if !get.IsValid() {
		return false
	}
	for _, sql := range sqls {
		out := get.Call([]reflect.Value{reflect.ValueOf(sql)})
		if len(out) != 1 {
			return false
		}
		description, isDescription := reflect.TypeAssert[*pgconn.StatementDescription](out[0])
		if !isDescription || description == nil {
			return false
		}
	}
	return true
}

// cacheValue is the cache stored in the named field of conn, as a value whose
// methods can be called. It is false when this pgx has no such field, which
// stops the savepoint from riding instead of guessing.
func cacheValue(conn *pgx.Conn, name string) (reflect.Value, bool) {
	field, ok := reflect.TypeFor[pgx.Conn]().FieldByName(name)
	if !ok || field.Type.Kind() != reflect.Interface {
		return reflect.Value{}, false
	}
	//nolint:gosec // G103: the field is pgx's own cache, read where pgx offers no accessor.
	slot := reflect.NewAt(field.Type, unsafe.Add(unsafe.Pointer(conn), field.Offset)).Elem()
	if slot.IsNil() {
		return reflect.Value{}, false
	}
	return slot.Elem(), true
}
