-- +goose Up
CREATE TABLE user_stores (
    user_id  UUID NOT NULL REFERENCES users(id)  ON DELETE CASCADE,
    store_id UUID NOT NULL REFERENCES stores(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, store_id)
);

-- +goose Down
DROP TABLE user_stores;
