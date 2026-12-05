export type Document = {
    id: number;
    user_id: number;
    title: string;
    status: string;
    summary: string | null;
    provider: string | null;
    error: string | null;
    created_at: string;
    updated_at: string;
};
