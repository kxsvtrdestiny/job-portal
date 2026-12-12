#!/bin/bash
set -euC
umask 077
db=$(openssl rand -hex 16)
cat >.env <<VARS
DATABASE_URL=postgres://postgres:$db@127.0.0.1:5432/postgres?sslmode=disable
POSTGRES_PASSWORD=$db
S3_ENDPOINT=http://127.0.0.1:9000
S3_ACCESS_KEY=$(openssl rand -hex 8)
S3_SECRET_KEY=$(openssl rand -hex 20)
S3_BUCKET=resumes
MODEL_URL=
MODEL_KEY=
MODEL_NAME=
SESSION_KEY=$(openssl rand -hex 32)
LOGIC_ADDR=127.0.0.1:50051
WEB_ADDR=:8080
VARS
