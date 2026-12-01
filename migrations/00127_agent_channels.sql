-- +goose Up
CREATE TABLE node_agent_channels (
 node_id INTEGER PRIMARY KEY REFERENCES nodes(id) ON DELETE CASCADE,
 revision INTEGER NOT NULL DEFAULT 0,
 mode TEXT NOT NULL DEFAULT 'auto' CHECK(mode IN ('auto','websocket','http','pull')),
 token_hash TEXT NOT NULL DEFAULT '',
 active TEXT NOT NULL DEFAULT '',
 reason TEXT NOT NULL DEFAULT '',
 observed_at INTEGER NOT NULL DEFAULT 0
);
-- +goose Down
DROP TABLE node_agent_channels;
