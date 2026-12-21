# Aprendizados

## 2026-12-21 · Easy Smart por UDP

- O texto `http` em minúsculas contém os bytes `74 70`, que também podem representar 29808. A busca desses bytes isoladamente produz falsos positivos. Confirmar a escrita completa, as chamadas e os diagnósticos de UDP. O [verificador Linux](analise_udp.py) confirmou as quatro imagens e as chamadas Java do utilitário oficial.
- Os builds anteriores e posteriores à alteração de protocolo de fevereiro de 2023 mantêm as portas UDP. No build 20220531, uma sessão unicast autenticada leu as duas tabelas de oito portas. A consulta adicional de IGMP expirou. Avaliar cada operação separadamente. Ver [evidências](ANALISE.md#ensaio-de-leitura-na-unidade-de-maio-de-2022).
- A identificação omite `NUM_PORTS` e o cliente devolve zero nesse caso. Verificar a presença do campo antes de interpretar o valor. Rejeitar contagem explícita divergente e exigir os oito índices únicos nas duas tabelas. A versão 0.3.0 da biblioteca também usa broadcast por padrão. O [adaptador](bridge/udp/leitura.mjs) restringe o destino e valida a lista de campos, inclusive no login.
- A primeira comparação foi inconclusiva em 215 s após interrupção do coletor web. Em novo ensaio, usando uma referência de 4 s e apenas as consultas de portas, o comparador confirmou 8 estados, 8 links e os 32 contadores em uma janela de 47 s. Não foi isolada a causa da interrupção inicial. Ver [procedimento](bridge/udp/README.md).
- Os primeiros inícios do serviço falharam em etapas diferentes, antes de haver diagnóstico detalhado. Separar identificação, sessão, login, estado e estatísticas nos registros. Uma perda de resposta de contadores às 16h51min23s foi recuperada após repetir as duas tabelas na mesma sessão. O intervalo foi de 23 s frente aos 15–16 s usuais. Evitar novo login por pacote perdido. Ver [monitor](bridge/udp/monitor.mjs) e [testes](bridge/udp/monitor.test.mjs).

## 2026-12-21 · Bridge Docker e UniFi Network 10.6.109

- O US 8 adotado mostrava “Update Available”. A controladora registrou `version=7.4.1.16850` e `upgrade_to_firmware=7.6.11.17272`. A versão vem do descritor virtual em [main.go](bridge/main.go). Ao revisar esse identificador, testar o conteúdo do anúncio após restaurar o pareamento e após ignorar um comando de atualização. Manter o build físico na validação UDP. Ver [guia](bridge/MULTIGESTAO.md#versão-do-us-8-virtual).

- O anúncio inicial com o nome DNS do serviço recebeu HTTP 400. Nesta bancada, resolver o nome na rede interna e anunciar o endereço IPv4 resolveu a rejeição. Um HTTP 404 vazio pode preceder a adoção. Conferir a identidade e o estado na interface, além da resposta dos anúncios após reinício.
- O US 8 virtual ficou em “Getting Ready” enquanto a versão da configuração não era confirmada. O perfil inclui campos alheios às portas. Guardar somente a projeção administrativa e a versão válida do emulador, sem persistir o arquivo recebido. A versão não atesta configuração física. Testes em [virtual_test.go](bridge/virtual_test.go).
- Ao desabilitar a porta 3 no UniFi, o perfil trouxe `switch.port.3.status=disabled`. Ao reativá-la, o campo desapareceu. Recalcular a partir da leitura original em cada perfil completo. Omissão em uma mensagem sem perfil não desfaz uma alteração.
- Com `umask 077`, o executável entrava na imagem sem permissão para o usuário do contêiner. O [Dockerfile](bridge/Dockerfile) define `0555` somente no binário. Os arquivos de sessão e de leitura continuam privados. Verificada a recriação dos serviços e a retomada da coleta e dos anúncios.
- O perfil virtual persiste entre reinicializações e não é prova de uma nova solicitação nem da mudança física. O [teste da porta 3](bridge/porta3.py) exige uma transição nova na mesma execução e relê Port Setting e Port Statistics. O estado voltou a Enabled pelo UniFi. Velocidade e controle de fluxo permaneceram Auto e Off. Na porta sem link, o estado administrativo foi a evidência disponível.

## 2026-12-21 · TL-SG108PE V5, build 20260929

- Uma busca por `snmp` no binário encontra um texto de diagnóstico. Ele não tem referência direta pelo padrão 8051 observado nos diagnósticos vizinhos. Conferir referências e o suporte oficial antes de concluir que um serviço existe. Ver [análise](ANALISE.md).
- A rotina de estatísticas termina cada vetor com dois zeros extras. Ler apenas as oito portas e validar o formato. O estado em `portRecoveryConfig` configura o mecanismo de recuperação. Manter essa informação separada do estado elétrico.
- O primeiro teste combinado em uCsim ficou em laço na leitura das portas. A listagem do SDCC mostrava o índice em R7 e o destino em R5/R6, que a rotina original reutiliza. Os adaptadores de teste em `tests/lab.c` agora preservam R0 a R7. Verificar a convenção de chamada de cada nova função antes de usá-la.

## 2026-12-21 · Multigestão e migração

- O painel respondia, mas a coleta retornava `worker`. O contexto Linux havia sido extraído com `umask 077`. Os módulos em `/app/udp` ficaram com modo 0600 de root e o Node encerrou com `EACCES` antes de enviar login. O [Dockerfile](bridge/Dockerfile.fleet) fixa 0444 somente nos três módulos e verifica a resposta JSONL de descarte como usuário final durante o build.
- A identificação Easy Smart do segundo switch V5.0, build 20230218, respondeu via roteador com IP, MAC e versão conferidos. O filtro anterior rejeitava outra sub-rede antes de abrir o socket. Manter a restrição padrão e permitir destinos individuais por IP e MAC na configuração do servidor. Separar o resultado da identificação do resultado de login e das tabelas.

- A resolução de nome apontava para uma instalação UniFi inativa. O Compose antigo declarava portas já ocupadas. Confirmar vínculos por IP e testar o endpoint de status. A restauração do backup 7.2.95 no assistente 10.6.109 funcionou em volumes novos com MongoDB 8.0. Preservar o banco original e revisar os equipamentos restaurados antes de publicar o serviço.
- O leitor Easy Smart usa a mesma porta UDP local para todos os equipamentos. Serializar as consultas, validar novamente a identidade e separar clientes e sessões por destino. A perda de resposta em um login na bancada interrompeu a coleta. Conservar a indicação de amostra vencida e exigir intervenção após falha inicial. Ver [testes](bridge/monitor_test.go) e [cliente](bridge/udp/fleet.test.mjs).

## 2026-12-21 · Unidade V5.0, build 20220531

- Os quatro arquivos de atualização examinados têm o mesmo tamanho. Os destinos das chamadas das versões 20220930 e 20230218 diferem dos de 2026. Associar mapas a hashes do binário e conferir o build completo antes de interpretar endereços.
- A máscara de portas permitidas antes aceitava liberar a porta de gestão isoladamente. O módulo C agora recusa qualquer máscara que inclua a porta 8 e só publica alterações após a validação. Evidência em `tests/integracao.py`. O número da porta é uma premissa da bancada atual.
- A foto 4 indica uma flash U3 de 2 MiB. Os binários web medem 1.110.868 bytes. A diferença não demonstra espaço livre nem fornece o mapa da flash. Conferir a identificação elétrica e o conteúdo antes de interpretar a leitura. Ver [recuperação](RECUPERACAO.md).
- Nos três pacotes cujo nome contém `Rel.`, o horário de compilação em segundos desde meia-noite reproduz o número da revisão. A sequência prevista para maio é uma hipótese útil para triagem. Não reutilizar endereços com base nessa sequência. Ver [evidências](ANALISE.md#indícios-do-build-em-uma-leitura-de-u3).
