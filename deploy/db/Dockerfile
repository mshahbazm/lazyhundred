# The database: official Postgres 18 on Debian bookworm (why bookworm: compose.yml)
# plus pgvector, for searching jobs by meaning (app.job_vectors). The package comes
# from the PostgreSQL apt repository the image already uses, built for its version.
FROM postgres:18-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends "postgresql-${PG_MAJOR}-pgvector" \
 && rm -rf /var/lib/apt/lists/*
