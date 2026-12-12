-- Alpha Sales is the Company of the development stack.
-- A deployment creates its Companies before the service starts.
INSERT INTO companies (id, name)
VALUES ('00000000-0000-4000-8000-000000000001', 'Alpha Sales')
ON CONFLICT DO NOTHING;
