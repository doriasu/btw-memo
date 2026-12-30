import type { Block, SyncBlockRequestItem } from '#/lib/api/client';

export type CommittedBlock = Pick<Block, 'id' | 'position' | 'text'>;

const MAX_LCS_CELLS = 250_000;
const TITLE_LINE_MAX_CHARS = 200;

export function normalizeLineEndings(text: string): string {
	return text.replace(/\r\n?/g, '\n');
}

export function splitTextToLines(text: string): string[] {
	return normalizeLineEndings(text).split('\n');
}

export function blocksToText(blocks: readonly Pick<Block, 'text'>[]): string {
	if (blocks.length === 0) {
		return '';
	}
	return blocks.map((block) => block.text).join('\n');
}

export function deriveTitleLine(text: string): string {
	const firstLine = normalizeLineEndings(text).split('\n', 1)[0] ?? '';
	return Array.from(firstLine).slice(0, TITLE_LINE_MAX_CHARS).join('');
}

interface MatchPair {
	prevIndex: number;
	nextIndex: number;
}

function findExactMatchesLCS(
	prevLines: readonly string[],
	nextLines: readonly string[],
): MatchPair[] {
	const m = prevLines.length;
	const n = nextLines.length;
	if (m === 0 || n === 0) {
		return [];
	}

	// Guard against quadratic memory/time on very large pastes.
	if (m * n > MAX_LCS_CELLS) {
		return findExactMatchesGreedy(prevLines, nextLines);
	}

	const width = n + 1;
	const dp = new Uint32Array((m + 1) * width);

	for (let i = m - 1; i >= 0; i -= 1) {
		const prevLine = prevLines[i];
		const rowOffset = i * width;
		const nextRowOffset = (i + 1) * width;
		for (let j = n - 1; j >= 0; j -= 1) {
			if (prevLine === nextLines[j]) {
				dp[rowOffset + j] = dp[nextRowOffset + j + 1] + 1;
			} else {
				const down = dp[nextRowOffset + j];
				const right = dp[rowOffset + j + 1];
				dp[rowOffset + j] = down >= right ? down : right;
			}
		}
	}

	const matches: MatchPair[] = [];
	let i = 0;
	let j = 0;
	while (i < m && j < n) {
		if (prevLines[i] === nextLines[j]) {
			matches.push({ prevIndex: i, nextIndex: j });
			i += 1;
			j += 1;
		} else if (dp[(i + 1) * width + j] >= dp[i * width + j + 1]) {
			i += 1;
		} else {
			j += 1;
		}
	}
	return matches;
}

function findExactMatchesGreedy(
	prevLines: readonly string[],
	nextLines: readonly string[],
): MatchPair[] {
	const indicesByText = new Map<string, number[]>();
	for (let i = 0; i < prevLines.length; i += 1) {
		const text = prevLines[i];
		const list = indicesByText.get(text);
		if (list) {
			list.push(i);
		} else {
			indicesByText.set(text, [i]);
		}
	}

	const cursors = new Map<string, number>();
	const matches: MatchPair[] = [];
	let lastPrevIndex = -1;

	for (let j = 0; j < nextLines.length; j += 1) {
		const text = nextLines[j];
		const list = indicesByText.get(text);
		if (!list) {
			continue;
		}
		let cursor = cursors.get(text) ?? 0;
		while (cursor < list.length && list[cursor] <= lastPrevIndex) {
			cursor += 1;
		}
		if (cursor < list.length) {
			const prevIndex = list[cursor];
			matches.push({ prevIndex, nextIndex: j });
			lastPrevIndex = prevIndex;
			cursors.set(text, cursor + 1);
		}
	}

	return matches;
}

/**
 * Reconciles edited plain text against committed server blocks (1 line = 1 block),
 * preserving existing server-issued block IDs as much as possible so future btw_links
 * anchored to parent_block_id survive ordinary edits, insertions, and splits.
 */
export function reconcileBlocks(
	committedBlocks: readonly CommittedBlock[],
	nextText: string,
): SyncBlockRequestItem[] {
	const nextLines = splitTextToLines(nextText);
	const prevCount = committedBlocks.length;
	const nextCount = nextLines.length;

	const assignedIDs = new Array<string | null>(nextCount).fill(null);

	// 1. Lock identical prefix lines.
	let prefix = 0;
	while (
		prefix < prevCount &&
		prefix < nextCount &&
		committedBlocks[prefix].text === nextLines[prefix]
	) {
		assignedIDs[prefix] = committedBlocks[prefix].id;
		prefix += 1;
	}

	// 2. Lock identical suffix lines (without overlapping prefix).
	let suffix = 0;
	while (
		suffix < prevCount - prefix &&
		suffix < nextCount - prefix &&
		committedBlocks[prevCount - 1 - suffix].text ===
			nextLines[nextCount - 1 - suffix]
	) {
		assignedIDs[nextCount - 1 - suffix] =
			committedBlocks[prevCount - 1 - suffix].id;
		suffix += 1;
	}

	// 3. Reconcile the changed middle slice via exact-line LCS + positional inheritance in gaps.
	const prevMidStart = prefix;
	const prevMidEnd = prevCount - suffix;
	const nextMidStart = prefix;
	const nextMidEnd = nextCount - suffix;

	if (prevMidStart < prevMidEnd && nextMidStart < nextMidEnd) {
		const prevMidTexts = committedBlocks
			.slice(prevMidStart, prevMidEnd)
			.map((b) => b.text);
		const nextMidTexts = nextLines.slice(nextMidStart, nextMidEnd);

		const anchors = findExactMatchesLCS(prevMidTexts, nextMidTexts);
		for (const anchor of anchors) {
			assignedIDs[nextMidStart + anchor.nextIndex] =
				committedBlocks[prevMidStart + anchor.prevIndex].id;
		}

		// Inherit IDs positionally across unmatched gaps (in-place edits, splits, merges).
		const boundaries: MatchPair[] = [
			{ prevIndex: -1, nextIndex: -1 },
			...anchors,
			{ prevIndex: prevMidTexts.length, nextIndex: nextMidTexts.length },
		];

		for (let b = 0; b < boundaries.length - 1; b += 1) {
			const prevGapStart = boundaries[b].prevIndex + 1;
			const prevGapCount = boundaries[b + 1].prevIndex - prevGapStart;
			const nextGapStart = boundaries[b].nextIndex + 1;
			const nextGapCount = boundaries[b + 1].nextIndex - nextGapStart;

			const pairCount = Math.min(prevGapCount, nextGapCount);
			for (let k = 0; k < pairCount; k += 1) {
				assignedIDs[nextMidStart + nextGapStart + k] =
					committedBlocks[prevMidStart + prevGapStart + k].id;
			}
		}
	}

	return nextLines.map((text, position) => ({
		id: assignedIDs[position],
		position,
		text,
	}));
}

export function hasBlockChanges(
	committedBlocks: readonly CommittedBlock[],
	nextBlocks: readonly SyncBlockRequestItem[],
): boolean {
	if (committedBlocks.length !== nextBlocks.length) {
		return true;
	}
	for (let i = 0; i < committedBlocks.length; i += 1) {
		const prev = committedBlocks[i];
		const next = nextBlocks[i];
		if (
			prev.id !== next.id ||
			prev.position !== (next.position ?? i) ||
			prev.text !== next.text
		) {
			return true;
		}
	}
	return false;
}
