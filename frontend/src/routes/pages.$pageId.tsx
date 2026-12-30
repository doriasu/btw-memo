import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useEditorHeader } from '#/components/EditorHeaderContext';
import { MemoEditor } from '#/components/MemoEditor';
import { useAutoSaveBlocks } from '#/hooks/useAutoSaveBlocks';
import { ApiError, type PageDetail } from '#/lib/api/client';
import { deriveTitleLine } from '#/lib/blocks';
import { useCreatePageMutation, usePageQuery } from '#/lib/query/pages';

export const Route = createFileRoute('/pages/$pageId')({
	component: PageDetailRoute,
});

function PageEditorView({ page }: { page: PageDetail }) {
	const { setHeader } = useEditorHeader();
	const {
		text,
		status,
		errorMessage,
		handleChange,
		handleCompositionStart,
		handleCompositionEnd,
		retry,
	} = useAutoSaveBlocks(page);

	const liveTitle = deriveTitleLine(text).trim() || '無題のメモ';
	const isBrandNewEmpty =
		page.blocks.length === 1 && page.blocks[0].text === '';

	useEffect(() => {
		setHeader({
			pageId: page.id,
			title: liveTitle,
			saveStatus: status,
			errorMessage,
			onRetry: retry,
		});
	}, [page.id, liveTitle, status, errorMessage, retry, setHeader]);

	return (
		<MemoEditor
			value={text}
			onChange={handleChange}
			onCompositionStart={handleCompositionStart}
			onCompositionEnd={handleCompositionEnd}
			autoFocus={isBrandNewEmpty}
		/>
	);
}

function PageDetailRoute() {
	const { pageId } = Route.useParams();
	const navigate = useNavigate();
	const { setHeader } = useEditorHeader();
	const pageQuery = usePageQuery(pageId);
	const createPageMutation = useCreatePageMutation();

	useEffect(() => {
		if (pageQuery.isPending) {
			setHeader({
				pageId,
				title: '読み込み中…',
				saveStatus: null,
				errorMessage: null,
				onRetry: null,
			});
		} else if (pageQuery.isError) {
			setHeader({
				pageId: null,
				title: 'btw-memo',
				saveStatus: null,
				errorMessage: null,
				onRetry: null,
			});
		}
	}, [pageId, pageQuery.isPending, pageQuery.isError, setHeader]);

	const handleCreatePage = () => {
		if (createPageMutation.isPending) {
			return;
		}
		createPageMutation.mutate(undefined, {
			onSuccess(detail) {
				void navigate({
					to: '/pages/$pageId',
					params: { pageId: detail.id },
				});
			},
		});
	};

	if (pageQuery.isPending) {
		return (
			<div
				className="flex flex-1 items-center justify-center p-6 text-sm text-neutral-500"
				data-testid="page-loading"
			>
				読み込み中…
			</div>
		);
	}

	if (pageQuery.isError) {
		const isNotFound =
			pageQuery.error instanceof ApiError && pageQuery.error.isNotFound;

		return (
			<div
				className="flex flex-1 flex-col items-center justify-center gap-4 p-6 text-center"
				data-testid={isNotFound ? 'page-not-found' : 'page-error'}
			>
				<div className="space-y-1.5">
					<h1 className="text-base font-semibold text-neutral-900">
						{isNotFound
							? 'メモが見つかりませんでした'
							: 'メモの読み込みに失敗しました'}
					</h1>
					<p className="text-sm text-neutral-500">
						{isNotFound
							? '指定された URL のページは存在しないか、アクセスできません。'
							: pageQuery.error.message}
					</p>
				</div>
				<div className="flex flex-wrap items-center justify-center gap-2">
					{!isNotFound && (
						<button
							type="button"
							onClick={() => void pageQuery.refetch()}
							className="inline-flex min-h-11 items-center rounded-md border border-neutral-300 px-4 py-2 text-sm font-medium text-neutral-700 transition hover:bg-neutral-50"
						>
							再読み込み
						</button>
					)}
					<button
						type="button"
						onClick={handleCreatePage}
						disabled={createPageMutation.isPending}
						className="inline-flex min-h-11 items-center rounded-md bg-neutral-900 px-4 py-2 text-sm font-medium text-white transition hover:bg-neutral-800 disabled:opacity-50"
					>
						新しいメモを作成
					</button>
					<button
						type="button"
						onClick={() => void navigate({ to: '/' })}
						className="inline-flex min-h-11 items-center rounded-md border border-neutral-300 px-4 py-2 text-sm font-medium text-neutral-700 transition hover:bg-neutral-50"
					>
						一覧へ戻る
					</button>
				</div>
			</div>
		);
	}

	return <PageEditorView key={pageQuery.data.id} page={pageQuery.data} />;
}
