ALTER TABLE admins ADD COLUMN username TEXT;
UPDATE admins SET username = name WHERE username IS NULL OR username = '';
ALTER TABLE admins ALTER COLUMN username SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS admins_username_uidx ON admins (username);

ALTER TABLE admins ADD COLUMN password_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE admins ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
UPDATE admins SET display_name = name WHERE display_name = '';

ALTER TABLE admins DROP COLUMN IF EXISTS key_hash;
ALTER TABLE admins DROP COLUMN IF EXISTS name;
