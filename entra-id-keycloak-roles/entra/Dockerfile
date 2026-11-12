# The Entra ID stand-in. signin.html is embedded into the binary.
FROM golang:1.27.2-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go *.html ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /entra .

# No shell, no package manager: just the binary, running as a non-root user.
FROM scratch
COPY --from=build /entra /entra
USER 65532:65532
ENTRYPOINT ["/entra"]
