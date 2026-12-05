import { useGSAP } from '@gsap/react';
import gsap from 'gsap';
import { Flip } from 'gsap/Flip';
import { useLayoutEffect, useRef, useState } from 'react';
import { boardChanges, placementsOf, type BoardChanges, type Placement } from '@/lib/board';
import type { Document } from '@/types/document';

gsap.registerPlugin(useGSAP, Flip);

const MOVE = 0.6;
const ENTER = 0.35;
const HIGHLIGHT = 0.8;
const SHAKE = 0.4;

// Read at the moment of each change, so toggling the OS setting needs no reload.
function prefersReducedMotion(): boolean {
    return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

function cardsIn(root: HTMLElement | null): HTMLElement[] {
    return Array.from(root?.querySelectorAll<HTMLElement>('[data-card]') ?? []);
}

export function useBoardFlip(documents: Document[]) {
    const scope = useRef<HTMLDivElement>(null);
    const [rendered, setRendered] = useState(documents);
    const placements = useRef<Map<number, Placement> | null>(null);
    const flipState = useRef<Flip.FlipState | null>(null);
    const changes = useRef<BoardChanges | null>(null);
    const intro = useRef<gsap.core.Tween | null>(null);

    // A new prop is not rendered right away. This runs while the DOM still shows
    // the old columns, so card positions can be captured first. The re-render from
    // setRendered happens before the browser paints, so nothing flickers.
    useLayoutEffect(() => {
        if (documents === rendered) {
            return;
        }

        const next = placementsOf(documents);
        const diff = boardChanges(placements.current ?? placementsOf(rendered), next);
        placements.current = next;

        // A reload with the same placements must not restart or interrupt anything.
        const changed = diff.moved.length + diff.entered.length + diff.failed.length > 0;
        if (changed && !prefersReducedMotion()) {
            const cards = cardsIn(scope.current);
            // Flip puts back the inline styles it captured, so a half-finished intro
            // would leave cards invisible for good. Finish it first.
            intro.current?.progress(1);
            flipState.current = Flip.getState(cards);
            // The state above holds the mid-flight positions. Finishing the old flip
            // now removes its inline styles, which killing it would leave behind.
            Flip.killFlipsOf(cards, true);
            changes.current = diff;
        }

        setRendered(documents);
    }, [documents, rendered]);

    // One-time intro, when the board first appears.
    useGSAP(
        () => {
            const cards = cardsIn(scope.current);
            if (cards.length === 0 || prefersReducedMotion()) {
                return;
            }
            intro.current = gsap.from(cards, {
                opacity: 0,
                y: 8,
                stagger: 0.04,
                duration: ENTER,
                clearProps: 'opacity,transform',
            });
        },
        { scope },
    );

    useGSAP(
        () => {
            const state = flipState.current;
            const diff = changes.current;
            flipState.current = null;
            changes.current = null;
            if (!state || !diff) {
                return;
            }

            const cards = cardsIn(scope.current);
            // React creates a new <li> when a card changes column; Flip pairs the old
            // and new element through data-flip-id.
            Flip.from(state, {
                targets: cards,
                duration: MOVE,
                ease: 'power2.inOut',
                onEnter: (elements) =>
                    gsap.fromTo(
                        elements,
                        { opacity: 0, scale: 0.95 },
                        { opacity: 1, scale: 1, duration: ENTER, clearProps: 'opacity,transform' },
                    ),
                onComplete: () => {
                    gsap.set(cards, { clearProps: 'transform' });
                },
            });

            const find = (id: number) => scope.current?.querySelector<HTMLElement>(`[data-flip-id="${id}"]`);

            // Both effects wait for the move, so they never fight it for the transform.
            for (const id of diff.done) {
                // The link inside the <li> is what paints the card's background.
                const face = find(id)?.firstElementChild;
                if (face) {
                    gsap.to(face, {
                        backgroundColor: '#dcfce7',
                        duration: HIGHLIGHT / 2,
                        delay: MOVE,
                        yoyo: true,
                        repeat: 1,
                        // clearProps would be undone by the yoyo returning to its start value.
                        onComplete: () => {
                            gsap.set(face, { clearProps: 'backgroundColor' });
                        },
                    });
                }
            }
            for (const id of diff.failed) {
                const card = find(id);
                if (card) {
                    gsap.to(card, {
                        keyframes: { x: [0, -6, 6, -6, 6, 0] },
                        duration: SHAKE,
                        delay: MOVE,
                        // As above: clear once the keyframes have finished.
                        onComplete: () => {
                            gsap.set(card, { clearProps: 'transform' });
                        },
                    });
                }
            }
        },
        { scope, dependencies: [rendered], revertOnUpdate: false },
    );

    return { scope, rendered };
}
