import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useEditorHeader } from '#/components/EditorHeaderContext';
import { useCreateAndOpenPage } from '#/hooks/useCreateAndOpenPage';
import { usePagesQuery } from '#/lib/query/pages';

export const Route = createFileRoute('/')({ component: HomeIndex });

function HomeIndex() {
	const navigate = useNavigate();
	const { resetHeader } = useEditorHeader();
	const pagesQuery = usePagesQuery();
	const {
		createAndOpen,
		isCreating,
		isError: isCreateError,
	} = useCreateAndOpenPage();

	useEffect(() => {
		resetHeader();
	}, [resetHeader]);

	const latestPageId = pagesQuery.data?.[0]?.id;

	useEffect(() => {
		if (!latestPageId) {
			return;
		}
		void navigate({
			to: '/pages/$pageId',
			params: { pageId: latestPageId },
			replace: true,
		});
	}, [latestPageId, navigate]);

	switch (pagesQuery.status) {
		case 'pending':
			return (
				<div
					className="flex flex-1 items-center justify-center p-6 text-sm text-neutral-500"
					data-testid="home-loading"
				>
					読み込み中…
				</div>
			);
		case 'error':
			return (
				<div className="flex flex-1 flex-col items-center justify-center gap-4 p-6 text-center">
					<p className="text-sm text-red-700" data-testid="home-error">
						ページ一覧の読み込みに失敗しました
					</p>
					<button
						type="button"
						onClick={() => void pagesQuery.refetch()}
						className="inline-flex min-h-11 items-center rounded-md border border-neutral-300 px-4 py-2 text-sm font-medium text-neutral-700 transition hover:bg-neutral-50"
					>
						再読み込み
					</button>
				</div>
			);
		case 'success':
			if (latestPageId) {
				return (
					<div
						className="flex flex-1 items-center justify-center p-6 text-sm text-neutral-500"
						data-testid="home-loading"
					>
						読み込み中…
					</div>
				);
			}
			return (
				<div
					className="flex flex-1 flex-col items-center justify-center gap-4 p-6 text-center"
					data-testid="empty-state"
				>
					<div className="max-w-sm space-y-2">
						<h1 className="text-lg font-semibold text-neutral-900">
							まだメモがありません
						</h1>
						<p className="text-sm leading-relaxed text-neutral-500">
							タイトル入力なしでそのまま書き始められます。先頭の 1
							行目が自動でページタイトルになります。
						</p>
					</div>
					<button
						type="button"
						onClick={createAndOpen}
						disabled={isCreating}
						data-testid="empty-create-page-button"
						className="inline-flex min-h-11 items-center gap-1.5 rounded-md bg-neutral-900 px-5 py-2.5 text-sm font-medium text-white transition hover:bg-neutral-800 disabled:opacity-50"
					>
						<span aria-hidden="true">＋</span>
						<span>{isCreating ? '作成中…' : '新しいメモを作成'}</span>
					</button>
					{isCreateError && (
						<p className="text-xs text-red-700">
							メモの作成に失敗しました。もう一度お試しください。
						</p>
					)}
				</div>
			);
	}
}
