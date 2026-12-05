import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';
import { echo } from '@inertiajs/react/echo';
import { configureEcho } from '@laravel/echo-react';

// namespace: false makes Echo use event names as broadcast, without an App.Events prefix.
configureEcho({
    broadcaster: 'reverb',
    namespace: false,
});

void createInertiaApp({
    // Reloads live props when their broadcast events arrive.
    live: echo(),
    serverHead: true,
    progress: {
        color: '#F53003',
    },
});
