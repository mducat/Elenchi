-- 0062_pages.sql — a document of a private debate can be a page of the web, copied on the day it was added. What it says
-- later does not change the copy.
ALTER TABLE document DROP CONSTRAINT document_kind_check,
  ADD CONSTRAINT document_kind_check CHECK (kind IN ('PDF', 'DOCX', 'XLSX', 'CSV', 'TEXT', 'SITE')),
  ADD COLUMN url text;  -- where it was copied from
