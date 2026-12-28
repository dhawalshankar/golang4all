-- Keep 001 unchanged for databases that already applied it. PostgreSQL names
-- the inline CHECK from 001 posts_section_check; replace only that constraint.
BEGIN;

ALTER TABLE posts DROP CONSTRAINT IF EXISTS posts_section_check;
ALTER TABLE posts ADD CONSTRAINT posts_section_check CHECK (section IN (
    'fundamentals', 'backend', 'systems', 'projects', 'now', 'meetups', 'announcements',
    'tutorials', 'india-tech', 'jobs', 'news'
));

-- The old section keys remain valid intentionally; do not rewrite existing rows.
COMMIT;
