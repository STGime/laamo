-- The address a workspace's owner signs in with, so a helper can email its
-- owner: "Put in my calendar" sends the calendar invite there, and nowhere
-- else. The API keeps it up to date when the owner opens the app.

ALTER TABLE workspaces ADD COLUMN owner_email text
  CHECK (owner_email IS NULL OR length(owner_email) <= 320);
