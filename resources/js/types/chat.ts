export type Source = { document_id: number; title: string; chunk: number };

export type ChatMessage = {
    id: number;
    role: 'user' | 'assistant';
    content: string;
    sources: Source[];
    provider: string | null;
    created_at: string;
};

export type ConversationSummary = { id: number; title: string; updated_at: string };
