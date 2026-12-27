-- Device and country targets: where a link sends iPhone and Android
-- visitors, and visitors from given countries, instead of its URL.

-- +goose Up
ALTER TABLE links
    ADD COLUMN ios_url     text,
    ADD COLUMN android_url text,
    -- {"DE": "https://example.de/", ...}: ISO country code to URL.
    ADD COLUMN geo         jsonb;

-- +goose Down
ALTER TABLE links DROP COLUMN geo, DROP COLUMN android_url, DROP COLUMN ios_url;
