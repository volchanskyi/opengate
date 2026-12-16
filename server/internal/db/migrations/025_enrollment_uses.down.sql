-- Restores each token's counter from the number of its use rows, and drops the token's place.
ALTER TABLE enrollment_tokens DROP CONSTRAINT IF EXISTS enrollment_tokens_site_in_organization_fkey;
ALTER TABLE enrollment_tokens DROP CONSTRAINT IF EXISTS enrollment_tokens_organization_id_fkey;
ALTER TABLE enrollment_tokens DROP COLUMN IF EXISTS site_id;
ALTER TABLE enrollment_tokens DROP COLUMN IF EXISTS organization_id;

ALTER TABLE enrollment_tokens ADD COLUMN IF NOT EXISTS use_count INTEGER NOT NULL DEFAULT 0;

UPDATE enrollment_tokens t
   SET use_count = u.uses
  FROM (SELECT token_id, COUNT(*) AS uses FROM enrollment_uses GROUP BY token_id) u
 WHERE u.token_id = t.id;

DROP TABLE IF EXISTS enrollment_uses;
