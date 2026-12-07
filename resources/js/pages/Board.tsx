import { Form, Head, Link, usePage } from '@inertiajs/react';
import ConnectionBadge from '@/components/ConnectionBadge';
import { useBoardFlip } from '@/hooks/useBoardFlip';
import { columnFor, columns } from '@/lib/board';
import type { Document } from '@/types/document';

type AuthUser = {
    id: number;
    name: string;
    email: string;
};

type BoardProps = {
    documents?: Document[];
    maxInputChars: number;
};

type SharedProps = {
    auth: {
        user: AuthUser | null;
    };
};

// A default of [] written in the signature would be a new array on every render,
// which useBoardFlip would read as new data each time.
const noDocuments: Document[] = [];

export default function Board({ documents = noDocuments, maxInputChars }: BoardProps) {
    const { scope, rendered } = useBoardFlip(documents);
    const { auth } = usePage<SharedProps>().props;

    return (
        <>
            <Head title="Dashboard" />

            <div className="min-h-screen bg-[#fafaf9] text-[#1b1b18]">
                <header className="border-b border-[#1b1b18]/10 bg-white">
                    <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4">
                        <h1 className="text-lg font-semibold tracking-tight">AI Job Board</h1>

                        <div className="flex items-center gap-4">
                            <ConnectionBadge />
                            <Link href="/chats" className="text-sm font-medium underline-offset-4 hover:underline">
                                Chat
                            </Link>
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

                <main className="mx-auto flex max-w-6xl flex-col gap-8 px-6 py-8">
                    <section className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs">
                        <h2 className="text-base font-semibold">Upload a document</h2>
                        <p className="mt-1 text-sm text-[#706f6c]">
                            Select a UTF-8 <code>.txt</code> or <code>.md</code> file (up to{' '}
                            {maxInputChars.toLocaleString('en-US')} characters).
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

                    <div ref={scope} className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        {columns.map((column) => {
                            // filter keeps the server's newest-first order.
                            const cards = rendered.filter((doc) => columnFor(doc.status) === column.key);

                            return (
                                <section
                                    key={column.key}
                                    aria-labelledby={`column-${column.key}`}
                                    className="rounded-xl border border-[#1b1b18]/10 bg-white p-4 shadow-xs"
                                >
                                    <h2 id={`column-${column.key}`} className="text-sm font-semibold">
                                        {column.label}
                                    </h2>

                                    {cards.length === 0 ? (
                                        <p className="mt-3 text-sm text-[#706f6c]">Nothing here</p>
                                    ) : (
                                        <ul className="mt-3 flex flex-col gap-2">
                                            {cards.map((doc) => (
                                                <li key={doc.id} data-card data-flip-id={doc.id}>
                                                    <Link
                                                        href={`/documents/${doc.id}`}
                                                        className="flex flex-col items-start gap-2 rounded-lg border border-[#1b1b18]/10 bg-[#fafaf9] p-3 transition hover:border-[#1b1b18]/30"
                                                    >
                                                        <span className="w-full truncate text-sm font-medium">
                                                            {doc.title}
                                                        </span>
                                                        {doc.status === 'failed' && (
                                                            <span className="rounded-full border border-red-200 bg-red-50 px-2.5 py-0.5 text-xs font-medium text-red-700">
                                                                Failed
                                                            </span>
                                                        )}
                                                    </Link>
                                                </li>
                                            ))}
                                        </ul>
                                    )}
                                </section>
                            );
                        })}
                    </div>
                </main>
            </div>
        </>
    );
}
