# Controladora UniFi Network de laboratório

O Docker Compose inicia o UniFi Network 10.6.109 e o MongoDB 8.0 em volumes
nomeados do projeto `tl-sg108pe-unifi-lab`. A interface e o endpoint de inform
ficam disponíveis no loopback do Mac. O MongoDB usa uma rede interna sem
portas publicadas.

## Iniciar

Para a instalação já configurada com o US 8 virtual, use o [guia da bridge](../bridge/README.md). O script da bridge inclui a rede interna adicional entre o dispositivo virtual e o UniFi. Os comandos a seguir são para a instalação inicial isolada da controladora.

Rode os comandos no diretório `controller`. Na primeira execução, gere o
arquivo local de credenciais com permissão de leitura e escrita só para o dono.

```sh
rtk proxy sh -c 'umask 077; set -C; printf "MONGO_ROOT_PASSWORD=%s\nUNIFI_MONGO_PASSWORD=%s\n" "$(openssl rand -hex 32)" "$(openssl rand -hex 32)" > .env'
rtk proxy docker compose up -d
```

Preserve o `.env` entre execuções, pois o MongoDB inicializa seus usuários
uma vez por volume.

- Assistente de configuração em [https://127.0.0.1:18443](https://127.0.0.1:18443).
  O certificado TLS inicial é autoassinado.
- Endpoint de comunicação em `http://127.0.0.1:8080/inform`.
- Para pausar o laboratório preservando os dados, use `rtk proxy docker compose stop`.

[Imagem UniFi Network da LinuxServer.io](https://docs.linuxserver.io/images/docker-unifi-network-application/)
· [Imagem oficial do MongoDB](https://hub.docker.com/_/mongo)
