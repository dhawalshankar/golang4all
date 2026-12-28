#!/usr/bin/env bash
# Exercise both migrations in an isolated, throwaway PostgreSQL container.
set -euo pipefail
cd "$(dirname "$0")/.."

# No published ports, host directory mounts, or external network access.
# Use a pre-pulled image only; never connect to a configured application DB.
container=$(docker run --detach --rm --pull=never --network=none \
    --env POSTGRES_HOST_AUTH_METHOD=trust postgres:16-alpine)
trap 'docker stop "$container" >/dev/null 2>&1 || true' EXIT

# The image briefly launches a setup-only server; TCP readiness inside the
# container ensures startup and database initialization have actually finished.
for attempt in {1..30}; do
    if docker exec "$container" pg_isready -h 127.0.0.1 -U postgres -q; then
        break
    fi
    if [ "$attempt" -eq 30 ]; then
        echo 'PostgreSQL failed to become ready' >&2
        exit 1
    fi
    sleep 1
done

# One psql session means temporary snapshots survive across migrations.
{
    cat migrations/001_create_posts.sql
    cat <<'SQL'
INSERT INTO posts (title, slug, content, section)
SELECT 'legacy', 'legacy-' || section, 'preserve me', section
FROM unnest(ARRAY['tutorials', 'india-tech', 'jobs', 'news', 'meetups']) AS section;
CREATE TEMP TABLE legacy_snapshot AS SELECT * FROM posts;

-- The old schema must actually reject a modern key, reproducing the problem.
DO $$
BEGIN
    BEGIN
        INSERT INTO posts (title, slug, content, section)
        VALUES ('new', 'before-migration', 'body', 'fundamentals');
        RAISE EXCEPTION 'Expected the original section check to reject fundamentals';
    EXCEPTION WHEN check_violation THEN
        NULL;
    END;
END $$;
SQL
    cat migrations/002_align_post_sections.sql
    cat <<'SQL'
-- The migration must preserve every existing row, including its original key.
DO $$
BEGIN
    IF EXISTS (SELECT * FROM legacy_snapshot EXCEPT SELECT * FROM posts)
        OR (SELECT count(*) FROM posts) <> 5 THEN
        RAISE EXCEPTION 'Legacy rows were changed or removed';
    END IF;
END $$;

-- The seven keys currently offered by src/pages/admin.js must all be accepted.
INSERT INTO posts (title, slug, content, section)
SELECT 'current', 'current-' || section, 'body', section
FROM unnest(ARRAY['fundamentals', 'backend', 'systems', 'projects', 'now', 'meetups', 'announcements']) AS section;

-- A post can be edited to any of the current keys as well.
DO $$
DECLARE
    current_key text;
    violated_constraint text;
BEGIN
    FOREACH current_key IN ARRAY ARRAY['fundamentals', 'backend', 'systems', 'projects', 'now', 'meetups', 'announcements'] LOOP
        UPDATE posts SET section = current_key WHERE slug = 'current-meetups';
    END LOOP;
    BEGIN
        INSERT INTO posts (title, slug, content, section)
        VALUES ('invalid', 'invalid-section', 'body', 'unknown-section');
        RAISE EXCEPTION 'Unknown section was accepted';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS violated_constraint = CONSTRAINT_NAME;
        IF violated_constraint <> 'posts_section_check' THEN RAISE; END IF;
    END;
    BEGIN
        UPDATE posts SET section = 'unknown-section' WHERE slug = 'current-meetups';
        RAISE EXCEPTION 'Unknown section was accepted on update';
    EXCEPTION WHEN check_violation THEN
        GET STACKED DIAGNOSTICS violated_constraint = CONSTRAINT_NAME;
        IF violated_constraint <> 'posts_section_check' THEN RAISE; END IF;
    END;
END $$;
CREATE TEMP TABLE migrated_snapshot AS SELECT * FROM posts;
SQL
    # Applying 002 again should preserve the same rows and leave one check.
    cat migrations/002_align_post_sections.sql
    cat <<'SQL'
DO $$
BEGIN
    IF EXISTS (SELECT * FROM migrated_snapshot EXCEPT SELECT * FROM posts)
        OR (SELECT count(*) FROM posts) <> 12
        OR (SELECT count(*) FROM pg_constraint
            WHERE conrelid = 'posts'::regclass AND contype = 'c' AND conname = 'posts_section_check') <> 1 THEN
        RAISE EXCEPTION 'Migration re-run changed rows or duplicated the constraint';
    END IF;
END $$;
SQL
} | docker exec -i "$container" psql -X -v ON_ERROR_STOP=1 -U postgres -d postgres

echo 'Post section migration verified.'
