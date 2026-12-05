import { expect, test } from 'vite-plus/test';
import { shouldSubmit } from './chat';

test('Enter sends the message', () => {
    expect(shouldSubmit({ key: 'Enter', shiftKey: false, isComposing: false })).toBe(true);
});

test('Shift+Enter, IME composition and other keys do not send', () => {
    expect(shouldSubmit({ key: 'Enter', shiftKey: true, isComposing: false })).toBe(false);
    // Vietnamese and Japanese input methods use Enter to confirm a composed word.
    expect(shouldSubmit({ key: 'Enter', shiftKey: false, isComposing: true })).toBe(false);
    expect(shouldSubmit({ key: 'a', shiftKey: false, isComposing: false })).toBe(false);
});
