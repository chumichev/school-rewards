# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS TARGETARCH VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/school-rewards ./cmd/school-rewards

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/school-rewards /school-rewards
ENV SR_DATA_DIR=/data SR_ADDR=:8080
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD ["/school-rewards", "healthcheck"]
ENTRYPOINT ["/school-rewards"]
