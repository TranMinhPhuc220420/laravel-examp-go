import { useConnectionStatus } from '@laravel/echo-react';

export default function ConnectionBadge() {
    const status = useConnectionStatus();
    const live = status === 'connected';

    return (
        <span
            role="status"
            className={`rounded-full border px-2.5 py-0.5 text-xs font-medium ${
                live ? 'border-green-200 bg-green-50 text-green-700' : 'border-[#1b1b18]/15 bg-[#fafaf9] text-[#706f6c]'
            }`}
        >
            {live ? 'Live' : status}
        </span>
    );
}
