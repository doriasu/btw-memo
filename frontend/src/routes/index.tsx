import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/")({ component: Home });

function Home() {
  return (
    <main className="mx-auto flex min-h-screen max-w-2xl flex-col justify-center px-6">
      <h1 className="text-2xl font-semibold tracking-tight">btw-memo</h1>
      <p className="mt-2 text-sm text-neutral-600">
        TanStack Start + TypeScript + Tailwind CSS + Biome
      </p>
    </main>
  );
}
