-- The database role the crawl servers use (run this as the owner, with
-- the password from deploy/.env). It reads and writes the job data and what the
-- crawler's saves touch, and nothing about a person's profile, CVs, answers,
-- sign-in or tokens: a crawl server is the machine that talks to strangers' sites,
-- so it holds the least.
-- psql -v pw="'…'" -f crawler-role.sql
do $$ begin
  if not exists (select from pg_roles where rolname = 'crawler') then
    create role crawler login;
  end if;
end $$;
alter role crawler password :pw;

grant connect on database shortlisted to crawler;
grant usage on schema app, crawl, public to crawler;

-- Everything the crawler keeps.
grant select, insert, update, delete on all tables in schema crawl to crawler;
alter default privileges in schema crawl grant select, insert, update, delete on tables to crawler;

-- The job data, and the rows a job's arrival or deletion moves (saved jobs and applications are
-- re-keyed, never deleted, by the crawler's save; the enricher's AI calls are recorded).
grant select, insert, update, delete on app.jobs, app.employers, app.employer_months to crawler;
grant select, update on app.saved_jobs, app.applications, app.prepared_applications, app.job_reports to crawler;
grant select, insert on app.ai_calls to crawler;

-- Searching jobs by meaning: a job's save queues it for embedding (a trigger on app.jobs), and the
-- embed server's embedder reads the queue and writes the vectors.
grant select, insert, update, delete on app.job_vectors, app.job_embed_queue to crawler;

-- The framework's cache (the app boots with it); never sessions, the queue or the workflow tables.
grant select, insert, update, delete on public.cache, public.cache_locks to crawler;
