# syntax=docker/dockerfile:1

ARG app_dir="/home/go/app"


# * Building the application
FROM golang:1.25-alpine AS build
ARG app_dir
ARG build_string=wsc-dev
WORKDIR ${app_dir}

COPY go.mod go.sum ./
COPY nex-protocols-common-go-patch/go.mod nex-protocols-common-go-patch/go.sum ./nex-protocols-common-go-patch/
RUN --mount=type=cache,target=/go/pkg/mod/ go mod download -x

COPY . .
RUN --mount=type=cache,target=/go/pkg/mod/ \
	CGO_ENABLED=0 go build -v -o ${app_dir}/build/server -ldflags "-X 'github.com/Protarium-Network/wii-sports-club/nex.serverBuildString=${build_string}'"


# * Running the final application
FROM alpine:3.22 AS final
ARG app_dir
WORKDIR ${app_dir}

RUN addgroup go && adduser -D -G go go
RUN mkdir -p ${app_dir}/log ${app_dir}/reports && chown go:go ${app_dir}/log ${app_dir}/reports
USER go

COPY --from=build ${app_dir}/build/server ${app_dir}/server

CMD [ "./server" ]
