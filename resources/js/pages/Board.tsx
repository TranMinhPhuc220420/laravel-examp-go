import { Form, Head, Link, usePage } from '@inertiajs/react';
import type { Document } from '@/types/document';

type AuthUser = {
    id: number;
    name: string;
    email: string;
};

type BoardProps = {
    documents?: Document[];
};

const statusBadgeClasses = (status: string) => {
    if (status === 'failed') {
        return 'border-red-200 bg-red-50 text-red-700';
    }
    return 'border-[#1b1b18]/15 bg-[#fafaf9] text-[#706f6c]';
};

type SharedProps = {
    auth: {
        user: AuthUser | null;
    };
};

export default function Board({ documents = [] }: BoardProps) {
    const { auth } = usePage<SharedProps>().props;

    return (
        <>
            <Head title="Dashboard" />

            <div className="min-h-screen bg-[#fafaf9] text-[#1b1b18]">
                <header className="border-b border-[#1b1b18]/10 bg-white">
                    <div className="mx-auto flex max-w-5xl items-center justify-between px-6 py-4">
                        <h1 className="text-lg font-semibold tracking-tight">AI Job Board</h1>

                        <div className="flex items-center gap-4">
                            {auth.user && <span className="text-sm text-[#706f6c]">{auth.user.name}</span>}
                            <Form action="/logout" method="post">
                                {({ processing }) => (
                                    <button
                                        type="submit"
                                        disabled={processing}
                                        className="rounded-md border border-[#1b1b18]/15 px-3 py-1.5 text-sm font-medium transition hover:bg-[#fafaf9] disabled:opacity-50"
                                    >
                                        Log out
                                    </button>
                                )}
                            </Form>
                        </div>
                    </div>
                </header>

                <main className="mx-auto flex max-w-5xl flex-col gap-8 px-6 py-8">
                    <section className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs">
                        <h2 className="text-base font-semibold">Upload a document</h2>
                        <p className="mt-1 text-sm text-[#706f6c]">
                            Select a UTF-8 <code>.txt</code> or <code>.md</code> file (up to 6,000 characters).
                        </p>

                        <Form action="/documents" method="post" resetOnSuccess className="mt-4 flex flex-col gap-3">
                            {({ errors, processing }) => (
                                <>
                                    <div className="flex flex-wrap items-center gap-3">
                                        <input
                                            id="file"
                                            type="file"
                                            name="file"
                                            accept=".txt,.md"
                                            className="block text-sm text-[#706f6c] file:mr-3 file:rounded-md file:border file:border-[#1b1b18]/15 file:bg-[#fafaf9] file:px-3 file:py-1.5 file:text-sm file:font-medium file:text-[#1b1b18] hover:file:bg-[#f0f0ee]"
                                        />
                                        <button
                                            type="submit"
                                            disabled={processing}
                                            className="rounded-md bg-[#1b1b18] px-4 py-2 text-sm font-medium text-white transition hover:bg-[#1b1b18]/90 disabled:opacity-50"
                                        >
                                            {processing ? 'Uploading...' : 'Upload'}
                                        </button>
                                    </div>
                                    {errors.file && <p className="text-xs text-red-600">{errors.file}</p>}
                                </>
                            )}
                        </Form>
                    </section>

                    <section className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs">
                        <h2 className="text-base font-semibold">Documents</h2>

                        {documents.length === 0 ? (
                            <p className="mt-4 text-sm text-[#706f6c]">
                                No documents yet. Upload a text or Markdown file to get started.
                            </p>
                        ) : (
                            <ul className="mt-4 divide-y divide-[#1b1b18]/10">
                                {documents.map((doc) => (
                                    <li key={doc.id} className="flex items-center justify-between gap-4 py-3">
                                        <Link
                                            href={`/documents/${doc.id}`}
                                            className="truncate text-sm font-medium hover:underline"
                                        >
                                            {doc.title}
                                        </Link>
                                        <span
                                            className={`shrink-0 rounded-full border px-2.5 py-0.5 text-xs font-medium ${statusBadgeClasses(doc.status)}`}
                                        >
                                            {doc.status}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </section>
                </main>
            </div>
        </>
    );
}
