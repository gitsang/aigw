-- Matching priority defaults to the length of the rules expression, the same
-- default the API applies when priority is omitted. Rows still at 0 are seeded
-- from their rules expression (an empty catch-all keeps priority 0).

UPDATE routings SET priority = length(rules) WHERE priority = 0 AND rules <> '';
