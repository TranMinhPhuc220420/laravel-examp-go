export type Column = 'uploaded' | 'extracting' | 'summarizing' | 'done';

export const columns: { key: Column; label: string }[] = [
    { key: 'uploaded', label: 'Uploaded' },
    { key: 'extracting', label: 'Extracting' },
    { key: 'summarizing', label: 'Summarizing' },
    { key: 'done', label: 'Done' },
];

export function columnFor(status: string): Column {
    // A failed run has ended too; the card itself is marked as failed.
    if (status === 'failed') {
        return 'done';
    }
    return columns.find((column) => column.key === status)?.key ?? 'uploaded';
}

export type Placement = { id: number; column: Column; failed: boolean };

// A Map iterates in insertion order, so the server's newest-first order is kept.
export function placementsOf(documents: { id: number; status: string }[]): Map<number, Placement> {
    return new Map(
        documents.map(({ id, status }) => [id, { id, column: columnFor(status), failed: status === 'failed' }]),
    );
}

export type BoardChanges = { moved: number[]; entered: number[]; done: number[]; failed: number[] };

// prev is null on the first render, when nothing has changed yet.
export function boardChanges(prev: Map<number, Placement> | null, next: Map<number, Placement>): BoardChanges {
    const changes: BoardChanges = { moved: [], entered: [], done: [], failed: [] };
    if (prev === null) {
        return changes;
    }

    for (const { id, column, failed } of next.values()) {
        const before = prev.get(id);
        if (!before) {
            changes.entered.push(id);
            continue;
        }

        if (before.column !== column) {
            changes.moved.push(id);
            if (column === 'done' && !failed) {
                changes.done.push(id);
            }
        }
        if (failed && !before.failed) {
            changes.failed.push(id);
        }
    }

    return changes;
}
