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
