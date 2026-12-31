#!/bin/sh
set -eu
psql -v ON_ERROR_STOP=1 --username postgres --dbname analytics <<'SQL'
\getenv pwd APP_PASSWORD
CREATE ROLE collector LOGIN PASSWORD :'pwd';
ALTER DATABASE analytics OWNER TO collector;
SQL
