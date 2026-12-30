import { useNavigate } from '@tanstack/react-router';
import { useCallback } from 'react';
import { useCreatePageMutation } from '#/lib/query/pages';

export function useCreateAndOpenPage() {
	const navigate = useNavigate();
	const mutation = useCreatePageMutation();

	const createAndOpen = useCallback(() => {
		if (mutation.isPending) {
			return;
		}
		mutation.mutate(undefined, {
			onSuccess(detail) {
				void navigate({
					to: '/pages/$pageId',
					params: { pageId: detail.id },
				});
			},
		});
	}, [mutation, navigate]);

	return {
		createAndOpen,
		isCreating: mutation.isPending,
		isError: mutation.isError,
	};
}
