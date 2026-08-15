FROM golang:1.26.5-bookworm

ENV GOTOOLCHAIN=local

WORKDIR /app

COPY go.mod ./

COPY . .

RUN go build ./...

CMD ["bash"]
