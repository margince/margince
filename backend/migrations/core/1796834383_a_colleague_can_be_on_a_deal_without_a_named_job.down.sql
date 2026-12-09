-- An assignment still holding the role keeps it, because the foreign key
-- restricts the delete.
DELETE FROM record_role r
 WHERE r.key = 'deal_team' AND r.system
   AND NOT EXISTS (SELECT 1 FROM record_assignment a WHERE a.role_id = r.id);
