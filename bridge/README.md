# Bridge local do TL-SG108PE para UniFi

Para cadastrar vários equipamentos, use o [guia do Switchboard](MULTIGESTAO.md). O modo servidor roda em Linux e consulta os switches por UDP. As instruções de controle físico a seguir pertencem exclusivamente à bancada.

O [UniFi de laboratório](https://127.0.0.1:18443/manage/default/devices) adota um **US 8 virtual** com MAC local `02:54:50:10:80:05`. O [painel da bridge](http://127.0.0.1:18081/) separa as leituras físicas do perfil virtual. As [portas no UniFi](https://127.0.0.1:18443/manage/default/ports) mostram o resultado da simulação. Esta é uma integração experimental que usa [unifi-emu v0.7.0](https://github.com/oddparts/unifi-emu/tree/v0.7.0).

Por padrão a integração apenas lê o TP-Link. O [controle supervisionado](porta3.py) permite um ciclo físico na porta 3 usando a interface administrativa original. Não há controle físico das outras portas, de PoE ou de VLAN. O modelo, a versão `7.6.11.17272`, o IP Docker e o tempo de atividade exibidos no UniFi pertencem ao emulador. A bridge descarta comandos de atualização e reinício. Consulte o [guia da versão virtual](MULTIGESTAO.md#versão-do-us-8-virtual) se aparecer uma atualização no UniFi.

## Leitura direta das oito portas

O [coletor Easy Smart](udp/README.md) do Mac consulta o switch por UDP unicast. A bridge Docker usa essas leituras para o painel e os anúncios do US 8 virtual. É possível fechar o Ardia durante a operação. A tela mostra **UDP** abaixo das portas e a hora da última leitura no resumo. O HTTP 200 indica a resposta da controladora UniFi a um anúncio. Consulte a [matriz de funções e evidências](CAPACIDADES.md) para distinguir os recursos do switch dos que a bridge implementa.

## Teste supervisionado da porta 3

O ciclo já foi validado em 21/12/2026 e encerrado com a porta 3 habilitada. Esse ensaio separado depende da interface web. O programa recusa o ensaio enquanto o serviço UDP estiver ativo. A aba dedicada do Ardia precisa estar autenticada no TL-SG108PE. Mantenha a porta 3 livre e a porta 8 como único link, a 1 Gb/s full duplex. Confira o identificador da aba no Mac antes de repetir. Na bancada foi `t361`.

1. Na raiz, `rtk proxy python3 -m bridge.porta3 --tab t361 --check` confere a identidade, o perfil e a seleção exclusiva da porta 3 sem enviar o formulário.
2. Para iniciar um novo ciclo físico, rode `rtk proxy python3 -m bridge.porta3 --tab t361 --cycle`. Aguarde o aviso de que o programa aceita um novo pedido. O coletor normal cede a aba ao processo supervisionado.
3. Em [Port Manager](https://127.0.0.1:18443/manage/default/ports), selecione exclusivamente **Port 3** no US 8 de laboratório. Selecione **Disabled** e **Apply Changes** em até 90 s. Aguarde a confirmação física no terminal.
4. Selecione **Port 3 → Active → Apply Changes**. Confira o retorno a **Enabled** nas duas telas do TP-Link pelo terminal e na [tabela física](http://127.0.0.1:18081/). O programa encerra e retoma o coletor se ele estava ativo.

O [formulário](porta3.js) fixa a seleção em Port 3 e deixa velocidade e controle de fluxo sem alteração. A bridge publica um identificador de execução e um contador de perfis aceitos. O Mac rejeita uma desativação anterior ao início do teste, mudanças de instância, saltos do contador e perfis com outra porta. A confirmação do UniFi se refere ao dispositivo virtual. Para verificar o comando físico, o programa relê **Port Setting** e **Port Statistics** e compara as oito portas com a leitura inicial.

**Retorno de segurança.** O prazo de 60 s começa antes de enviar a desativação. Se o pedido de reativação não chegar, a sessão do UniFi falhar ou o ciclo for interrompido, o programa tenta reativar a porta 3 diretamente pelo Ardia. A conclusão pode levar mais tempo que o prazo. Sem alimentação, acesso ao TP-Link, processo ativo ou login válido, o retorno automático não é garantido.

Uma pendência em `.analise/bridge/porta3.pendente` impede novos ciclos. Com a sessão do Ardia restaurada, use `rtk proxy python3 -m bridge.porta3 --tab t361 --restore` para tentar concluir a reativação. Também é possível selecionar apenas a porta 3 em **Switching → Port Setting**, escolher **Enable** e aplicar, sem alterar os demais campos. Verifique o estado no TP-Link e devolva o perfil virtual a **Active** caso ainda esteja desabilitado. O registro local fica em `.analise/bridge/porta3.log`.

## Operação neste Mac

Com o Docker Desktop em execução, rode na raiz do projeto. O comando `status` mostra os processos. O comando `verify` exige um coletor UDP ativo, uma amostra recente das oito portas no painel, adoção e HTTP 200 em um anúncio recente. Ele consulta somente arquivos locais.

```sh
rtk proxy sh bridge/lab.sh status
rtk proxy sh bridge/lab.sh verify
```

Para parar o coletor, a bridge e o painel, preservando a controladora, o banco e a sessão de adoção, use

```sh
rtk proxy sh bridge/lab.sh stop
```

Para voltar após uma parada, use o primeiro comando abaixo. O terminal pede o usuário e a senha atuais do switch com entrada oculta. Aguarde a confirmação do segundo ciclo e até 10 s para o próximo anúncio.

```sh
rtk proxy sh bridge/lab.sh start --terminal
rtk proxy sh bridge/lab.sh verify
```

Se apenas a coleta parou, use `rtk proxy sh bridge/lab.sh udp`. Se já houver uma senha no serviço das [Chaves do macOS](udp/README.md#consulta-pontual), use `udp --chaves` ou `start --chaves`. O nome de usuário ainda será solicitado. O comando `start` sem argumento atualiza os contêineres e preserva o coletor em execução. `stop-collector` encerra só a coleta. A mesma trava protege ambas as fontes.

A coleta roda em segundo plano com o Mac acordado. Após uma reinicialização do Mac é preciso iniciá-la novamente. Em caso de falha, confira `.analise/bridge/udp.log`. Não há tentativa automática de login depois de uma recusa ou de um login sem resposta válida. O serviço evita alternar silenciosamente de fonte.

O modo web fica disponível para comparação ou contingência manual. Com o UDP parado, autentique-se em `http://192.168.1.3/` em uma aba dedicada do Ardia e use `rtk proxy sh bridge/lab.sh collect t361`, substituindo `t361` pela aba correta. Nesse modo o painel indica **Web · Ardia** e a aba precisa permanecer aberta.

## Fluxo e limites

1. O [serviço de leitura UDP](udp_service.py) supervisiona o [cliente Node](udp/monitor.mjs) no Mac. O cliente confere endereço, MAC local, modelo `TL-SG108PE 5.0` e build `1.0.0 Build 20220531 Rel.35386`. Consulta estado e estatísticas das oito portas, com 15 s de espera entre ciclos. Registra habilitação, link, velocidade, duplex e quadros bons e com erro em ambos os sentidos. A leitura não mede bytes, taxa de tráfego, potência ou clientes conectados.
2. Cada amostra substitui atomicamente `.analise/bridge/in/ports.json`. O [serviço Go](main.go) monta essa pasta somente para leitura e participa apenas de uma rede interna com a controladora. Anuncia o estado a cada 10 s. Não segue redirecionamentos. Se a entrada falhar na validação ou passar de 120 s, interrompe os anúncios até receber dados válidos. O UniFi pode demorar a marcar o dispositivo como offline.
3. O [perfil](plan.go) pode alterar a habilitação das portas virtuais 1 a 7. Um perfil completo sem uma determinada substituição volta a espelhar a porta física. Perfis com estado inválido ou que tentem modificar a porta 8 são recusados integralmente. Essa porta é o caminho de gestão presumido nesta bancada. Se mudar o cabeamento, pare a bridge e reveja o mapeamento. Outras configurações do UniFi são descartadas. A versão confirmada representa somente o subconjunto implementado no emulador.
4. O [painel](web/index.html) atualiza a bancada a cada 5 s por um relatório filtrado e preserva `/status.json`. Os rascunhos ficam em `.analise/bridge/manager` e podem conter IP e MAC informados para outros equipamentos. A API em `127.0.0.1:18081` é acessível a usuários locais do Mac. A chave UniFi e a conta do switch de bancada ficam fora do painel.

A pasta privada `.analise/bridge/state` preserva a sessão virtual. Não publique, compartilhe ou apague esse diretório ou o `controller/.env`. O log local em `.analise/bridge/coletor.log` indica as leituras e eventuais interrupções. Parar os processos não desfaz a adoção no UniFi. O switch continua funcionando com sua configuração anterior.

## Preparar outra bancada e testar

O script usa RTK, Docker Desktop para Apple Silicon, Node.js 22+, Python 3.10+ e Go 1.27.4 em `PATH` ou `.analise/go/bin/go`. Para uma cópia nova, primeiro prepare a [controladora local](../controller/README.md) e conclua o assistente. Na raiz, crie em `.analise/bridge/mac` um arquivo privado com apenas o MAC da unidade de teste, em seis pares hexadecimais separados por dois-pontos. Este Mac já está configurado. O endereço, modelo e firmware estão fixados no coletor e no validador. Use uma única instância desse MAC virtual por controladora.

```sh
rtk proxy npm ci --prefix bridge/udp --ignore-scripts --no-audit --no-fund
rtk proxy sh bridge/lab.sh test
rtk proxy sh bridge/lab.sh build
```

Os testes usam amostras fictícias, um controlador local descartável e chamadas simuladas ao Ardia. Nenhum teste automatizado requer o switch. O script `start` compila e inicia os serviços, incluindo a controladora local caso esteja parada. A primeira adoção de uma instalação nova exige selecionar o MAC virtual no UniFi de laboratório. Se apenas a controladora for recriada e o IP Docker mudar, reinicie a bridge para resolver o endereço interno novamente.

Em 21/12/2026, o UniFi Network 10.6.109 mostrou a identidade virtual online, oito portas e o uplink GbE na porta 8. A desativação no Port Manager produziu `switch.port.3.status=disabled`. Ao voltar para **Active**, o perfil completo veio sem a substituição. O primeiro ensaio foi estritamente virtual. No ensaio físico posterior, as duas páginas do TP-Link confirmaram **Disabled** às 16h06min48s e **Enabled** às 16h07min07s, com gestão a 1 Gb/s. A porta 3 estava sem cabo ativo. O teste confirma o estado administrativo e não mede a passagem de tráfego ou o PoE.
