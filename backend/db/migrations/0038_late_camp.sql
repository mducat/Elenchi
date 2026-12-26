-- 0038_late_camp.sql — a camp can join an exchange that was over, which goes on for it: it speaks first in each
-- round from there. One that joins while the exchange runs waits for its turn, so that nobody loses theirs.
ALTER TABLE llm_camp ADD COLUMN reopens boolean NOT NULL DEFAULT false;
