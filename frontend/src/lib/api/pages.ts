import {
	ApiError,
	apiClient,
	extractApiErrorMessage,
	type PageDetail,
	type PageSummary,
	type SyncBlockRequestItem,
} from './client';

export async function listPages(signal?: AbortSignal): Promise<PageSummary[]> {
	const { data, error, response } = await apiClient.GET('/api/pages', {
		signal,
	});
	if (!response.ok || !data) {
		throw new ApiError(
			response.status,
			extractApiErrorMessage(
				error,
				`ページ一覧の取得に失敗しました (HTTP ${response.status})`,
			),
		);
	}
	return data.pages;
}

export async function createPage(): Promise<PageDetail> {
	const { data, error, response } = await apiClient.POST('/api/pages');
	if (!response.ok || !data) {
		throw new ApiError(
			response.status,
			extractApiErrorMessage(
				error,
				`ページの作成に失敗しました (HTTP ${response.status})`,
			),
		);
	}
	return data;
}

export async function getPage(
	pageId: string,
	signal?: AbortSignal,
): Promise<PageDetail> {
	const { data, error, response } = await apiClient.GET('/api/pages/{pageId}', {
		params: {
			path: { pageId },
		},
		signal,
	});
	if (!response.ok || !data) {
		throw new ApiError(
			response.status,
			extractApiErrorMessage(
				error,
				`ページの取得に失敗しました (HTTP ${response.status})`,
			),
		);
	}
	return data;
}

export async function syncPageBlocks(
	pageId: string,
	blocks: SyncBlockRequestItem[],
	signal?: AbortSignal,
): Promise<PageDetail> {
	const { data, error, response } = await apiClient.PUT(
		'/api/pages/{pageId}/blocks',
		{
			params: {
				path: { pageId },
			},
			body: {
				blocks,
			},
			signal,
		},
	);
	if (!response.ok || !data) {
		throw new ApiError(
			response.status,
			extractApiErrorMessage(
				error,
				`メモの保存に失敗しました (HTTP ${response.status})`,
			),
		);
	}
	return data;
}
