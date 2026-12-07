import { Form, Head, Link, usePage } from '@inertiajs/react';
import type { Document } from '@/types/document';

type AuthUser = {
    id: number;
    name: string;
    email: string;
};

type ShowProps = {
    document: Document;
    summaryPartial: boolean;
};

type SharedProps = {
    auth: {
        user: AuthUser | null;
    };
};

const statusBadgeClasses = (status: string) => {
    if (status === 'failed') {
        return 'border-red-200 bg-red-50 text-red-700';
    }
    return 'border-[#1b1b18]/15 bg-[#fafaf9] text-[#706f6c]';
};

export default function Show({ document, summaryPartial }: ShowProps) {
    const { auth } = usePage<SharedProps>().props;

    return (
        <>
            <Head title={document.title} />

            <div className="min-h-screen bg-[#fafaf9] text-[#1b1b18]">
                <header className="border-b border-[#1b1b18]/10 bg-white">
                    <div className="mx-auto flex max-w-5xl items-center justify-between px-6 py-4">
                        <Link href="/dashboard" className="text-lg font-semibold tracking-tight hover:opacity-80">
                            AI Job Board
                        </Link>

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

                <main className="mx-auto flex max-w-5xl flex-col gap-6 px-6 py-8">
                    <div>
                        <Link href="/dashboard" className="text-sm font-medium text-[#706f6c] hover:text-[#1b1b18]">
                            ← Back to board
                        </Link>
                    </div>

                    <section className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs">
                        <div className="flex flex-wrap items-start justify-between gap-4 border-b border-[#1b1b18]/10 pb-4">
                            <div>
                                <h2 className="text-xl font-semibold tracking-tight">{document.title}</h2>
                                <p className="mt-1 text-sm text-[#706f6c]">
                                    Provider:{' '}
                                    <span className="font-medium text-[#1b1b18]">{document.provider ?? '—'}</span>
                                </p>
                            </div>
                            <span
                                className={`shrink-0 rounded-full border px-2.5 py-0.5 text-xs font-medium ${statusBadgeClasses(document.status)}`}
                            >
                                {document.status}
                            </span>
                        </div>

                        <div className="mt-6 flex flex-col gap-6">
                            <div>
                                <h3 className="text-sm font-semibold text-[#706f6c]">Summary</h3>
                                <p className="mt-2 whitespace-pre-wrap text-sm leading-relaxed text-[#1b1b18]">
                                    {document.summary || 'No summary yet.'}
                                </p>
                                {summaryPartial && document.summary && (
                                    <p className="mt-2 text-xs text-[#706f6c]">
                                        This summary covers only the beginning of the document.
                                    </p>
                                )}
                            </div>

                            {document.error && (
                                <div className="rounded-lg border border-red-200 bg-red-50 p-4">
                                    <h3 className="text-sm font-semibold text-red-800">Error</h3>
                                    <p className="mt-1 whitespace-pre-wrap text-sm text-red-700">{document.error}</p>
                                </div>
                            )}
                        </div>
                    </section>
                </main>
            </div>
        </>
    );
}
