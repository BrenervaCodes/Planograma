# Imagem da API. **Sem** `-tags dev`, de proposito: o bypass de DEV_AUTO_LOGIN nao
# pode existir no binario que vai para qualquer ambiente que nao seja a maquina de
# quem desenvolve (§F7, trava 1).
#
# Um teste em cmd/api le este arquivo e falha se `-tags dev` aparecer aqui.

FROM golang:1.26-alpine AS build
WORKDIR /src

# Dependencias primeiro: a camada e reaproveitada enquanto go.mod/go.sum nao mudam.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# CGO_ENABLED=0 para o binario rodar na imagem final sem libc.
# -trimpath tira o caminho da maquina de build do binario.
RUN CGO_ENABLED=0 go build -trimpath -o /out/api ./cmd/api
RUN CGO_ENABLED=0 go build -trimpath -o /out/cli ./cmd/cli

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata \
    && adduser -D -u 10001 planograma

COPY --from=build /out/api /usr/local/bin/api
COPY --from=build /out/cli /usr/local/bin/cli
# O CLI le db/seed/01_demo.sql a partir do diretorio de trabalho.
COPY --from=build /src/db /app/db

WORKDIR /app
USER planograma
EXPOSE 8080

# A imagem nao carrega .env: a config vem do ambiente.
ENTRYPOINT ["/usr/local/bin/api"]
