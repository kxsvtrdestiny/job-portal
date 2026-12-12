CREATE TABLE IF NOT EXISTS users(
 id bigserial primary key,email text unique not null,password_hash text not null,
 role text not null check(role in ('student','hr')));
CREATE TABLE IF NOT EXISTS resumes(
 student_id bigint primary key references users,draft jsonb,object_key text,current_version_id bigint);
CREATE TABLE IF NOT EXISTS resume_versions(
 id bigserial primary key,student_id bigint references resumes,profile jsonb not null,object_key text,
 confirmed_at timestamptz default now());
DO $$ BEGIN
 ALTER TABLE resumes ADD CONSTRAINT current_fk FOREIGN KEY(current_version_id) REFERENCES resume_versions;
EXCEPTION WHEN duplicate_object THEN NULL; END $$;
CREATE TABLE IF NOT EXISTS jobs(
 id bigserial primary key,hr_id bigint not null references users,title text not null,company text not null,
 location text,description text,requirements text,open boolean default false);
CREATE TABLE IF NOT EXISTS applications(
 id bigserial primary key,job_id bigint references jobs,student_id bigint references users,
 version_id bigint not null references resume_versions,status text default '已投递',
 created_at timestamptz default now(),unique(job_id,student_id));
CREATE TABLE IF NOT EXISTS ai_analyses(
 application_id bigint primary key references applications,status text not null,result jsonb,
 updated_at timestamptz default now());
