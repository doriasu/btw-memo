import {
	createContext,
	type ReactNode,
	useCallback,
	useContext,
	useMemo,
	useState,
} from 'react';
import type { SaveStatus } from '#/lib/autosave';

export interface EditorHeaderState {
	pageId: string | null;
	title: string;
	saveStatus: SaveStatus | null;
	errorMessage: string | null;
	onRetry: (() => void) | null;
}

const DEFAULT_HEADER_STATE: EditorHeaderState = {
	pageId: null,
	title: 'btw-memo',
	saveStatus: null,
	errorMessage: null,
	onRetry: null,
};

interface EditorHeaderContextValue {
	header: EditorHeaderState;
	setHeader: (next: EditorHeaderState) => void;
	resetHeader: () => void;
}

const EditorHeaderContext = createContext<EditorHeaderContextValue | null>(
	null,
);

export function EditorHeaderProvider({ children }: { children: ReactNode }) {
	const [header, setHeaderState] =
		useState<EditorHeaderState>(DEFAULT_HEADER_STATE);

	const setHeader = useCallback((next: EditorHeaderState) => {
		setHeaderState(next);
	}, []);

	const resetHeader = useCallback(() => {
		setHeaderState(DEFAULT_HEADER_STATE);
	}, []);

	const value = useMemo(
		() => ({ header, setHeader, resetHeader }),
		[header, setHeader, resetHeader],
	);

	return (
		<EditorHeaderContext.Provider value={value}>
			{children}
		</EditorHeaderContext.Provider>
	);
}

export function useEditorHeader(): EditorHeaderContextValue {
	const ctx = useContext(EditorHeaderContext);
	if (!ctx) {
		throw new Error('useEditorHeader must be used inside EditorHeaderProvider');
	}
	return ctx;
}
