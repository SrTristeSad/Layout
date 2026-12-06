FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY gateway ./gateway
COPY services ./services
COPY packages ./packages
ARG SERVICE
RUN CGO_ENABLED=0 go build -trimpath -o /out/server "./${SERVICE}"
FROM alpine:3.23
RUN adduser -D -u 10001 layout
COPY --from=build /out/server /usr/local/bin/layout
USER 10001
ENTRYPOINT ["/usr/local/bin/layout"]
