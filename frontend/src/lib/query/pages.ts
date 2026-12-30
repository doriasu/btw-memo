import {
	type QueryClient,
	useMutation,
	useQuery,
	useQueryClient,
} from '@tanstack/react-query';
import type {
	PageDetail,
	PageSummary,
	SyncBlockRequestItem,
} from '#/lib/api/client';
import {
	createPage,
	getPage,
	listPages,
	syncPageBlocks,
} from '#/lib/api/pages';

export const pageKeys = {
	all: ['pages'] as const,
	lists: () => [...pageKeys.all, 'list'] as const,
	detail: (pageId: string) => [...pageKeys.all, 'detail', pageId] as const,
};

function comparePageSummaries(a: PageSummary, b: PageSummary): number {
	if (a.pinned !== b.pinned) {
		return a.pinned ? -1 : 1;
	}
	const updatedDiff = Date.parse(b.updated_at) - Date.parse(a.updated_at);
	if (updatedDiff !== 0) {
		return updatedDiff;
	}
	return b.id.localeCompare(a.id);
}

export function deriveTitleLineFromBlocks(
	blocks: readonly { text: string }[],
): string {
	const firstText = blocks[0]?.text ?? '';
	const firstLine = firstText.split(/\r\n?|\n/, 1)[0] ?? '';
	return Array.from(firstLine).slice(0, 200).join('');
}

export function pageDetailToSummary(detail: PageDetail): PageSummary {
	return {
		id: detail.id,
		pinned: detail.pinned,
		title_line: deriveTitleLineFromBlocks(detail.blocks),
		created_at: detail.created_at,
		updated_at: detail.updated_at,
	};
}

export function upsertPageSummaryInCache(
	queryClient: QueryClient,
	summary: PageSummary,
): void {
	queryClient.setQueryData<PageSummary[]>(pageKeys.lists(), (prev) => {
		if (!prev) {
			return [summary];
		}
		const next = prev.filter((item) => item.id !== summary.id);
		next.push(summary);
		next.sort(comparePageSummaries);
		return next;
	});
}

export function usePagesQuery() {
	return useQuery({
		queryKey: pageKeys.lists(),
		queryFn: ({ signal }) => listPages(signal),
	});
}

export function usePageQuery(pageId: string) {
	return useQuery({
		queryKey: pageKeys.detail(pageId),
		queryFn: ({ signal }) => getPage(pageId, signal),
		enabled: pageId.length > 0,
	});
}

export function useCreatePageMutation() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: () => createPage(),
		onSuccess(detail) {
			queryClient.setQueryData<PageDetail>(pageKeys.detail(detail.id), detail);
			upsertPageSummaryInCache(queryClient, pageDetailToSummary(detail));
		},
	});
}

export function useSyncPageBlocksMutation() {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: ({
			pageId,
			blocks,
		}: {
			pageId: string;
			blocks: SyncBlockRequestItem[];
		}) => syncPageBlocks(pageId, blocks),
		onSuccess(detail) {
			queryClient.setQueryData<PageDetail>(pageKeys.detail(detail.id), detail);
			upsertPageSummaryInCache(queryClient, pageDetailToSummary(detail));
		},
	});
}
