import { Head, Link, usePage } from '@inertiajs/react';
import { FormEvent, useState } from 'react';

type Source = { document_id: number; title: string; chunk: number };
type Answer = { answer: string; provider: string; sources: Source[] };
type SharedProps = { auth: { user: { name: string } | null } };

export default function QuestionsIndex() {
    const { auth } = usePage<SharedProps>().props;
    const [question, setQuestion] = useState('');
    const [result, setResult] = useState<Answer | null>(null);
    const [error, setError] = useState('');
    const [loading, setLoading] = useState(false);

    async function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        setLoading(true);
        setError('');
        setResult(null);
        try {
            const response = await fetch('/questions', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
                credentials: 'same-origin',
                body: JSON.stringify({ question }),
            });
            const payload = await response.json();
            if (!response.ok) {
                throw new Error(payload.message ?? payload.errors?.question?.[0] ?? 'Could not answer this question.');
            }
            setResult(payload as Answer);
        } catch (caught) {
            setError(caught instanceof Error ? caught.message : 'Could not answer this question.');
        } finally {
            setLoading(false);
        }
    }

    return (
        <>
            <Head title="Ask your documents" />
            <div className="min-h-screen bg-[#fafaf9] text-[#1b1b18]">
                <header className="border-b border-[#1b1b18]/10 bg-white">
                    <div className="mx-auto flex max-w-3xl items-center justify-between px-6 py-4">
                        <Link href="/dashboard" className="font-semibold">
                            AI Job Board
                        </Link>
                        <span className="text-sm text-[#706f6c]">{auth.user?.name}</span>
                    </div>
                </header>
                <main className="mx-auto flex max-w-3xl flex-col gap-6 px-6 py-8">
                    <section className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs">
                        <h1 className="text-xl font-semibold">Ask your documents</h1>
                        <p className="mt-1 text-sm text-[#706f6c]">
                            Answers use relevant passages from your uploaded documents and include source links.
                        </p>
                        <form onSubmit={submit} className="mt-5 flex flex-col gap-3">
                            <label htmlFor="question" className="text-sm font-medium">
                                Question
                            </label>
                            <textarea
                                id="question"
                                value={question}
                                onChange={(event) => setQuestion(event.target.value)}
                                maxLength={1000}
                                required
                                rows={4}
                                className="rounded-md border border-[#1b1b18]/20 p-3 text-sm"
                            />
                            <button
                                type="submit"
                                disabled={loading || !question.trim()}
                                className="self-start rounded-md bg-[#1b1b18] px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
                            >
                                {loading ? 'Searching your documents…' : 'Ask'}
                            </button>
                        </form>
                    </section>
                    {error && (
                        <p role="alert" className="rounded-md border border-red-200 bg-red-50 p-4 text-sm text-red-700">
                            {error}
                        </p>
                    )}
                    {result && (
                        <section
                            aria-live="polite"
                            className="rounded-xl border border-[#1b1b18]/10 bg-white p-6 shadow-xs"
                        >
                            <h2 className="font-semibold">Answer</h2>
                            <p className="mt-3 whitespace-pre-wrap text-sm leading-6">{result.answer}</p>
                            {result.sources.length > 0 && (
                                <div className="mt-6 border-t border-[#1b1b18]/10 pt-4">
                                    <h3 className="text-sm font-semibold">Sources</h3>
                                    <ul className="mt-2 flex flex-col gap-2">
                                        {result.sources.map((source) => (
                                            <li key={`${source.document_id}-${source.chunk}`}>
                                                <Link
                                                    className="text-sm underline underline-offset-2"
                                                    href={`/documents/${source.document_id}`}
                                                >
                                                    {source.title} · chunk {source.chunk}
                                                </Link>
                                            </li>
                                        ))}
                                    </ul>
                                </div>
                            )}
                        </section>
                    )}
                </main>
            </div>
        </>
    );
}
