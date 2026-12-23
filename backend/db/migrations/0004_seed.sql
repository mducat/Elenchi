-- 0004_seed.sql — initial value vocabulary (§7.4). Definitions are editable and versioned.
INSERT INTO value (id, name, domain, definition) VALUES
  ('00000000-0000-4000-8000-000000000001','climate','environment','Limiting climate change and its harms.'),
  ('00000000-0000-4000-8000-000000000002','equity','social','Fair distribution of costs and benefits across groups.'),
  ('00000000-0000-4000-8000-000000000003','freedom','political','Individual liberty and freedom from coercion.'),
  ('00000000-0000-4000-8000-000000000004','cost','economic','Economic cost and efficiency.'),
  ('00000000-0000-4000-8000-000000000005','energy_security','economic','Reliable and secure energy supply.'),
  ('00000000-0000-4000-8000-000000000006','local_autonomy','political','Decision-making power at local level.')
ON CONFLICT (name) DO NOTHING;
