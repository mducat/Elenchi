-- 0084_calculation_sources.sql — before the camps start from a calculation, the values without a source that weigh the most on
-- its result are looked up online, once. What was found, or that nothing was, is kept with each value.
ALTER TABLE calculation_step DROP CONSTRAINT calculation_step_step_check;
ALTER TABLE calculation_step ADD CONSTRAINT calculation_step_step_check CHECK (step IN ('SHARED', 'SOURCE', 'VERSION', 'CRITIQUE', 'REPLY', 'UPDATE', 'READING'));
