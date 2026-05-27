--liquibase formatted sql
--changeset takuya:2
CREATE TABLE user_changelog (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('created', 'updated', 'deleted')),
    changes JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_changelog_user_id_created_at
    ON user_changelog (user_id, created_at DESC);

--rollback DROP TABLE user_changelog;
