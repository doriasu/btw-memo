import { useQueryClient } from '@tanstack/react-query';
import { useCallback, useEffect, useRef, useState } from 'react';
import type { PageDetail } from '#/lib/api/client';
import { syncPageBlocks } from '#/lib/api/pages';
import {
	type AutoSaveSnapshot,
	PageAutoSaver,
	type SaveStatus,
} from '#/lib/autosave';
import { blocksToText, type CommittedBlock } from '#/lib/blocks';
import {
	pageDetailToSummary,
	pageKeys,
	upsertPageSummaryInCache,
} from '#/lib/query/pages';

export interface UseAutoSaveBlocksResult {
	text: string;
	status: SaveStatus;
	errorMessage: string | null;
	handleChange: (nextText: string) => void;
	handleCompositionStart: () => void;
	handleCompositionEnd: (currentText: string) => void;
	retry: () => void;
	flush: () => Promise<void>;
}

/**
 * Manages live editor text and serialized debounced autosave for a single page.
 * Mount the owning component with `key={page.id}` so switching pages cleanly
 * flushes any pending edits for the previous page before mounting the next.
 */
export function useAutoSaveBlocks(page: PageDetail): UseAutoSaveBlocksResult {
	const queryClient = useQueryClient();
	const initialText = blocksToText(page.blocks);

	const [text, setText] = useState(initialText);
	const [snapshot, setSnapshot] = useState<AutoSaveSnapshot>({
		status: 'idle',
		errorMessage: null,
	});

	const committedBlocksRef = useRef<CommittedBlock[]>(
		page.blocks.map((b) => ({
			id: b.id,
			position: b.position,
			text: b.text,
		})),
	);
	const draftTextRef = useRef(initialText);
	const saverRef = useRef<PageAutoSaver | null>(null);

	useEffect(() => {
		const saver = new PageAutoSaver({
			pageId: page.id,
			initialBlocks: committedBlocksRef.current,
			onSave: (pageId, blocks) => syncPageBlocks(pageId, blocks),
			onSaved: (detail) => {
				committedBlocksRef.current = detail.blocks.map((b) => ({
					id: b.id,
					position: b.position,
					text: b.text,
				}));
				queryClient.setQueryData<PageDetail>(
					pageKeys.detail(detail.id),
					detail,
				);
				upsertPageSummaryInCache(queryClient, pageDetailToSummary(detail));
			},
			onStatusChange: (nextSnapshot) => {
				setSnapshot(nextSnapshot);
			},
		});

		saverRef.current = saver;
		if (draftTextRef.current !== blocksToText(committedBlocksRef.current)) {
			saver.updateText(draftTextRef.current);
		}

		return () => {
			if (saverRef.current === saver) {
				saverRef.current = null;
			}
			void saver.flushOnLeave();
		};
	}, [page.id, queryClient]);

	useEffect(() => {
		const handleBeforeUnload = (event: BeforeUnloadEvent) => {
			if (saverRef.current?.hasUnsavedWork()) {
				event.preventDefault();
				event.returnValue = '';
			}
		};

		window.addEventListener('beforeunload', handleBeforeUnload);
		return () => {
			window.removeEventListener('beforeunload', handleBeforeUnload);
		};
	}, []);

	const handleChange = useCallback((nextText: string) => {
		draftTextRef.current = nextText;
		setText(nextText);
		saverRef.current?.updateText(nextText);
	}, []);

	const handleCompositionStart = useCallback(() => {
		saverRef.current?.setComposing(true);
	}, []);

	const handleCompositionEnd = useCallback((currentText: string) => {
		draftTextRef.current = currentText;
		setText(currentText);
		saverRef.current?.updateText(currentText);
		saverRef.current?.setComposing(false);
	}, []);

	const retry = useCallback(() => {
		void saverRef.current?.retry();
	}, []);

	const flush = useCallback(() => {
		return saverRef.current?.saveNow() ?? Promise.resolve();
	}, []);

	return {
		text,
		status: snapshot.status,
		errorMessage: snapshot.errorMessage,
		handleChange,
		handleCompositionStart,
		handleCompositionEnd,
		retry,
		flush,
	};
}
