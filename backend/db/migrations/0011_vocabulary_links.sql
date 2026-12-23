-- 0011_vocabulary_links.sql — links taken from the definitions of the dictionary, read
-- "term kind target": a hospital is USED_FOR treating, a teacher DOES teach, a car HAS an
-- engine, a bicycle LACKS one. Their target may be a concept or an action.

ALTER TABLE vocabulary_link DROP CONSTRAINT vocabulary_link_kind_check;
ALTER TABLE vocabulary_link ADD CONSTRAINT vocabulary_link_kind_check
  CHECK (kind IN ('BROADER', 'PART_OF', 'USED_FOR', 'DOES', 'CAUSES', 'MADE_OF', 'HAS', 'LACKS'));
