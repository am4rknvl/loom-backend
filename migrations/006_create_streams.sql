-- Create streams table
CREATE TABLE IF NOT EXISTS streams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    category_id UUID REFERENCES categories(id) ON DELETE SET NULL,
    title TEXT,
    description TEXT,
    started_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    status TEXT NOT NULL CHECK (status IN ('scheduled','live','ended','archiving','archived','banned')),
    hls_url TEXT,
    preview_thumbnail_url TEXT,
    concurrent_viewers BIGINT DEFAULT 0,
    total_viewers BIGINT DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_streams_channel_id ON streams(channel_id);
CREATE INDEX IF NOT EXISTS idx_streams_category_id ON streams(category_id);
CREATE INDEX IF NOT EXISTS idx_streams_status ON streams(status);
CREATE INDEX IF NOT EXISTS idx_streams_started_at ON streams(started_at);
