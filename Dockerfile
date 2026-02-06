FROM golang:1.25 AS build

WORKDIR /app

COPY go.mod ./
COPY *.go ./

RUN go build -o /bin/reverse-health-check .

FROM gcr.io/distroless/base-debian12

COPY --from=build /bin/reverse-health-check /bin/reverse-health-check

EXPOSE 8080

ENTRYPOINT ["/bin/reverse-health-check"]
