import {
	ApiError,
	apiClient,
	extractApiErrorMessage,
	type PageDetail,
	type PageSummary,
	type SyncBlockRequestItem,
} from './client';

interface ApiCallResult<T> {
	data?: T;
	error?: unknown;
	response: Response;
}

function unwrapResponse<T>(
	{ data, error, response }: ApiCallResult<T>,
	fallbackPrefix: string,
): T {
	if (!response.ok || data === undefined) {
		throw new ApiError(
			response.status,
			extractApiErrorMessage(
				error,
				`${fallbackPrefix} (HTTP ${response.status})`,
			),
		);
	}
	return data;
}

export async function listPages(signal?: AbortSignal): Promise<PageSummary[]> {
	const result = await apiClient.GET('/api/pages', { signal });
	return unwrapResponse(result, 'ページ一覧の取得に失敗しました').pages;
}

export async function createPage(): Promise<PageDetail> {
	const result = await apiClient.POST('/api/pages');
	return unwrapResponse(result, 'ページの作成に失敗しました');
}

export async function getPage(
	pageId: string,
	signal?: AbortSignal,
): Promise<PageDetail> {
	const result = await apiClient.GET('/api/pages/{pageId}', {
		params: { path: { pageId } },
		signal,
	});
	return unwrapResponse(result, 'ページの取得に失敗しました');
}

export async function syncPageBlocks(
	pageId: string,
	blocks: SyncBlockRequestItem[],
	signal?: AbortSignal,
): Promise<PageDetail> {
	const result = await apiClient.PUT('/api/pages/{pageId}/blocks', {
		params: { path: { pageId } },
		body: { blocks },
		signal,
	});
	return unwrapResponse(result, 'メモの保存に失敗しました');
}
