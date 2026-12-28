// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package knowledge

import (
	"slices"

	knowledgeapi "github.com/margince/margince/backend/internal/contracts/knowledge"
)

// ingestRunning is the status an attempt that has begun leaves on its document.
const ingestRunning = "running"

// ingestFailed is the status a terminally failed ingest leaves on its document.
const ingestFailed = "failed"

// ingestInFlight is a document whose ingest has not settled, over alias d.
const ingestInFlight = `d.ingest_status IN ('queued', 'running')`

// chunkScope picks the chunks, over alias k, that one coverage reading counts.
type chunkScope string

const (
	corpusChunks   chunkScope = "k.corpus_id = c.id"
	documentChunks chunkScope = "k.document_id = d.id"
)

// passageColumns selects live passage totals, vectored passages and the
// identities those vectors were computed under, over the chunks scope matches.
func passageColumns(scope chunkScope) string {
	live := `FROM knowledge_chunk k WHERE ` + string(scope) + ` AND k.archived_at IS NULL`
	return `(SELECT count(*) ` + live + `),
	(SELECT count(*) ` + live + ` AND k.embed_identity IS NOT NULL),
	(SELECT array_agg(DISTINCT k.embed_identity) ` + live + ` AND k.embed_identity IS NOT NULL)`
}

// passageCoverage is what a corpus or one document still owes before its
// passages are searchable. Both read their embed state through state.
type passageCoverage struct {
	total      int
	embedded   int
	identities []string
	inFlight   bool
	reindexing bool
}

// state reads the coverage under the binding named by identity. An empty
// identity is the unbound lane /me reports as no reindex surface.
func (c passageCoverage) state(identity string) knowledgeapi.KnowledgeEmbedState {
	if identity == "" {
		return knowledgeapi.KnowledgeEmbedStateNoEmbeddingModel
	}
	stale := slices.ContainsFunc(c.identities, func(stored string) bool { return stored != identity })
	if c.reindexing || c.inFlight || c.embedded < c.total || stale {
		return knowledgeapi.KnowledgeEmbedStateIndexing
	}
	return knowledgeapi.KnowledgeEmbedStateComplete
}
