import { diffArrays } from 'diff';
import type { Block, SyncBlockRequestItem } from '#/lib/api/client';

export type CommittedBlock = Pick<Block, 'id' | 'position' | 'text'>;

const TITLE_LINE_MAX_CHARS = 200;

export function normalizeLineEndings(text: string): string {
	return text.replace(/\r\n?/g, '\n');
}

export function splitTextToLines(text: string): string[] {
	return normalizeLineEndings(text).split('\n');
}

export function blocksToText(blocks: readonly Pick<Block, 'text'>[]): string {
	return blocks.map((block) => block.text).join('\n');
}

export function deriveTitleLine(text: string): string {
	const [firstLine = ''] = normalizeLineEndings(text).split('\n', 1);
	return Array.from(firstLine).slice(0, TITLE_LINE_MAX_CHARS).join('');
}

/**
 * Reconciles edited plain text against committed server blocks (1 line = 1 block),
 * preserving existing server-issued block IDs across edits, insertions, and splits.
 */
export function reconcileBlocks(
	committedBlocks: readonly CommittedBlock[],
	nextText: string,
): SyncBlockRequestItem[] {
	const nextLines = splitTextToLines(nextText);
	const changes = diffArrays(
		committedBlocks.map((block) => block.text),
		nextLines,
	);

	const remainingCommitted = [...committedBlocks];
	let pendingRemoved: CommittedBlock[] = [];
	const reconciled: Array<{ id: string | null; text: string }> = [];

	for (const change of changes) {
		if (change.removed) {
			pendingRemoved.push(...remainingCommitted.splice(0, change.value.length));
			continue;
		}

		if (change.added) {
			// Reuse IDs positionally from immediately preceding removed lines (in-place edits / splits / merges).
			for (const [index, text] of change.value.entries()) {
				reconciled.push({
					id: pendingRemoved[index]?.id ?? null,
					text,
				});
			}
			pendingRemoved = [];
			continue;
		}

		// Unchanged lines keep their original server-issued IDs.
		pendingRemoved = [];
		const unchangedBlocks = remainingCommitted.splice(0, change.value.length);
		for (const block of unchangedBlocks) {
			reconciled.push({ id: block.id, text: block.text });
		}
	}

	return reconciled.map(({ id, text }, position) => ({
		id,
		position,
		text,
	}));
}

export function hasBlockChanges(
	committedBlocks: readonly CommittedBlock[],
	nextBlocks: readonly SyncBlockRequestItem[],
): boolean {
	return (
		committedBlocks.length !== nextBlocks.length ||
		committedBlocks.some(
			(prev, index) =>
				prev.id !== nextBlocks[index].id ||
				prev.position !== (nextBlocks[index].position ?? index) ||
				prev.text !== nextBlocks[index].text,
		)
	);
}
