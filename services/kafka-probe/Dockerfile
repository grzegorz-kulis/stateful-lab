FROM --platform=$BUILDPLATFORM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/kafka-probe ./cmd/kafka-probe

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/kafka-probe /kafka-probe
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/kafka-probe"]
