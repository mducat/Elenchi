-- 0073_calculation_reading.sql — once the critiques are over, each camp says again what its answer is and what the calculation
-- shows for it. What it answered before stays beside it.
ALTER TABLE calculation_version ADD COLUMN first_answer text;  -- none until its author worded the answer again
ALTER TABLE calculation_step DROP CONSTRAINT calculation_step_step_check;
ALTER TABLE calculation_step ADD CONSTRAINT calculation_step_step_check CHECK (step IN ('SHARED', 'VERSION', 'CRITIQUE', 'REPLY', 'READING'));
