-- Create wallets table
DROP TABLE IF EXISTS wallets CASCADE;
CREATE TABLE wallets (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    available_cents BIGINT DEFAULT 0 CHECK (available_cents >= 0),
    pending_cents BIGINT DEFAULT 0 CHECK (pending_cents >= 0),
    currency VARCHAR(10) NOT NULL DEFAULT 'ETB'
);

CREATE INDEX IF NOT EXISTS idx_wallets_user_id ON wallets(user_id);
