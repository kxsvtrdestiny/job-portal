FROM golang:1.24 AS build
WORKDIR /src
COPY week07/job-portal/ ./
RUN CGO_ENABLED=0 go build -o /server ./web
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /server /server
USER 65532
EXPOSE 8080
ENTRYPOINT ["/server"]
