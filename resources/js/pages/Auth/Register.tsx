import { Form, Head, Link } from '@inertiajs/react';

export default function Register() {
    return (
        <>
            <Head title="Register" />

            <div className="flex min-h-screen items-center justify-center bg-[#fafaf9] px-6 py-12 text-[#1b1b18]">
                <main className="w-full max-w-md rounded-xl border border-[#1b1b18]/10 bg-white p-8 shadow-xs">
                    <h1 className="text-xl font-semibold tracking-tight">Create an account</h1>
                    <p className="mt-1 text-sm text-[#706f6c]">Register to start uploading documents.</p>

                    <Form action="/register" method="post" className="mt-6 flex flex-col gap-4">
                        {({ errors, processing }) => (
                            <>
                                <div className="flex flex-col gap-1.5">
                                    <label htmlFor="name" className="text-sm font-medium">
                                        Name
                                    </label>
                                    <input
                                        id="name"
                                        name="name"
                                        type="text"
                                        autoComplete="name"
                                        required
                                        className="rounded-md border border-[#1b1b18]/15 px-3 py-2 text-sm outline-none focus:border-[#1b1b18]"
                                    />
                                    {errors.name && <p className="text-xs text-red-600">{errors.name}</p>}
                                </div>

                                <div className="flex flex-col gap-1.5">
                                    <label htmlFor="email" className="text-sm font-medium">
                                        Email
                                    </label>
                                    <input
                                        id="email"
                                        name="email"
                                        type="email"
                                        autoComplete="email"
                                        required
                                        className="rounded-md border border-[#1b1b18]/15 px-3 py-2 text-sm outline-none focus:border-[#1b1b18]"
                                    />
                                    {errors.email && <p className="text-xs text-red-600">{errors.email}</p>}
                                </div>

                                <div className="flex flex-col gap-1.5">
                                    <label htmlFor="password" className="text-sm font-medium">
                                        Password
                                    </label>
                                    <input
                                        id="password"
                                        name="password"
                                        type="password"
                                        autoComplete="new-password"
                                        required
                                        className="rounded-md border border-[#1b1b18]/15 px-3 py-2 text-sm outline-none focus:border-[#1b1b18]"
                                    />
                                    {errors.password && <p className="text-xs text-red-600">{errors.password}</p>}
                                </div>

                                <div className="flex flex-col gap-1.5">
                                    <label htmlFor="password_confirmation" className="text-sm font-medium">
                                        Confirm password
                                    </label>
                                    <input
                                        id="password_confirmation"
                                        name="password_confirmation"
                                        type="password"
                                        autoComplete="new-password"
                                        required
                                        className="rounded-md border border-[#1b1b18]/15 px-3 py-2 text-sm outline-none focus:border-[#1b1b18]"
                                    />
                                    {errors.password_confirmation && (
                                        <p className="text-xs text-red-600">{errors.password_confirmation}</p>
                                    )}
                                </div>

                                <button
                                    type="submit"
                                    disabled={processing}
                                    className="mt-2 rounded-md bg-[#1b1b18] px-4 py-2 text-sm font-medium text-white transition hover:bg-[#1b1b18]/90 disabled:opacity-50"
                                >
                                    {processing ? 'Creating account...' : 'Register'}
                                </button>
                            </>
                        )}
                    </Form>

                    <p className="mt-6 text-center text-sm text-[#706f6c]">
                        Already have an account?{' '}
                        <Link href="/login" className="font-medium text-[#1b1b18] underline underline-offset-4">
                            Log in
                        </Link>
                    </p>
                </main>
            </div>
        </>
    );
}
