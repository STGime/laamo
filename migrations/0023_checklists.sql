-- Checklists: a second kind of list, for to-dos, shopping and anything you
-- tick off. Its rows are items ({"title": "…"} in data) that can be done.
-- A table list (what helpers save to) is unchanged.

ALTER TABLE lists ADD COLUMN kind text NOT NULL DEFAULT 'table'
  CHECK (kind IN ('table', 'checklist'));

-- done_at: when the item was ticked; null = still to do.
ALTER TABLE list_rows ADD COLUMN done_at timestamptz;
