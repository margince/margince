// Waits until the search index has nothing left to build, so that the banner
// asking for it is gone. readStatus answers the reindex status, start asks for
// a run, and pause waits between two reads.
export async function finishReindex({ readStatus, start, pause, reads = 360 }) {
	let status = await readStatus();
	if (status.reindex_needed && status.status === "idle") await start();
	for (let n = 0; n < reads; n++) {
		status = await readStatus();
		if (status.status === "idle" && !status.reindex_needed) return;
		await pause();
	}
	throw new Error(
		`The search index is not finished: ${status.entities_pending} records are left. See Settings for its progress.`,
	);
}
