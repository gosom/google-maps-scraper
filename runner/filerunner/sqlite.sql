PRAGMA busy_timeout = 5000;
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

BEGIN;
CREATE TABLE IF NOT EXISTS places (
    id INTEGER PRIMARY KEY,
    data TEXT NOT NULL CHECK (json_valid(data)),
    google_place_id TEXT AS (data ->> '$.place_id'),
    title TEXT AS (data ->> '$.title'),
    category TEXT AS (data ->> '$.category'),
    address TEXT AS (data ->> '$.address'),
    city TEXT AS (data ->> '$.complete_address.city'),
    country TEXT AS (data ->> '$.complete_address.country'),
    website TEXT AS (data ->> '$.web_site'),
    phone TEXT AS (data ->> '$.phone'),
    latitude REAL AS (data ->> '$.latitude'),
    longitude REAL AS (coalesce(data ->> '$.longitude', data ->> '$.longtitude')),
    rating REAL AS (data ->> '$.review_rating'),
    review_count INTEGER AS (data ->> '$.review_count'),
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE TABLE IF NOT EXISTS place_identities (
    identity TEXT PRIMARY KEY NOT NULL,
    place_id INTEGER NOT NULL REFERENCES places(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS place_identities_place ON place_identities(place_id);

CREATE TABLE IF NOT EXISTS place_inputs (
    input_id TEXT NOT NULL,
    place_id INTEGER NOT NULL REFERENCES places(id) ON DELETE CASCADE,
    PRIMARY KEY (input_id, place_id)
);

CREATE TABLE IF NOT EXISTS completed_searches (
    search_id TEXT PRIMARY KEY NOT NULL,
    completed_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Older SQLite runs used the resume prefix followed by a lowercase SHA-256 digest.
UPDATE places
SET data = json_set(data, '$.input_id', 'input:' || substr(data ->> '$.input_id', 8))
WHERE id IN (SELECT place_id FROM place_inputs WHERE input_id GLOB 'resume:*')
  AND data ->> '$.input_id' GLOB 'resume:*'
  AND length(data ->> '$.input_id') = 71
  AND substr(data ->> '$.input_id', 8) NOT GLOB '*[^0-9a-f]*';

UPDATE OR REPLACE place_inputs
SET input_id = 'input:' || substr(input_id, 8)
WHERE input_id GLOB 'resume:*' AND length(input_id) = 71
  AND substr(input_id, 8) NOT GLOB '*[^0-9a-f]*';
COMMIT;
