import createClient from 'openapi-fetch';
import type { components, paths } from './schema.gen';

export const apiClient = createClient<paths>({
	baseUrl: '',
});

export type HealthResponse = components['schemas']['HealthResponse'];
export type ErrorResponse = components['schemas']['ErrorResponse'];
export type PageSummary = components['schemas']['PageSummary'];
export type ListPagesResponse = components['schemas']['ListPagesResponse'];
export type Block = components['schemas']['Block'];
export type BtwLink = components['schemas']['BtwLink'];
export type PageAncestor = components['schemas']['PageAncestor'];
export type PageDetail = components['schemas']['PageDetail'];
export type CreateBtwRequest = components['schemas']['CreateBtwRequest'];
export type CreateBtwResponse = components['schemas']['CreateBtwResponse'];
export type SyncBlockRequestItem =
	components['schemas']['SyncBlockRequestItem'];
export type SyncBlocksRequest = components['schemas']['SyncBlocksRequest'];

export class ApiError extends Error {
	readonly status: number;

	constructor(status: number, message: string) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
	}

	get isNotFound(): boolean {
		return this.status === 404;
	}
}

export function extractApiErrorMessage(
	error: unknown,
	fallback: string,
): string {
	if (
		typeof error === 'object' &&
		error !== null &&
		'error' in error &&
		typeof (error as { error: unknown }).error === 'string' &&
		(error as { error: string }).error.length > 0
	) {
		return (error as { error: string }).error;
	}
	return fallback;
}
