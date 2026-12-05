import { Form, Head, usePage } from '@inertiajs/react';

type AuthUser = {
    id: number;
    name: string;
    email: string;
};

type SharedProps = {
    auth: {
        user: AuthUser | null;
    };
};

export default function Board() {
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

                <main className="mx-auto max-w-5xl px-6 py-8">
                    <p className="text-sm text-[#706f6c]">Welcome, {auth.user?.name}.</p>
                </main>
            </div>
        </>
    );
}
