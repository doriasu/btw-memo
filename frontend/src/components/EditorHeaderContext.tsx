import { createContext, type ReactNode, useContext, useState } from 'react';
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

	const setHeader = (next: EditorHeaderState) => {
		setHeaderState(next);
	};

	const resetHeader = () => {
		setHeaderState(DEFAULT_HEADER_STATE);
	};

	const value = { header, setHeader, resetHeader };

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
