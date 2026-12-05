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
