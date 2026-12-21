# TL-SG108PE V5.0 e UniFi Network

O [Switchboard](bridge/MULTIGESTAO.md) gerencia vários switches em um [servidor Docker Linux](bridge/compose.fleet.yaml). Cada equipamento tem inventário, sessão UDP e pareamento UniFi separados. O servidor inicia com leituras e anúncios pausados. Na bancada do Mac, o painel também prepara cadastros portáteis sem credenciais.

A [bridge em Docker](bridge/README.md) integra este switch ao [UniFi de laboratório](https://127.0.0.1:18443/manage/default/devices) por meio de um US 8 virtual adotado. A [tela de monitoramento](http://127.0.0.1:18081/) mostra as leituras físicas do TL-SG108PE e o perfil virtual separadamente. O padrão é **somente leitura**. O [teste supervisionado da porta 3](bridge/README.md#teste-supervisionado-da-porta-3) permite desativar e reativar exclusivamente essa porta física pelo UniFi.

**Gravação de firmware suspensa.** A unidade V5.0 usa `1.0.0 Build 20220531 Rel.35386`. O simulador só reconhece dois builds de 2026. Leia o [plano de recuperação](RECUPERACAO.md) antes de qualquer teste físico. A porta 8 está reservada para gerenciamento neste arranjo.

## O que funciona

- [Leitura contínua via UDP](bridge/udp/README.md) nas oito portas do build 20220531, sem navegador. A comparação com o painel web passou para os oito links e os 32 contadores em 47 s. [Análise offline](ANALISE.md#gerenciamento-easy-smart-por-udp) e [funções disponíveis](bridge/CAPACIDADES.md).
- [Mapeamento do firmware](ANALISE.md) com validação de dois builds da TP-Link por SHA-256.
- [Comparação de arquivos de leitura de U3](RECUPERACAO.md#comparar-duas-leituras-no-mac) com conferência de tamanho, conteúdo, SHA-256 e indícios do build de fábrica. Testada apenas com dados sintéticos.
- [Módulo C para 8051](embedded/ports.c) que interpreta o estado administrativo das portas a partir de um `system_cfg` completo, já autenticado e decodificado.
- [Teste integrado](tests/protocol/lab_test.go) que simula a adoção, entrega uma configuração, executa a alteração da porta 3 com código do firmware em uCsim e verifica o estado das oito portas antes de confirmar a versão.
- [Controladora de laboratório](controller/README.md) UniFi Network 10.6.109 em Docker. As portas publicadas estão restritas ao Mac. O US 8 virtual voltou a responder após a recriação do contêiner. O teste físico confirmou a desativação e a reativação da porta 3 nas telas Port Setting e Port Statistics do TP-Link.
- [Coletor no Mac e serviços Docker](bridge/README.md). O Mac entrega à bridge uma amostra validada a cada 15 s mais o tempo de resposta. Após 120 s sem leitura válida, os anúncios param. Ignore a oferta de atualização da versão fictícia do US 8.

O protótipo embarcado é independente da bridge. Os módulos C de portas, HTTP, telemetria, sessão e diário de recuperação são experimentos de bancada. A integração de teste usa Go para simular o protocolo e Python para acionar o uCsim. Falta integrá-los ao transporte, armazenamento e memória do hardware. O arquivo `lab.ihx` serve exclusivamente para o simulador. Não existe imagem pronta para gravação.

## Operar a bridge

Rode na raiz. `verify` confere o último ciclo sem consultar o switch. Após uma parada completa, use `rtk proxy sh bridge/lab.sh start --terminal`. Se os contêineres já estiverem funcionando e o coletor estiver parado, use `rtk proxy sh bridge/lab.sh udp`. O [guia da bridge](bridge/README.md) detalha os requisitos e o uso opcional das Chaves do macOS.

```sh
rtk proxy sh bridge/lab.sh status
rtk proxy sh bridge/lab.sh verify
rtk proxy sh bridge/lab.sh test
```

## Reproduzir no Mac com Apple Silicon

Requisitos para a suíte do protótipo embarcado são RTK, compilador C11, Make, Docker Desktop, Python 3.10+ e Go 1.27.4+ em `PATH` ou `.analise/go/bin/go`. A imagem de compilação contém SDCC e uCsim. Use um dos [pacotes oficiais da V5.0](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/). O script verifica o hash do binário antes de simular. As duas cópias baixadas nesta bancada estão em `.analise`, fora do Git. Para executar só os testes C locais, use `rtk proxy sh testar.sh --native`.

```sh
rtk proxy sh testar.sh .analise/oficial-v5.zip
rtk proxy sh testar.sh .analise/v5-marco.zip
```

Na primeira execução, a compilação pode baixar dependências. Os testes integrados rodam em um contêiner sem rede externa. A controladora persistente do Docker é independente. A suíte valida 60 cenários por imagem, além do teste integrado da porta 3. O teste manual `TestLocal` é separado e fica desativado por padrão.

Para repetir só a análise e o emulador parcial, sem Docker ou Go, use:

```sh
rtk proxy python3 firmware.py .analise/oficial-v5.zip
rtk proxy python3 bancada.py .analise/oficial-v5.zip
```

## Primeira verificação no equipamento

Em 21/12/2026, a interface confirmou a versão e o MAC informados pelo proprietário. A porta 8 era a única com link, a 1 Gb/s full duplex. Foi exportada a configuração inicial. O arquivo privado e sua soma SHA-256 ficam fora do Git. Não houve alteração de parâmetros, reinício ou gravação.

O switch físico não precisa acessar a controladora. A bridge recebe um arquivo com as métricas e anuncia o dispositivo virtual pela rede interna do Docker. Mantenha a bancada separada da rede de produção.

Consulte [pendências](ENGINEERING_BACKLOG.md) e [aprendizados](ENGINEERING_LEARNINGS.md).
