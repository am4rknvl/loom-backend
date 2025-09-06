-- Create channels table
CREATE TABLE IF NOT EXISTS channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT,
    category TEXT,
    tags TEXT[],
    is_live BOOLEAN DEFAULT false,
    stream_key TEXT UNIQUE,
    current_stream_id UUID,
    followers_count INTEGER DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_channels_user_id ON channels(user_id);
CREATE INDEX IF NOT EXISTS idx_channels_stream_key ON channels(stream_key);
CREATE INDEX IF NOT EXISTS idx_channels_is_live ON channels(is_live);
