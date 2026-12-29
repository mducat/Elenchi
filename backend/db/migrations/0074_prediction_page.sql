-- 0074_prediction_page.sql — somebody asks that the page of a sealed prediction be opened on its date. The worker opens it
-- once and they are told that the figure can be read. It gives no figure: a person still does.
ALTER TABLE prediction ADD COLUMN open_for uuid REFERENCES app_user(id); -- whoever asked; nobody unless they do
ALTER TABLE prediction ADD COLUMN opened_at timestamptz;                 -- the worker saw to it
