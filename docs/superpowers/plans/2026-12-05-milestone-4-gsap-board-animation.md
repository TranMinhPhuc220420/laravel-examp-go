# Milestone 4: GSAP Board Animation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** When a live-prop reload changes a document's status, its card glides from its old column to its new one. New uploads pop in, cards that reach Done get a short highlight, and failed cards get a short shake. With `prefers-reduced-motion: reduce`, every change is instant.

**Architecture:** Frontend only. The server, props, and broadcasts from milestone 3 stay as they are. A pure function `boardChanges` in `resources/js/lib/board.ts` compares the previous and next card placements, and Vitest covers it. A hook `useBoardFlip` in `resources/js/hooks/useBoardFlip.ts` keeps the documents the Board renders in local state. When the `documents` prop changes, a layout effect captures `Flip.getState` of the current cards while the DOM still shows the old layout. It then commits the new documents, and `useGSAP` runs `Flip.from` plus the enter, done, and failed effects. Cards are matched across columns by `data-flip-id`, so a card can jump any number of columns.

**Tech Stack:** React 19, TypeScript, `gsap` 3.15.1 (`Flip` plugin, bundled), `@gsap/react` 2.1.2 (`useGSAP`), Vitest via `vp test` (Vite Plus; import from `vite-plus/test`).

**Spec:** `docs/superpowers/specs/2026-12-05-ai-job-board-design.md` (milestone 4 of 6)

## Global Constraints

- Animate with GSAP through `useGSAP` (`@gsap/react`) with a `scope` ref (CLAUDE.md). Register plugins once at module level: `gsap.registerPlugin(useGSAP, Flip)`.
- Respect `prefers-reduced-motion`. Read it at the moment of each change with `window.matchMedia('(prefers-reduced-motion: reduce)').matches`, so toggling the OS setting takes effect without a reload. When it is set, start no tweens at all, and the DOM simply shows the new layout.
- The database is the source of truth. Animations only show the transition between two server states. They never delay, reorder, or hide the final state, and a reload shows the same columns.
- Do not assume a card visits every column. With the mock summarizer, cards go `uploaded → summarizing → done` because Inertia coalesces the short `extracting` state. Animate from whatever column a card was in to its new one.
- No server-side change and no artificial delays in the workflow.
- Column mapping stays `columnFor` from milestone 3: `failed` lives in the Done column and is marked with the Failed badge.
- Durations: move 0.6s, `power2.inOut`. Enter 0.35s from `opacity: 0, scale: 0.95`. Done highlight 0.8s. Failed shake 0.4s. These are the only tuned values. Keep them as named constants at the top of the hook.
- After every tween, cards must have no inline `transform` or `opacity` left (`clearProps`), so the Tailwind hover styles keep working.
- Code, comments, and commits in English. Short comments on non-obvious React timing (why the state is captured in a layout effect).
- Branch `milestone-4`, created from `main`.
- Before each commit: `gofmt -l .` (no output), `go vet ./...`, `go test ./...`, `npm run check`, `npm test`.

## Review Focus

1. A card skips columns (`uploaded → summarizing`, `uploaded → done`, `summarizing → failed`): it moves straight to its new column. → Task 1, `boardChanges` tests "skips columns" and "failure moves and marks".
2. First render, or a page reload with cards already in Done: nothing pops, highlights, or shakes, apart from the one-time intro stagger. → Task 1, test "first render reports nothing".
3. A live reload returns the same data (forced refresh on reconnect, a duplicated event): no animation runs. → Task 1, test "identical placements report nothing".
4. A second change arrives while a move is still running (statuses 300 ms apart): the card ends in the right column, with no stuck offset and no leftover inline transform. → Task 2, Step 5 manual check (b).
5. Reduced motion is on: cards change columns instantly and no GSAP tween runs. → Task 2, Step 5 manual check (c).

---

### Task 1: Placement diff and a frontend test runner

**Files:**
- Modify: `resources/js/lib/board.ts`
- Create: `resources/js/lib/board.test.ts`
- Modify: `package.json` (`scripts.test`)
- Modify: `AGENTS.md` (Development list) and `CLAUDE.md` ("Before calling a change done" line): add `npm test`

**Interfaces:**
- Consumes: `Column`, `columnFor(status: string): Column` (existing, `resources/js/lib/board.ts`)
- Produces (in `resources/js/lib/board.ts`):
  - `export type Placement = { id: number; column: Column; failed: boolean }`
  - `export function placementsOf(documents: { id: number; status: string }[]): Map<number, Placement>`
  - `export type BoardChanges = { moved: number[]; entered: number[]; done: number[]; failed: number[] }`
  - `export function boardChanges(prev: Map<number, Placement> | null, next: Map<number, Placement>): BoardChanges`
    - `prev === null` means first render: return all four arrays empty.
    - `entered`: ids in `next` but not in `prev`.
    - `moved`: ids in both whose `column` differs.
    - `done`: ids in both whose column became `'done'` and which are not failed.
    - `failed`: ids in both where `failed` went from `false` to `true`.
    - Arrays are in `next`'s iteration order (the server's newest-first order). Ids missing from `next` are ignored.

- [ ] **Step 1: Create the branch**

Run: `git checkout main && git pull --ff-only && git checkout -b milestone-4`

- [ ] **Step 2: Add `"test": "vp test run"` to `package.json` scripts, and write the failing tests** in `resources/js/lib/board.test.ts`

```ts
import { describe, expect, it } from 'vite-plus/test';
import { boardChanges, placementsOf } from './board';

const docs = (...items: [number, string][]) => placementsOf(items.map(([id, status]) => ({ id, status })));
const none = { moved: [], entered: [], done: [], failed: [] };

describe('boardChanges', () => {
    it('first render reports nothing', () => {
        expect(boardChanges(null, docs([1, 'done'], [2, 'failed']))).toEqual(none);
    });

    it('identical placements report nothing', () => {
        expect(boardChanges(docs([1, 'summarizing']), docs([1, 'summarizing']))).toEqual(none);
    });

    it('skips columns', () => {
        expect(boardChanges(docs([1, 'uploaded'], [2, 'uploaded']), docs([1, 'summarizing'], [2, 'done']))).toEqual({
            moved: [1, 2],
            entered: [],
            done: [2],
            failed: [],
        });
    });

    it('failure moves and marks', () => {
        expect(boardChanges(docs([1, 'summarizing']), docs([1, 'failed']))).toEqual({
            moved: [1],
            entered: [],
            done: [],
            failed: [1],
        });
    });

    it('reports a new upload as entered, newest first', () => {
        expect(boardChanges(docs([1, 'done']), docs([3, 'uploaded'], [2, 'uploaded'], [1, 'done']))).toEqual({
            ...none,
            entered: [3, 2],
        });
    });

    it('treats extracting to summarizing as a move', () => {
        expect(boardChanges(docs([1, 'extracting']), docs([1, 'summarizing'])).moved).toEqual([1]);
    });
});
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `npm test`
Expected: FAIL, `boardChanges` and `placementsOf` are not exported from `./board`.

- [ ] **Step 4: Implement `Placement`, `placementsOf`, `BoardChanges`, and `boardChanges` in `resources/js/lib/board.ts`** as specified in Interfaces. `placementsOf` uses `columnFor` and `failed: status === 'failed'`, and keeps the input order (a `Map` iterates in insertion order).

- [ ] **Step 5: Run the tests to verify they pass**

Run: `npm test`
Expected: 6 passed.

- [ ] **Step 6: Add `npm test` to the docs**: `AGENTS.md` Development list (`npm test` runs the Vitest unit tests through `vp test`), and the CLAUDE.md "Before calling a change done" command list.

- [ ] **Step 7: Run all checks and commit**

Run: `gofmt -l . && go vet ./... && go test ./... && npm run check && npm test`
Expected: no gofmt output, everything passes.

```bash
git add package.json resources/js/lib/board.ts resources/js/lib/board.test.ts AGENTS.md CLAUDE.md
git commit -m "feat: compute board placement changes between live reloads"
```

---

### Task 2: Flip the board on status changes

**Files:**
- Create: `resources/js/hooks/useBoardFlip.ts`
- Modify: `resources/js/pages/Board.tsx`

**Interfaces:**
- Consumes: `placementsOf`, `boardChanges`, `Placement` from Task 1. `Document` from `@/types/document`.
- Produces: `export function useBoardFlip(documents: Document[]): { scope: React.RefObject<HTMLDivElement | null>; rendered: Document[] }`
  - `scope` goes on the grid `<div>` that holds the four columns.
  - `rendered` is what the Board maps over instead of the `documents` prop.
  - Each card `<li>` gets `data-flip-id={doc.id}` and `data-card`. Flip matches cards by `data-flip-id`, because React creates a new `<li>` when a card moves to another column's `<ul>`.

- [ ] **Step 1: Implement `useBoardFlip` in `resources/js/hooks/useBoardFlip.ts`**

The order matters. Comment it in the file:

1. `const [rendered, setRendered] = useState(documents)`. Refs: `flipState` (the captured `Flip.FlipState | null`), `changes` (the pending `BoardChanges | null`), `placements` (the last committed `Map<number, Placement> | null`, starting at `null`), and `timeline` (the running Flip tween).
2. `useLayoutEffect` on `[documents]`. Return early if `documents === rendered`. Otherwise compute `next = placementsOf(documents)` and `changes.current = boardChanges(placements.current, next)`, set `placements.current = next`, and if reduced motion is off, set `flipState.current = Flip.getState(scope.current.querySelectorAll('[data-card]'))`. Then `setRendered(documents)`. A layout effect runs after React commits the DOM and before the browser paints, so the DOM still shows the old columns here, and the re-render caused by `setRendered` is also painted in the same frame. If the linter flags `setState` inside an effect, suppress that single line with a one-line comment that gives this reason.
3. `useGSAP` with `{ scope, dependencies: [rendered], revertOnUpdate: false }`:
   - On the first run (no captured state, `placements.current === null`), set `placements.current = placementsOf(rendered)`. Unless reduced motion is on, stagger the cards in: `gsap.from('[data-card]', { opacity: 0, y: 8, stagger: 0.04, duration: 0.35, clearProps: 'all' })`.
   - Later runs: if `flipState.current` is set, kill the previous `timeline.current` (the state was already captured mid-flight, so no jump), then `timeline.current = Flip.from(flipState.current, { targets: '[data-card]', duration: MOVE, ease: 'power2.inOut', absolute: true, onEnter: (els) => gsap.fromTo(els, { opacity: 0, scale: 0.95 }, { opacity: 1, scale: 1, duration: ENTER, clearProps: 'all' }) })`. Then run the done highlight (background tween to a light green and back) on `changes.current.done`, and a shake (`x` keyframes ±6px) on `changes.current.failed`. Look up each element with `[data-flip-id="${id}"]`. Clear both refs afterwards.
4. `prefersReducedMotion()` is a small helper in the same file. It returns `false` when `typeof window === 'undefined'` (SSR build).

- [ ] **Step 2: Wire it into `Board.tsx`**: `const { scope, rendered } = useBoardFlip(documents)`, put `ref={scope}` on the column grid, filter `rendered` instead of `documents`, and add `data-card` and `data-flip-id={doc.id}` to each card `<li>`. Keep the "Nothing here" placeholder as it is (Flip does not need to animate it).

- [ ] **Step 3: Run the static checks**

Run: `npm run check && npm test && npm run build`
Expected: all pass, and the build succeeds.

- [ ] **Step 4: Run the Go checks** (nothing on the server changed, so they confirm that)

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: no gofmt output, PASS.

- [ ] **Step 5: Manual browser check** with `laravel dev` and `laravel reverb:start` running (see CLAUDE.md "Running realtime locally"). Use sample documents only.
  - (a) Upload one file: the card pops into Uploaded, glides to Summarizing, then to Done with a highlight. Uploaded and Done may be the only stops, and that is expected. Reload: the card is in Done and nothing animates except the intro stagger.
  - (b) Upload three files quickly: every card ends in Done. Inspect a card in DevTools: its `style` attribute has no `transform` or `opacity`, and hover styles still work.
  - (c) Turn on reduced motion (DevTools > Rendering > Emulate `prefers-reduced-motion: reduce`, or Playwright `browser_emulate_media`) and upload again: cards change columns instantly with no intro stagger.
  - (d) Upload a sample file containing `[mock:fail]` (the mock's `FailMarker`): the card glides to Done, shows its Failed badge, and shakes once.

- [ ] **Step 6: Commit**

```bash
git add resources/js/hooks/useBoardFlip.ts resources/js/pages/Board.tsx
git commit -m "feat: animate board cards between columns with GSAP Flip"
```
