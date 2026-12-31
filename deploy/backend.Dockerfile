FROM golang:1.25-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /meetingnow .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata
COPY --from=build /meetingnow /usr/local/bin/meetingnow
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/meetingnow"]
