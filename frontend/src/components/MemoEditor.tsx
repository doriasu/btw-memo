import { useEffect, useRef } from 'react';

/**
 * Shared typography/metric classes applied identically to the textarea and its
 * mirror/backdrop layer (AGENTS.md §5).
 * Uses `text-base` (16px) to prevent iOS Safari auto-zoom on focus.
 */
export const EDITOR_TYPOGRAPHY_CLASSES =
	'w-full font-sans text-base leading-7 tracking-normal whitespace-pre-wrap break-words';

interface MemoEditorProps {
	value: string;
	onChange: (nextValue: string) => void;
	onCompositionStart: () => void;
	onCompositionEnd: (currentValue: string) => void;
	autoFocus?: boolean;
}

export function MemoEditor({
	value,
	onChange,
	onCompositionStart,
	onCompositionEnd,
	autoFocus = false,
}: MemoEditorProps) {
	const textareaRef = useRef<HTMLTextAreaElement | null>(null);

	useEffect(() => {
		if (autoFocus) {
			textareaRef.current?.focus();
		}
	}, [autoFocus]);

	return (
		<div className="h-full flex-1 overflow-y-auto bg-white">
			<div className="mx-auto min-h-full w-full max-w-3xl min-w-0 px-4 py-6 pb-[max(4rem,env(safe-area-inset-bottom))] sm:px-8 sm:py-10">
				{/* Declarative CSS Grid mirror auto-grow: same cell serves as Phase 3/4 backdrop foundation */}
				<div className="grid min-h-[60dvh]">
					<div
						aria-hidden="true"
						className={`${EDITOR_TYPOGRAPHY_CLASSES} pointer-events-none invisible col-start-1 row-start-1`}
					>
						{`${value}\n`}
					</div>
					<textarea
						ref={textareaRef}
						value={value}
						onChange={(e) => onChange(e.target.value)}
						onCompositionStart={onCompositionStart}
						onCompositionEnd={(e) => onCompositionEnd(e.currentTarget.value)}
						placeholder="1行目がそのままタイトルになります…"
						aria-label="メモ本文"
						data-testid="memo-editor"
						spellCheck={false}
						className={`${EDITOR_TYPOGRAPHY_CLASSES} col-start-1 row-start-1 block h-full resize-none overflow-hidden bg-transparent text-neutral-900 placeholder:text-neutral-400 focus:outline-none`}
					/>
				</div>
			</div>
		</div>
	);
}
