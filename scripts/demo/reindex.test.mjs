import assert from "node:assert/strict";
import { test } from "node:test";
import { finishReindex } from "./reindex.mjs";

const needed = { status: "idle", reindex_needed: true, entities_pending: 9 };
const running = { ...needed, status: "reembedding" };
const ready = { status: "idle", reindex_needed: false, entities_pending: 0 };

// The index that reads each of states in turn and stays at the last one.
function index(...states) {
	const calls = { started: 0, paused: 0 };
	return {
		calls,
		readStatus: async () => (states.length > 1 ? states.shift() : states[0]),
		start: async () => void calls.started++,
		pause: async () => void calls.paused++,
	};
}

test("a needed rebuild is started once and waited for", async () => {
	const rebuilt = index(needed, running, running, ready);
	await finishReindex(rebuilt);
	assert.deepEqual(rebuilt.calls, { started: 1, paused: 2 });
});

test("a rebuild already running is waited for, not started again", async () => {
	const rebuilt = index(running, running, ready);
	await finishReindex(rebuilt);
	assert.deepEqual(rebuilt.calls, { started: 0, paused: 1 });
});

test("a finished index needs nothing", async () => {
	const built = index(ready);
	await finishReindex(built);
	assert.deepEqual(built.calls, { started: 0, paused: 0 });
});

test("an index that never finishes fails the check", async () => {
	await assert.rejects(finishReindex({ ...index(needed), reads: 3 }), /9 records are left/);
});
