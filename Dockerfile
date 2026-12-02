FROM golang:1.25-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/stay-fit .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/stay-fit /stay-fit
EXPOSE 8080
ENTRYPOINT ["/stay-fit"]
CMD ["-port", "8080"]
