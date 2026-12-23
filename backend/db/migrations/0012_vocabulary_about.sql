-- 0012_vocabulary_about.sql — a looser link of the dictionary: inflation is ABOUT prices.

ALTER TABLE vocabulary_link DROP CONSTRAINT vocabulary_link_kind_check;
ALTER TABLE vocabulary_link ADD CONSTRAINT vocabulary_link_kind_check
  CHECK (kind IN ('BROADER', 'PART_OF', 'USED_FOR', 'DOES', 'CAUSES', 'MADE_OF', 'HAS', 'LACKS', 'ABOUT'));
