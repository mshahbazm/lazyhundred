

CREATE SCHEMA app;

CREATE SCHEMA crawl;

CREATE FUNCTION app.job_countries(locations jsonb) RETURNS text[]
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN string_to_array(translate((jsonb_path_query_array(locations, '$[*]."addressCountry"?(@ like_regex "^[A-Z]{2}$")'::jsonpath))::text, '[]" '::text, ''::text), ','::text);

CREATE TABLE app.accounts (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    account_id text NOT NULL,
    provider_id text NOT NULL,
    access_token text,
    refresh_token text,
    id_token text,
    access_token_expires_at timestamp(3) with time zone,
    refresh_token_expires_at timestamp(3) with time zone,
    scope text,
    password text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.admin_log (
    id uuid DEFAULT uuidv7() NOT NULL,
    actor_id uuid,
    action text NOT NULL,
    target_kind text NOT NULL,
    target_id uuid NOT NULL,
    target_label text NOT NULL,
    before text,
    after text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.ai_calls (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid,
    plan text,
    purpose text NOT NULL,
    prompt_version integer NOT NULL,
    model text NOT NULL,
    attempt integer DEFAULT 1 NOT NULL,
    outcome text NOT NULL,
    input_tokens integer DEFAULT 0 NOT NULL,
    cached_input_tokens integer DEFAULT 0 NOT NULL,
    output_tokens integer DEFAULT 0 NOT NULL,
    reasoning_tokens integer DEFAULT 0 NOT NULL,
    cost_micro_usd integer,
    duration_ms integer NOT NULL,
    error text,
    meta jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.answers (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    question text NOT NULL,
    question_norm text NOT NULL,
    phrasings text[] DEFAULT '{}'::text[] NOT NULL,
    answer text NOT NULL,
    polished text,
    answer_type text DEFAULT 'text'::text NOT NULL,
    times_used integer DEFAULT 0 NOT NULL,
    last_used_at timestamp(3) with time zone,
    job_urls text[] DEFAULT '{}'::text[] NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    for_job_url text DEFAULT ''::text NOT NULL
);

CREATE TABLE app.application_events (
    id uuid DEFAULT uuidv7() NOT NULL,
    application_id uuid NOT NULL,
    status text NOT NULL,
    note text,
    at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.applications (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    job_id uuid,
    url text NOT NULL,
    url_key text NOT NULL,
    title text,
    company text,
    ats text,
    status text DEFAULT 'applied'::text NOT NULL,
    source text NOT NULL,
    resume_id uuid,
    cover_letter text,
    answers jsonb DEFAULT '[]'::jsonb NOT NULL,
    notes text,
    applied_at timestamp(3) with time zone,
    status_changed_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    job_key text NOT NULL
);

CREATE TABLE app.consents (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    scope text NOT NULL,
    wording_version text NOT NULL,
    granted_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    withdrawn_at timestamp(3) with time zone
);

CREATE TABLE app.data_key_usage (
    key_id uuid NOT NULL,
    day date NOT NULL,
    requests integer DEFAULT 0 NOT NULL,
    rows integer DEFAULT 0 NOT NULL
);

CREATE TABLE app.data_keys (
    id uuid DEFAULT uuidv7() NOT NULL,
    name text NOT NULL,
    key_hash text NOT NULL,
    key_prefix text NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp(3) with time zone,
    last_used_at timestamp(3) with time zone
);

CREATE TABLE app.employer_months (
    employer_id uuid NOT NULL,
    month date NOT NULL,
    opened integer NOT NULL,
    backlog integer NOT NULL,
    closed integer NOT NULL,
    open_at_end integer NOT NULL,
    median_days_open numeric(7,1),
    days_open_jobs integer NOT NULL,
    opened_by jsonb NOT NULL,
    open_by jsonb NOT NULL,
    built_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.employers (
    id uuid DEFAULT uuidv7() NOT NULL,
    name text NOT NULL,
    website text,
    logo_url text,
    kind text DEFAULT 'unknown'::text NOT NULL,
    industry text,
    hq_country text,
    size text,
    focus_categories text[] DEFAULT '{}'::text[] NOT NULL,
    hires_from text[] DEFAULT '{}'::text[] NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    hq_city text,
    logo_source text,
    description text,
    links jsonb DEFAULT '{}'::jsonb NOT NULL,
    founded_year smallint,
    employee_count integer,
    address jsonb,
    size_source text,
    homepage_read_at timestamp(3) with time zone,
    homepage_error text,
    open_jobs integer DEFAULT 0 NOT NULL,
    new_jobs_30d integer DEFAULT 0 NOT NULL,
    remote_percent smallint,
    pay_min numeric(12,2),
    pay_max numeric(12,2),
    pay_currency text,
    pay_unit text,
    ats_sources text[] DEFAULT '{}'::text[] NOT NULL,
    facts_at timestamp(3) with time zone,
    industry_at timestamp(3) with time zone,
    industry_key text,
    industry_failures smallint DEFAULT 0 NOT NULL,
    industry_error text,
    duplicate_percent smallint
);

CREATE TABLE app.files (
    key text NOT NULL,
    bytes bytea NOT NULL,
    content_type text NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.job_matches (
    user_id uuid NOT NULL,
    job_id uuid NOT NULL,
    method text NOT NULL,
    score real NOT NULL,
    verdict text,
    model text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.job_reports (
    id uuid DEFAULT uuidv7() NOT NULL,
    job_id uuid NOT NULL,
    user_id uuid,
    reason text NOT NULL,
    note text,
    resolved_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.jobs (
    id uuid DEFAULT uuidv7() NOT NULL,
    feed_id uuid NOT NULL,
    identifier text NOT NULL,
    employer_id uuid,
    hiring_for text,
    fingerprint text,
    title text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    language text,
    url text NOT NULL,
    apply_url text,
    date_posted timestamp(3) with time zone,
    valid_through timestamp(3) with time zone,
    employment_type text[] DEFAULT '{}'::text[] NOT NULL,
    salary_min numeric(12,2),
    salary_max numeric(12,2),
    salary_currency text,
    salary_unit text,
    workplace_type text,
    category text,
    seniority text,
    applicant_locations text[] DEFAULT '{}'::text[] NOT NULL,
    locations jsonb DEFAULT '[]'::jsonb NOT NULL,
    work_hours text,
    department text,
    industry text,
    skills text[] DEFAULT '{}'::text[] NOT NULL,
    search tsvector GENERATED ALWAYS AS ((setweight(to_tsvector('simple'::regconfig, COALESCE(title, ''::text)), 'A'::"char") || setweight(to_tsvector('simple'::regconfig, COALESCE(description, ''::text)), 'B'::"char"))) STORED,
    status text DEFAULT 'open'::text NOT NULL,
    first_seen_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    last_seen_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    missed_checks integer DEFAULT 0 NOT NULL,
    closed_at timestamp(3) with time zone,
    content_hash text NOT NULL,
    embedded_hash text,
    embed_attempts integer DEFAULT 0 NOT NULL,
    embed_error text,
    embed_next_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    visa_sponsorship text,
    experience_years smallint,
    education_level text,
    listing_hash text,
    stated jsonb,
    repost_of uuid,
    pre_existing boolean,
    reopened_at timestamp(3) with time zone
)
WITH (autovacuum_vacuum_scale_factor='0.02', autovacuum_vacuum_insert_scale_factor='0.05', autovacuum_analyze_scale_factor='0.02');

CREATE TABLE app.jwks (
    id uuid DEFAULT uuidv7() NOT NULL,
    public_key text NOT NULL,
    private_key text NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    expires_at timestamp(3) with time zone,
    alg text,
    crv text
);

CREATE TABLE app.oauth_access_tokens (
    id uuid DEFAULT uuidv7() NOT NULL,
    token text,
    client_id text NOT NULL,
    session_id uuid,
    user_id uuid,
    reference_id text,
    authorization_code_id text,
    resources text[],
    requested_user_info_claims text[],
    refresh_id uuid,
    expires_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now(),
    revoked timestamp(3) with time zone,
    confirmation jsonb,
    scopes text[] NOT NULL
);

CREATE TABLE app.oauth_client_assertions (
    id text NOT NULL,
    expires_at timestamp(3) with time zone NOT NULL
);

CREATE TABLE app.oauth_client_resources (
    id uuid DEFAULT uuidv7() NOT NULL,
    client_id text NOT NULL,
    resource_id text NOT NULL,
    metadata jsonb,
    created_at timestamp(3) with time zone DEFAULT now()
);

CREATE TABLE app.oauth_clients (
    id uuid DEFAULT uuidv7() NOT NULL,
    client_id text NOT NULL,
    client_secret text,
    client_discovery_id text,
    disabled boolean,
    skip_consent boolean,
    enable_end_session boolean,
    subject_type text,
    scopes text[],
    client_credentials_scopes text[],
    user_id uuid,
    created_at timestamp(3) with time zone DEFAULT now(),
    updated_at timestamp(3) with time zone,
    name text,
    uri text,
    icon text,
    contacts text[],
    tos text,
    policy text,
    software_id text,
    software_version text,
    software_statement text,
    redirect_uris text[] NOT NULL,
    post_logout_redirect_uris text[],
    backchannel_logout_uri text,
    backchannel_logout_session_required boolean,
    token_endpoint_auth_method text,
    application_type text,
    jwks text,
    jwks_uri text,
    grant_types text[],
    response_types text[],
    require_pkce boolean,
    dpop_bound_access_tokens boolean,
    reference_id text,
    metadata jsonb,
    allowed_at timestamp(3) with time zone
);

CREATE TABLE app.oauth_consents (
    id uuid DEFAULT uuidv7() NOT NULL,
    client_id text NOT NULL,
    user_id uuid,
    reference_id text,
    resources text[],
    requested_user_info_claims text[],
    scopes text[] NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now(),
    updated_at timestamp(3) with time zone,
    last_used_at timestamp(3) with time zone
);

CREATE TABLE app.oauth_refresh_tokens (
    id uuid DEFAULT uuidv7() NOT NULL,
    token text NOT NULL,
    client_id text NOT NULL,
    session_id uuid,
    user_id uuid NOT NULL,
    reference_id text,
    authorization_code_id text,
    resources text[],
    requested_user_info_claims text[],
    expires_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now(),
    revoked timestamp(3) with time zone,
    rotated_at timestamp(3) with time zone,
    rotation_replay_response text,
    rotation_replay_expires_at timestamp(3) with time zone,
    auth_time timestamp(3) with time zone,
    confirmation jsonb,
    scopes text[] NOT NULL
);

CREATE TABLE app.oauth_resources (
    id uuid DEFAULT uuidv7() NOT NULL,
    identifier text NOT NULL,
    name text NOT NULL,
    access_token_ttl integer,
    refresh_token_ttl integer,
    signing_algorithm text,
    signing_key_id text,
    allowed_scopes text[],
    custom_claims jsonb,
    dpop_bound_access_tokens_required boolean,
    disabled boolean,
    created_at timestamp(3) with time zone DEFAULT now(),
    updated_at timestamp(3) with time zone,
    policy_version integer,
    metadata jsonb
);

CREATE TABLE app.pending_questions (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    question text NOT NULL,
    question_norm text NOT NULL,
    field_context text,
    job_url text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    type text,
    options text[]
);

CREATE TABLE app.prepared_applications (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    job_id uuid NOT NULL,
    employer_id uuid,
    url text NOT NULL,
    ats text,
    title text,
    company text,
    status text DEFAULT 'preparing'::text NOT NULL,
    reason text,
    form_source text DEFAULT 'none'::text NOT NULL,
    questions jsonb DEFAULT '[]'::jsonb NOT NULL,
    answers jsonb DEFAULT '[]'::jsonb NOT NULL,
    gaps smallint DEFAULT 0 NOT NULL,
    resume_id uuid,
    cover_letter text,
    prepared_by text,
    application_id uuid,
    form_read_at timestamp(3) with time zone,
    queued_at timestamp(3) with time zone,
    started_at timestamp(3) with time zone,
    finished_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.profile_pages (
    user_id uuid NOT NULL,
    handle text NOT NULL,
    published boolean DEFAULT false NOT NULL,
    show jsonb DEFAULT '{}'::jsonb NOT NULL,
    template text,
    published_at timestamp(3) with time zone,
    views integer DEFAULT 0 NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    CONSTRAINT profile_pages_handle_format CHECK (((handle ~ '^[a-z0-9]+(-[a-z0-9]+)*$'::text) AND ((length(handle) >= 3) AND (length(handle) <= 40))))
);

CREATE TABLE app.profiles (
    user_id uuid NOT NULL,
    data jsonb NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    headline text,
    country text,
    city text,
    timezone text,
    years_experience real,
    english_level text,
    languages text[] DEFAULT '{}'::text[] NOT NULL,
    skills text[] DEFAULT '{}'::text[] NOT NULL,
    categories text[] DEFAULT '{}'::text[] NOT NULL,
    job_types text[] DEFAULT '{}'::text[] NOT NULL,
    pay_hourly numeric(12,2),
    pay_monthly numeric(12,2),
    pay_currency text,
    available_in_days integer,
    open_to_work boolean DEFAULT true NOT NULL,
    search_text text DEFAULT ''::text NOT NULL,
    search tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, search_text)) STORED,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.resumes (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    label text NOT NULL,
    source text NOT NULL,
    file_key text,
    file_name text,
    size_bytes integer,
    text text,
    text_redacted text,
    content jsonb,
    job_id uuid,
    template_id text,
    tags text[] DEFAULT '{}'::text[] NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    status text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.saved_jobs (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    job_id uuid,
    url text NOT NULL,
    url_key text NOT NULL,
    title text,
    company text,
    status text DEFAULT 'saved'::text NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    job_key text NOT NULL
);

CREATE TABLE app.sessions (
    id uuid DEFAULT uuidv7() NOT NULL,
    user_id uuid NOT NULL,
    token text NOT NULL,
    expires_at timestamp(3) with time zone NOT NULL,
    ip_address text,
    user_agent text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE app.users (
    id uuid DEFAULT uuidv7() NOT NULL,
    name text NOT NULL,
    email text NOT NULL,
    email_verified boolean DEFAULT false NOT NULL,
    image text,
    plan text DEFAULT 'free'::text NOT NULL,
    locale text,
    settings jsonb DEFAULT '{}'::jsonb NOT NULL,
    last_seen_at timestamp(3) with time zone,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    plan_started_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    plan_expires_at timestamp(3) with time zone,
    role text DEFAULT 'user'::text NOT NULL
);

CREATE TABLE app.verifications (
    id uuid DEFAULT uuidv7() NOT NULL,
    identifier text NOT NULL,
    value text NOT NULL,
    expires_at timestamp(3) with time zone NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE crawl.audit_results (
    id uuid DEFAULT uuidv7() NOT NULL,
    run_id uuid NOT NULL,
    source text NOT NULL,
    feed_id uuid NOT NULL,
    job_id uuid NOT NULL,
    sample text NOT NULL,
    verdict text NOT NULL,
    fields text[] DEFAULT '{}'::text[] NOT NULL,
    detail jsonb NOT NULL,
    checked_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE crawl.audit_runs (
    id uuid DEFAULT uuidv7() NOT NULL,
    day date NOT NULL,
    "only" text[],
    started_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    finished_at timestamp(3) with time zone,
    jobs integer DEFAULT 0 NOT NULL,
    checked integer DEFAULT 0 NOT NULL,
    requests integer DEFAULT 0 NOT NULL,
    cut boolean DEFAULT false NOT NULL
);

CREATE TABLE crawl.discover_state (
    job text CONSTRAINT discover_state_job_not_null1 NOT NULL,
    cursor jsonb,
    next_run_at timestamp(3) with time zone CONSTRAINT discover_state_next_run_at_not_null1 NOT NULL,
    last_started_at timestamp(3) with time zone,
    last_finished_at timestamp(3) with time zone,
    last_found integer,
    last_new integer,
    last_error text,
    note text,
    waiting_for text,
    failures integer DEFAULT 0 CONSTRAINT discover_state_failures_not_null1 NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() CONSTRAINT discover_state_created_at_not_null1 NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() CONSTRAINT discover_state_updated_at_not_null1 NOT NULL
);

CREATE TABLE crawl.employer_joins (
    id uuid DEFAULT uuidv7() NOT NULL,
    kind text NOT NULL,
    feed_id uuid,
    employer_id uuid NOT NULL,
    other_id uuid,
    evidence text,
    board_name text,
    employer_name text,
    reason text NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE crawl.employer_merges (
    id uuid DEFAULT uuidv7() NOT NULL,
    from_id uuid NOT NULL,
    into_id uuid NOT NULL,
    website text,
    reason text NOT NULL,
    from_employer jsonb NOT NULL,
    feed_ids uuid[] NOT NULL,
    site_ids uuid[] NOT NULL,
    application_ids uuid[] NOT NULL,
    jobs integer NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE crawl.feeds (
    id uuid DEFAULT uuidv7() NOT NULL,
    source text NOT NULL,
    slug text NOT NULL,
    employer_id uuid,
    name text,
    status text DEFAULT 'active'::text NOT NULL,
    interval_minutes integer,
    next_check_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    last_checked_at timestamp(3) with time zone,
    last_changed_at timestamp(3) with time zone,
    failures integer DEFAULT 0 NOT NULL,
    last_error text,
    found_via text DEFAULT 'seed'::text NOT NULL,
    open_jobs integer DEFAULT 0 NOT NULL,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    last_ok_at timestamp(3) with time zone,
    list_etag text,
    catching_up boolean DEFAULT false NOT NULL
)
WITH (autovacuum_vacuum_scale_factor='0.05', autovacuum_analyze_scale_factor='0.05');

CREATE TABLE crawl.month_builds (
    month date NOT NULL,
    employers integer NOT NULL,
    built_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

CREATE TABLE crawl.sites (
    id uuid DEFAULT uuidv7() NOT NULL,
    domain text NOT NULL,
    employer_id uuid,
    checked_at timestamp(3) with time zone NOT NULL,
    careers_url text,
    found text[] DEFAULT '{}'::text[] NOT NULL,
    pages integer DEFAULT 0 NOT NULL,
    error text,
    created_at timestamp(3) with time zone DEFAULT now() NOT NULL,
    updated_at timestamp(3) with time zone DEFAULT now() NOT NULL
);

ALTER TABLE ONLY app.accounts
    ADD CONSTRAINT accounts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.admin_log
    ADD CONSTRAINT admin_log_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.ai_calls
    ADD CONSTRAINT ai_calls_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.answers
    ADD CONSTRAINT answers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.application_events
    ADD CONSTRAINT application_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.applications
    ADD CONSTRAINT applications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.consents
    ADD CONSTRAINT consents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.data_key_usage
    ADD CONSTRAINT data_key_usage_key_id_day_pk PRIMARY KEY (key_id, day);

ALTER TABLE ONLY app.data_keys
    ADD CONSTRAINT data_keys_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.employer_months
    ADD CONSTRAINT employer_months_employer_id_month_pk PRIMARY KEY (employer_id, month);

ALTER TABLE ONLY app.employers
    ADD CONSTRAINT employers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.files
    ADD CONSTRAINT files_pkey PRIMARY KEY (key);

ALTER TABLE ONLY app.job_matches
    ADD CONSTRAINT job_matches_user_id_job_id_method_pk PRIMARY KEY (user_id, job_id, method);

ALTER TABLE ONLY app.job_reports
    ADD CONSTRAINT job_reports_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.jobs
    ADD CONSTRAINT jobs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.jwks
    ADD CONSTRAINT jwks_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_token_unique UNIQUE (token);

ALTER TABLE ONLY app.oauth_client_assertions
    ADD CONSTRAINT oauth_client_assertions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_client_resources
    ADD CONSTRAINT oauth_client_resources_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_clients
    ADD CONSTRAINT oauth_clients_client_id_unique UNIQUE (client_id);

ALTER TABLE ONLY app.oauth_clients
    ADD CONSTRAINT oauth_clients_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_consents
    ADD CONSTRAINT oauth_consents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_refresh_tokens
    ADD CONSTRAINT oauth_refresh_tokens_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.oauth_refresh_tokens
    ADD CONSTRAINT oauth_refresh_tokens_token_unique UNIQUE (token);

ALTER TABLE ONLY app.oauth_resources
    ADD CONSTRAINT oauth_resources_identifier_unique UNIQUE (identifier);

ALTER TABLE ONLY app.oauth_resources
    ADD CONSTRAINT oauth_resources_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.pending_questions
    ADD CONSTRAINT pending_questions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.profile_pages
    ADD CONSTRAINT profile_pages_handle_unique UNIQUE (handle);

ALTER TABLE ONLY app.profile_pages
    ADD CONSTRAINT profile_pages_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY app.profiles
    ADD CONSTRAINT profiles_pkey PRIMARY KEY (user_id);

ALTER TABLE ONLY app.resumes
    ADD CONSTRAINT resumes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.saved_jobs
    ADD CONSTRAINT saved_jobs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.sessions
    ADD CONSTRAINT sessions_token_unique UNIQUE (token);

ALTER TABLE ONLY app.users
    ADD CONSTRAINT users_email_unique UNIQUE (email);

ALTER TABLE ONLY app.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY app.verifications
    ADD CONSTRAINT verifications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.audit_results
    ADD CONSTRAINT audit_results_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.audit_runs
    ADD CONSTRAINT audit_runs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.discover_state
    ADD CONSTRAINT discover_state_pkey PRIMARY KEY (job);

ALTER TABLE ONLY crawl.employer_joins
    ADD CONSTRAINT employer_joins_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.employer_merges
    ADD CONSTRAINT employer_merges_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.feeds
    ADD CONSTRAINT feeds_pkey PRIMARY KEY (id);

ALTER TABLE ONLY crawl.month_builds
    ADD CONSTRAINT month_builds_pkey PRIMARY KEY (month);

ALTER TABLE ONLY crawl.sites
    ADD CONSTRAINT sites_pkey PRIMARY KEY (id);

CREATE UNIQUE INDEX accounts_provider_account_key ON app.accounts USING btree (provider_id, account_id);

CREATE INDEX accounts_user_idx ON app.accounts USING btree (user_id);

CREATE INDEX admin_log_created_idx ON app.admin_log USING btree (created_at, id);

CREATE INDEX admin_log_target_idx ON app.admin_log USING btree (target_id, created_at);

CREATE INDEX ai_calls_purpose_idx ON app.ai_calls USING btree (purpose, created_at);

CREATE INDEX ai_calls_user_idx ON app.ai_calls USING btree (user_id, created_at);

CREATE UNIQUE INDEX answers_user_question_key ON app.answers USING btree (user_id, question_norm, for_job_url);

CREATE INDEX application_events_application_idx ON app.application_events USING btree (application_id, at);

CREATE INDEX applications_job_idx ON app.applications USING btree (job_id);

CREATE INDEX applications_user_auto_idx ON app.applications USING btree (user_id, applied_at) WHERE (source = 'auto'::text);

CREATE UNIQUE INDEX applications_user_job_key ON app.applications USING btree (user_id, job_key);

CREATE INDEX applications_user_status_idx ON app.applications USING btree (user_id, status);

CREATE INDEX applications_user_url_key_idx ON app.applications USING btree (user_id, url_key);

CREATE UNIQUE INDEX consents_one_open_key ON app.consents USING btree (user_id, scope) WHERE (withdrawn_at IS NULL);

CREATE INDEX consents_user_scope_idx ON app.consents USING btree (user_id, scope);

CREATE UNIQUE INDEX data_keys_key_hash_key ON app.data_keys USING btree (key_hash);

CREATE INDEX employer_months_month_idx ON app.employer_months USING btree (month);

CREATE INDEX employers_changed_idx ON app.employers USING btree (GREATEST(updated_at, facts_at, homepage_read_at, industry_at), id);

CREATE INDEX employers_created_idx ON app.employers USING btree (created_at, id);

CREATE INDEX employers_facts_at_idx ON app.employers USING btree (facts_at);

CREATE INDEX employers_industry_idx ON app.employers USING btree (industry);

CREATE INDEX employers_kind_idx ON app.employers USING btree (kind);

CREATE INDEX employers_open_jobs_idx ON app.employers USING btree (open_jobs, id);

CREATE UNIQUE INDEX employers_website_key ON app.employers USING btree (website);

CREATE INDEX job_matches_job_idx ON app.job_matches USING btree (job_id);

CREATE UNIQUE INDEX job_reports_job_user_key ON app.job_reports USING btree (job_id, user_id);

CREATE INDEX job_reports_open_idx ON app.job_reports USING btree (job_id) WHERE (resolved_at IS NULL);

CREATE INDEX jobs_applicant_locations_idx ON app.jobs USING gin (applicant_locations);

CREATE INDEX jobs_apply_url_key_expr_idx ON app.jobs USING btree ((((lower((regexp_match(apply_url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[1]) || regexp_replace((regexp_match(apply_url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[2], '/+$'::text, ''::text)) || COALESCE(((('?'::text || lower((regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(gh_jid|ashby_jid)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(gh_jid|ashby_jid)=([^&]*)'::text, 'i'::text))[2]),
CASE
    WHEN ((lower((regexp_match(apply_url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[1]) ~ '(^|\.)greenhouse\.io$'::text) AND ((regexp_match(apply_url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[2] ~ '^/embed/'::text)) THEN ((('?'::text || lower((regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(token)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(token)=([^&]*)'::text, 'i'::text))[2])
    ELSE NULL::text
END, ((('?'::text || lower((regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(jobid|job_id|jid|id|reqid|req_id|requisitionid|postingid|positionid)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(apply_url, '^[^#?]*\?([^#]*)'::text))[1]), '&(jobid|job_id|jid|id|reqid|req_id|requisitionid|postingid|positionid)=([^&]*)'::text, 'i'::text))[2]), ''::text))));

CREATE INDEX jobs_changed_idx ON app.jobs USING btree (GREATEST(updated_at, closed_at, reopened_at), id);

CREATE INDEX jobs_closed_changed_idx ON app.jobs USING btree (GREATEST(updated_at, closed_at, reopened_at), id) WHERE (status = 'closed'::text);

CREATE INDEX jobs_closed_fingerprint_idx ON app.jobs USING btree (fingerprint) WHERE (status = 'closed'::text);

CREATE INDEX jobs_closed_idx ON app.jobs USING btree (closed_at) WHERE (status = 'closed'::text);

CREATE INDEX jobs_countries_idx ON app.jobs USING gin (app.job_countries(locations)) WHERE (status = 'open'::text);

CREATE INDEX jobs_embed_queue_idx ON app.jobs USING btree (embed_next_at) WHERE (embedded_hash IS DISTINCT FROM content_hash);

CREATE INDEX jobs_employer_idx ON app.jobs USING btree (employer_id);

CREATE UNIQUE INDEX jobs_feed_identifier_key ON app.jobs USING btree (feed_id, identifier);

CREATE INDEX jobs_listing_idx ON app.jobs USING btree (category, first_seen_at, id) WHERE (status = 'open'::text);

CREATE INDEX jobs_newest_idx ON app.jobs USING btree (first_seen_at, id) WHERE (status = 'open'::text);

CREATE INDEX jobs_open_by_feed_idx ON app.jobs USING btree (feed_id) WHERE (status = 'open'::text);

CREATE INDEX jobs_open_fingerprint_idx ON app.jobs USING btree (fingerprint) WHERE (status = 'open'::text);

CREATE INDEX jobs_open_identifier_idx ON app.jobs USING btree (identifier) WHERE (status = 'open'::text);

CREATE INDEX jobs_posted_idx ON app.jobs USING btree (COALESCE(date_posted, first_seen_at), id) WHERE (status = 'open'::text);

CREATE INDEX jobs_salary_idx ON app.jobs USING btree (salary_unit, COALESCE(salary_max, salary_min)) WHERE (status = 'open'::text);

CREATE INDEX jobs_search_idx ON app.jobs USING gin (search);

CREATE INDEX jobs_title_words_idx ON app.jobs USING gin (to_tsvector('simple'::regconfig, title)) WHERE (status = 'open'::text);

CREATE INDEX jobs_url_key_expr_idx ON app.jobs USING btree ((((lower((regexp_match(url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[1]) || regexp_replace((regexp_match(url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[2], '/+$'::text, ''::text)) || COALESCE(((('?'::text || lower((regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(gh_jid|ashby_jid)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(gh_jid|ashby_jid)=([^&]*)'::text, 'i'::text))[2]),
CASE
    WHEN ((lower((regexp_match(url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[1]) ~ '(^|\.)greenhouse\.io$'::text) AND ((regexp_match(url, '^[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^/?#@]*@)?([^/?#:]+)(?::[0-9]*)?([^?#]*)'::text))[2] ~ '^/embed/'::text)) THEN ((('?'::text || lower((regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(token)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(token)=([^&]*)'::text, 'i'::text))[2])
    ELSE NULL::text
END, ((('?'::text || lower((regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(jobid|job_id|jid|id|reqid|req_id|requisitionid|postingid|positionid)=([^&]*)'::text, 'i'::text))[1])) || '='::text) || (regexp_match(('&'::text || (regexp_match(url, '^[^#?]*\?([^#]*)'::text))[1]), '&(jobid|job_id|jid|id|reqid|req_id|requisitionid|postingid|positionid)=([^&]*)'::text, 'i'::text))[2]), ''::text))));

CREATE INDEX oauth_access_tokens_code_idx ON app.oauth_access_tokens USING btree (authorization_code_id);

CREATE INDEX oauth_access_tokens_refresh_idx ON app.oauth_access_tokens USING btree (refresh_id);

CREATE INDEX oauth_access_tokens_session_idx ON app.oauth_access_tokens USING btree (session_id);

CREATE INDEX oauth_access_tokens_user_client_idx ON app.oauth_access_tokens USING btree (user_id, client_id);

CREATE UNIQUE INDEX oauth_client_resources_client_resource_idx ON app.oauth_client_resources USING btree (client_id, resource_id);

CREATE INDEX oauth_client_resources_resource_idx ON app.oauth_client_resources USING btree (resource_id);

CREATE INDEX oauth_clients_user_idx ON app.oauth_clients USING btree (user_id);

CREATE INDEX oauth_consents_client_idx ON app.oauth_consents USING btree (client_id);

CREATE UNIQUE INDEX oauth_consents_user_client_key ON app.oauth_consents USING btree (user_id, client_id);

CREATE INDEX oauth_refresh_tokens_code_idx ON app.oauth_refresh_tokens USING btree (authorization_code_id);

CREATE INDEX oauth_refresh_tokens_session_idx ON app.oauth_refresh_tokens USING btree (session_id);

CREATE INDEX oauth_refresh_tokens_user_client_idx ON app.oauth_refresh_tokens USING btree (user_id, client_id);

CREATE UNIQUE INDEX pending_questions_user_question_key ON app.pending_questions USING btree (user_id, question_norm);

CREATE INDEX prepared_applications_application_idx ON app.prepared_applications USING btree (application_id);

CREATE INDEX prepared_applications_job_idx ON app.prepared_applications USING btree (job_id);

CREATE INDEX prepared_applications_resume_idx ON app.prepared_applications USING btree (resume_id);

CREATE INDEX prepared_applications_user_employer_idx ON app.prepared_applications USING btree (user_id, employer_id, queued_at);

CREATE UNIQUE INDEX prepared_applications_user_job_key ON app.prepared_applications USING btree (user_id, job_id);

CREATE INDEX prepared_applications_user_status_idx ON app.prepared_applications USING btree (user_id, status, queued_at);

CREATE INDEX profiles_categories_idx ON app.profiles USING gin (categories);

CREATE INDEX profiles_country_idx ON app.profiles USING btree (country);

CREATE INDEX profiles_languages_idx ON app.profiles USING gin (languages);

CREATE INDEX profiles_search_idx ON app.profiles USING gin (search);

CREATE INDEX profiles_skills_idx ON app.profiles USING gin (skills);

CREATE INDEX resumes_job_idx ON app.resumes USING btree (job_id);

CREATE UNIQUE INDEX resumes_one_default_key ON app.resumes USING btree (user_id) WHERE is_default;

CREATE INDEX resumes_user_idx ON app.resumes USING btree (user_id);

CREATE INDEX saved_jobs_job_idx ON app.saved_jobs USING btree (job_id);

CREATE UNIQUE INDEX saved_jobs_user_job_key ON app.saved_jobs USING btree (user_id, job_key);

CREATE INDEX saved_jobs_user_url_key_idx ON app.saved_jobs USING btree (user_id, url_key);

CREATE INDEX sessions_user_idx ON app.sessions USING btree (user_id);

CREATE INDEX users_created_idx ON app.users USING btree (created_at, id);

CREATE INDEX verifications_identifier_idx ON app.verifications USING btree (identifier);

CREATE UNIQUE INDEX audit_results_run_job_key ON crawl.audit_results USING btree (run_id, job_id);

CREATE INDEX audit_results_source_run_idx ON crawl.audit_results USING btree (source, run_id);

CREATE INDEX audit_runs_day_idx ON crawl.audit_runs USING btree (day);

CREATE INDEX employer_joins_employer_idx ON crawl.employer_joins USING btree (employer_id);

CREATE INDEX employer_joins_feed_idx ON crawl.employer_joins USING btree (feed_id);

CREATE INDEX employer_joins_other_idx ON crawl.employer_joins USING btree (other_id);

CREATE INDEX employer_merges_from_idx ON crawl.employer_merges USING btree (from_id);

CREATE INDEX employer_merges_into_idx ON crawl.employer_merges USING btree (into_id);

CREATE INDEX feeds_due_idx ON crawl.feeds USING btree (next_check_at) WHERE (status <> 'dead'::text);

CREATE INDEX feeds_employer_idx ON crawl.feeds USING btree (employer_id);

CREATE INDEX feeds_source_lower_slug_idx ON crawl.feeds USING btree (source, lower(slug));

CREATE UNIQUE INDEX feeds_source_lower_slug_key ON crawl.feeds USING btree (source, lower(slug)) WHERE (source <> ALL (ARRAY['workday'::text, 'oracle'::text]));

CREATE UNIQUE INDEX feeds_source_slug_key ON crawl.feeds USING btree (source, slug);

CREATE INDEX sites_checked_idx ON crawl.sites USING btree (checked_at);

CREATE UNIQUE INDEX sites_domain_key ON crawl.sites USING btree (domain);

CREATE INDEX sites_employer_idx ON crawl.sites USING btree (employer_id);

CREATE STATISTICS app.jobs_countries_stats ON app.job_countries(locations) FROM app.jobs;

ALTER TABLE ONLY app.accounts
    ADD CONSTRAINT accounts_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.admin_log
    ADD CONSTRAINT admin_log_actor_id_users_id_fk FOREIGN KEY (actor_id) REFERENCES app.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.ai_calls
    ADD CONSTRAINT ai_calls_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.answers
    ADD CONSTRAINT answers_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.application_events
    ADD CONSTRAINT application_events_application_id_applications_id_fk FOREIGN KEY (application_id) REFERENCES app.applications(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.applications
    ADD CONSTRAINT applications_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.applications
    ADD CONSTRAINT applications_resume_id_resumes_id_fk FOREIGN KEY (resume_id) REFERENCES app.resumes(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.applications
    ADD CONSTRAINT applications_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.consents
    ADD CONSTRAINT consents_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.data_key_usage
    ADD CONSTRAINT data_key_usage_key_id_data_keys_id_fk FOREIGN KEY (key_id) REFERENCES app.data_keys(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.employer_months
    ADD CONSTRAINT employer_months_employer_id_employers_id_fk FOREIGN KEY (employer_id) REFERENCES app.employers(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.job_matches
    ADD CONSTRAINT job_matches_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.job_matches
    ADD CONSTRAINT job_matches_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.job_reports
    ADD CONSTRAINT job_reports_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.job_reports
    ADD CONSTRAINT job_reports_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.jobs
    ADD CONSTRAINT jobs_employer_id_employers_id_fk FOREIGN KEY (employer_id) REFERENCES app.employers(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.jobs
    ADD CONSTRAINT jobs_feed_id_feeds_id_fk FOREIGN KEY (feed_id) REFERENCES crawl.feeds(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_client_id_oauth_clients_client_id_fk FOREIGN KEY (client_id) REFERENCES app.oauth_clients(client_id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_refresh_id_oauth_refresh_tokens_id_fk FOREIGN KEY (refresh_id) REFERENCES app.oauth_refresh_tokens(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_session_id_sessions_id_fk FOREIGN KEY (session_id) REFERENCES app.sessions(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.oauth_access_tokens
    ADD CONSTRAINT oauth_access_tokens_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_client_resources
    ADD CONSTRAINT oauth_client_resources_client_id_oauth_clients_client_id_fk FOREIGN KEY (client_id) REFERENCES app.oauth_clients(client_id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_client_resources
    ADD CONSTRAINT oauth_client_resources_resource_id_oauth_resources_identifier_f FOREIGN KEY (resource_id) REFERENCES app.oauth_resources(identifier) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_clients
    ADD CONSTRAINT oauth_clients_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_consents
    ADD CONSTRAINT oauth_consents_client_id_oauth_clients_client_id_fk FOREIGN KEY (client_id) REFERENCES app.oauth_clients(client_id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_consents
    ADD CONSTRAINT oauth_consents_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_refresh_tokens
    ADD CONSTRAINT oauth_refresh_tokens_client_id_oauth_clients_client_id_fk FOREIGN KEY (client_id) REFERENCES app.oauth_clients(client_id) ON DELETE CASCADE;

ALTER TABLE ONLY app.oauth_refresh_tokens
    ADD CONSTRAINT oauth_refresh_tokens_session_id_sessions_id_fk FOREIGN KEY (session_id) REFERENCES app.sessions(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.oauth_refresh_tokens
    ADD CONSTRAINT oauth_refresh_tokens_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.pending_questions
    ADD CONSTRAINT pending_questions_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_application_id_applications_id_fk FOREIGN KEY (application_id) REFERENCES app.applications(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_employer_id_employers_id_fk FOREIGN KEY (employer_id) REFERENCES app.employers(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_resume_id_resumes_id_fk FOREIGN KEY (resume_id) REFERENCES app.resumes(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.prepared_applications
    ADD CONSTRAINT prepared_applications_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.profile_pages
    ADD CONSTRAINT profile_pages_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.profiles
    ADD CONSTRAINT profiles_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.resumes
    ADD CONSTRAINT resumes_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.resumes
    ADD CONSTRAINT resumes_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.saved_jobs
    ADD CONSTRAINT saved_jobs_job_id_jobs_id_fk FOREIGN KEY (job_id) REFERENCES app.jobs(id) ON DELETE SET NULL;

ALTER TABLE ONLY app.saved_jobs
    ADD CONSTRAINT saved_jobs_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY app.sessions
    ADD CONSTRAINT sessions_user_id_users_id_fk FOREIGN KEY (user_id) REFERENCES app.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY crawl.audit_results
    ADD CONSTRAINT audit_results_run_id_audit_runs_id_fk FOREIGN KEY (run_id) REFERENCES crawl.audit_runs(id) ON DELETE CASCADE;

ALTER TABLE ONLY crawl.feeds
    ADD CONSTRAINT feeds_employer_id_employers_id_fk FOREIGN KEY (employer_id) REFERENCES app.employers(id) ON DELETE SET NULL;

ALTER TABLE ONLY crawl.sites
    ADD CONSTRAINT sites_employer_id_employers_id_fk FOREIGN KEY (employer_id) REFERENCES app.employers(id) ON DELETE SET NULL;
