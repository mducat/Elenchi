-- 0076_reply_not_applied.sql — a model that agrees with a critique may fail to write the correction as a calculation takes it.
-- What it said is kept, and readers are told that the results do not count it. Whoever runs the debate can still make it.
ALTER TABLE calculation_critique ADD COLUMN not_applied boolean NOT NULL DEFAULT false;
