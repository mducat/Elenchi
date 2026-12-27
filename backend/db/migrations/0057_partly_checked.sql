-- 0057_partly_checked.sql — a page can show one part of what a claim says happened, and nothing the other part.
ALTER TABLE fact_check DROP CONSTRAINT fact_check_verdict_check;
ALTER TABLE fact_check ADD CONSTRAINT fact_check_verdict_check CHECK (verdict IN ('CONFIRMED', 'PARTLY', 'CONTRADICTED', 'NOT_FOUND'));
