import { useGSAP } from '@gsap/react';
import { Form, Head, Link, useForm, usePage } from '@inertiajs/react';
import gsap from 'gsap';
import { FormEvent, KeyboardEvent, useEffect, useRef } from 'react';
import { shouldSubmit } from '@/lib/chat';
import type { ChatMessage, ConversationSummary } from '@/types/chat';

gsap.registerPlugin(useGSAP);

type Props = {
    conversations: ConversationSummary[];
    conversation: ConversationSummary | null;
    messages: ChatMessage[];
};

type SharedProps = { auth: { user: { name: string } | null } };

export default function ChatsShow({ conversations, conversation, messages }: Props) {
    const { auth } = usePage<SharedProps>().props;

    return (
        <>
            <Head title={conversation?.title ?? 'Chat'} />

            <div className="flex h-screen flex-col bg-[#fafaf9] text-[#1b1b18]">
                <header className="border-b border-[#1b1b18]/10 bg-white">
                    <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4">
                        <Link href="/dashboard" className="font-semibold">
                            AI Job Board
                        </Link>
                        <span className="text-sm text-[#706f6c]">{auth.user?.name}</span>
                    </div>
                </header>

                <div className="mx-auto flex min-h-0 w-full max-w-6xl flex-1 flex-col gap-4 px-6 py-6 md:flex-row">
                    <nav
                        aria-label="Conversations"
                        className="flex max-h-40 shrink-0 flex-col gap-1 overflow-y-auto rounded-xl border border-[#1b1b18]/10 bg-white p-3 shadow-xs md:max-h-none md:w-64"
                    >
                        <Link
                            href="/chats"
                            className="rounded-md bg-[#1b1b18] px-3 py-2 text-center text-sm font-medium text-white hover:bg-[#1b1b18]/90"
                        >
                            New chat
                        </Link>
                        {conversations.map((item) => (
                            <Link
                                key={item.id}
                                href={`/chats/${item.id}`}
                                aria-current={item.id === conversation?.id ? 'page' : undefined}
                                className="shrink-0 truncate rounded-md px-3 py-2 text-sm hover:bg-[#fafaf9] aria-[current=page]:bg-[#f0f0ee] aria-[current=page]:font-medium"
                            >
                                {item.title}
                            </Link>
                        ))}
                    </nav>

                    {/* The key gives each conversation its own draft, scroll position and animation state. */}
                    <Thread key={conversation?.id ?? 'new'} conversation={conversation} messages={messages} />
                </div>
            </div>
        </>
    );
}

function Thread({ conversation, messages }: { conversation: ConversationSummary | null; messages: ChatMessage[] }) {
    const { data, setData, post, processing, errors, reset } = useForm({ message: '' });
    const scope = useRef<HTMLDivElement>(null);
    const shown = useRef(messages.length);
    const canSend = !processing && data.message.trim() !== '';

    useEffect(() => {
        const list = scope.current;
        if (list) list.scrollTop = list.scrollHeight;
    }, [messages.length, processing]);

    // Only messages added after the first render animate in.
    useGSAP(
        () => {
            const added = gsap.utils.toArray<HTMLElement>('[data-message]').slice(shown.current);
            shown.current = messages.length;
            if (added.length === 0 || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
            gsap.from(added, { opacity: 0, y: 8, duration: 0.3, stagger: 0.1, clearProps: 'all' });
        },
        { scope, dependencies: [messages.length] },
    );

    function send() {
        if (!canSend) return;
        post(conversation ? `/chats/${conversation.id}/messages` : '/chats', {
            preserveScroll: true,
            onSuccess: () => reset('message'),
        });
    }

    function submit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        send();
    }

    function keyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
        const { key, shiftKey, nativeEvent } = event;
        if (!shouldSubmit({ key, shiftKey, isComposing: nativeEvent.isComposing })) return;
        event.preventDefault();
        send();
    }

    return (
        <main className="flex min-h-0 flex-1 flex-col rounded-xl border border-[#1b1b18]/10 bg-white shadow-xs">
            {conversation && (
                <div className="flex items-center justify-between gap-3 border-b border-[#1b1b18]/10 px-4 py-3">
                    <h1 className="truncate text-sm font-semibold">{conversation.title}</h1>
                    <Form
                        action={`/chats/${conversation.id}`}
                        method="delete"
                        onBefore={() => window.confirm('Delete this conversation?')}
                    >
                        {({ processing: deleting }) => (
                            <button
                                type="submit"
                                disabled={deleting}
                                className="rounded-md border border-[#1b1b18]/15 px-3 py-1.5 text-sm font-medium hover:bg-[#fafaf9] disabled:opacity-50"
                            >
                                Delete
                            </button>
                        )}
                    </Form>
                </div>
            )}

            <div ref={scope} className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
                {messages.length === 0 && !processing && (
                    <p className="m-auto text-sm text-[#706f6c]">Ask about the documents you have uploaded.</p>
                )}
                {messages.map((message) => (
                    <Message key={message.id} message={message} />
                ))}
                {processing && (
                    <div aria-live="polite" className="flex flex-col gap-4">
                        <p className="ml-auto max-w-[80%] rounded-lg bg-[#1b1b18] px-4 py-2 text-sm whitespace-pre-wrap text-white opacity-60">
                            {data.message}
                        </p>
                        <p className="text-sm text-[#706f6c]">Searching your documents…</p>
                    </div>
                )}
            </div>

            <form onSubmit={submit} className="border-t border-[#1b1b18]/10 p-4">
                <label htmlFor="message" className="sr-only">
                    Message
                </label>
                <div className="flex items-end gap-3">
                    <textarea
                        id="message"
                        value={data.message}
                        onChange={(event) => setData('message', event.target.value)}
                        onKeyDown={keyDown}
                        readOnly={processing}
                        maxLength={1000}
                        rows={2}
                        placeholder="Ask a question… (Shift+Enter for a new line)"
                        className="flex-1 resize-none rounded-md border border-[#1b1b18]/20 p-3 text-sm"
                    />
                    <button
                        type="submit"
                        disabled={!canSend}
                        className="rounded-md bg-[#1b1b18] px-4 py-2 text-sm font-medium text-white disabled:opacity-50"
                    >
                        Send
                    </button>
                </div>
                {errors.message && (
                    <p role="alert" className="mt-2 text-sm text-red-700">
                        {errors.message}
                    </p>
                )}
            </form>
        </main>
    );
}

function Message({ message }: { message: ChatMessage }) {
    if (message.role === 'user') {
        return (
            <p
                data-message
                className="ml-auto max-w-[80%] rounded-lg bg-[#1b1b18] px-4 py-2 text-sm whitespace-pre-wrap text-white"
            >
                {message.content}
            </p>
        );
    }

    return (
        <article data-message className="max-w-[80%] rounded-lg border border-[#1b1b18]/10 bg-[#fafaf9] px-4 py-3">
            <p className="text-sm leading-6 whitespace-pre-wrap">{message.content}</p>
            {message.sources.length > 0 && (
                <div className="mt-3 border-t border-[#1b1b18]/10 pt-2">
                    <h2 className="text-xs font-semibold">Sources</h2>
                    <ul className="mt-1 flex flex-col gap-1">
                        {message.sources.map((source) => (
                            <li key={`${source.document_id}-${source.chunk}`}>
                                <Link
                                    href={`/documents/${source.document_id}`}
                                    className="text-xs underline underline-offset-2"
                                >
                                    {source.title} · chunk {source.chunk}
                                </Link>
                            </li>
                        ))}
                    </ul>
                </div>
            )}
            {message.provider && <p className="mt-2 text-xs text-[#706f6c]">{message.provider}</p>}
        </article>
    );
}
