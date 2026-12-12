-- Local development only.
-- A deployment sets the role passwords from its secret store.
ALTER ROLE sbs_service PASSWORD :'service_password';
ALTER ROLE sbs_admin PASSWORD :'admin_password';
