-- 0053_ideas.sql — a page for each big idea that several debates talk about, which somebody opens. A page only gathers
-- what the debates say: the texts stay where they are, and who reads it only sees those of the debates they can read.
CREATE TABLE idea (
  id         uuid PRIMARY KEY,
  definition text NOT NULL DEFAULT '',  -- "": that of the dictionary, if it has one
  defined_by uuid REFERENCES app_user(id),
  defined_at timestamptz,
  created_by uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- What it is called. The first name is the title of the page, for those who can read it in a debate.
CREATE TABLE idea_name (
  id         uuid PRIMARY KEY,
  idea_id    uuid NOT NULL REFERENCES idea(id) ON DELETE CASCADE,
  name       text NOT NULL,
  created_by uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX idea_name_idx ON idea_name (lower(name));
CREATE INDEX idea_name_idea_idx ON idea_name (idea_id, created_at);

-- Expressions that come back in several debates, and that somebody does not want proposed any more.
CREATE TABLE dismissed_expression (
  id         uuid PRIMARY KEY,
  name       text NOT NULL,
  created_by uuid NOT NULL REFERENCES app_user(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX dismissed_expression_idx ON dismissed_expression (lower(name));
