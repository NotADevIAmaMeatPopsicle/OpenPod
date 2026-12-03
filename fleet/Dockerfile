FROM golang:1.22-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/openpod-fleet .

FROM scratch
COPY --from=build /out/openpod-fleet /openpod-fleet
EXPOSE 8090
ENTRYPOINT ["/openpod-fleet"]
