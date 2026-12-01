ALTER TABLE platforms
ADD COLUMN domain_routes_json TEXT NOT NULL DEFAULT '[]';
