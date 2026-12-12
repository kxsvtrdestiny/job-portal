FROM golang:1.24 AS build
WORKDIR /src
COPY week07/job-portal/ ./
RUN CGO_ENABLED=0 go build -o /server ./logic-service
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /server /server
USER 65532
EXPOSE 50051
ENTRYPOINT ["/server"]
