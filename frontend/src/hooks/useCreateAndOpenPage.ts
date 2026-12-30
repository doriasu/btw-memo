import { useNavigate } from '@tanstack/react-router';
import { useCreatePageMutation } from '#/lib/query/pages';

export function useCreateAndOpenPage() {
	const navigate = useNavigate();
	const mutation = useCreatePageMutation();

	const createAndOpen = () => {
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
	};

	return {
		createAndOpen,
		isCreating: mutation.isPending,
		isError: mutation.isError,
	};
}
