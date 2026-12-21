# Leitura Easy Smart via UDP no Mac

O cliente de bancada lê um TL-SG108PE UN V5.0, build `1.0.0 Build 20220531 Rel.35386`, em `192.168.1.3` pela interface `en0`. O endereço físico vem de `.analise/bridge/mac`. O serviço no Mac alimenta a bridge Docker sem depender de uma sessão web. As opções de consulta pontual são separadas do serviço.

## Serviço contínuo

Na raiz do projeto, use `rtk proxy sh bridge/lab.sh start --terminal` para iniciar o conjunto ou `rtk proxy sh bridge/lab.sh udp` se os contêineres estiverem ativos e o coletor parado. Os dois campos do terminal são ocultos. Para usar uma senha já cadastrada nas Chaves, escolha `start --chaves` ou `udp --chaves`. A [operação da bridge](../README.md#operação-neste-mac) inclui parada e contingência manual.

1. O [supervisor Python](../udp_service.py) usa a mesma trava da coleta web e recusa a inicialização durante uma reversão pendente. A credencial passa por pipes privados até o [leitor Node](worker.mjs), que a mantém em memória para a sessão e a reconexão. O diretório montado no Docker recebe apenas a amostra filtrada.
2. O [monitor](monitor.mjs) confere IP, MAC, modelo e firmware antes do login. Mantém a sessão aberta e espera 15 s entre leituras das duas tabelas. Os pedidos têm intervalo mínimo de 250 ms e prazo individual de 6 s. O serviço exclui as consultas opcionais.
3. Se uma tabela não responder, o monitor descarta a leitura incompleta e repete o par após 1 s e depois 5 s. Se já houve uma amostra válida nessa sessão, a perda persistente de comunicação leva a nova identificação com esperas progressivas, com intervalo mínimo de 60 s entre sessões. Uma recusa explícita, uma resposta incompatível ou um login de resultado incerto encerram o serviço. A verificação de identidade e o pedido inicial de sessão podem ser repetidos antes do envio da credencial.
4. O supervisor valida esquema, horários, oito índices, links, estados e 32 contadores. Após iniciar, reconectar ou passar mais de 35 s sem amostra, requer duas leituras válidas de 10 a 35 s entre si. Só então substitui atomicamente `.analise/bridge/in/ports.json`. A hora da última amostra válida é preservada quando falta uma resposta. Após 120 s a bridge suspende anúncios.
5. Execute `rtk proxy sh bridge/lab.sh verify` para verificar o ciclo recente sem enviar pacotes ao switch. Se houver uma falha, consulte `.analise/bridge/udp.log`. O diagnóstico distingue perda de estado, estatísticas, identificação, pedido de sessão e autenticação. Evite reiniciar em laço se o login falhar.

## Resultado de 21/12/2026

O switch respondeu à identificação por IP e MAC e à leitura autenticada das duas tabelas. O campo de contagem da identificação estava ausente. Cada tabela continha os índices 1 a 8. A amostra passou pelo validador Go e pela conversão em tabela para o UniFi em um teste offline feito com o horário da captura. O mesmo validador rejeitou a amostra com 121 s de idade.

| Origem | Hora local | Link na porta 8 | TxGoodPkt | RxGoodPkt |
|---|---|---|---:|---:|
| Web anterior | 16h32min52s | 1000Full | 10.588 | 97.226 |
| UDP | 16h34min18s | 1000Full | 10.862 | 100.126 |
| Web posterior | 16h36min27s | 1000Full | 11.143 | 103.628 |

As oito portas estavam habilitadas. As portas 1 a 7 estavam sem link e com contadores zerados. Nenhuma porta registrou erros. Os 32 valores de UDP ficaram entre os das amostras web. Esse é um teste de consistência. As portas sem tráfego ainda precisam de uma carga isolada para confirmar o mapeamento físico. A coleta web precisou de nova autenticação. Os 215 s entre as leituras web deixaram a validação automática de 120 s **inconclusiva**.

O pedido opcional de IGMP expirou e interrompeu as outras consultas opcionais. Uma identificação posterior também expirou. A [matriz de capacidades](../CAPACIDADES.md) distingue os controles observados na interface web dos que já foram lidos via UDP. O resultado não garante coleta contínua ou coexistência das duas sessões.

Uma segunda comparação com uma referência de 4 s, sem consultas opcionais, passou em uma janela de 47 s. O estado administrativo e o link de cada porta coincidiram e os 32 contadores ficaram entre as duas leituras web. Na porta 8, a amostra UDP indicou 11.647 pacotes transmitidos, 113.288 recebidos e nenhum erro.

Com o coletor web parado, a bridge publicou nove amostras distintas em 132 s. Para cada uma, o relatório continha a mesma amostra do arquivo de entrada, adoção ativa e HTTP 200 da controladora. Os intervalos foram 16, 15, 16, 15, 16, 23, 15 e 16 s. A consulta de contadores expirou no ciclo de 23 s. A leitura se recuperou na mesma sessão. A recuperação após perda prolongada e troca de sessão foi exercitada em testes sintéticos, sem desconectar o cabo da unidade.

## Preparação e testes offline

Use Node.js 22 ou superior na raiz do projeto. Os testes usam dados artificiais.

```sh
rtk proxy npm ci --prefix bridge/udp --ignore-scripts --no-audit --no-fund
rtk proxy npm test --prefix bridge/udp
```

## Consulta pontual

O cliente avulso recusa a execução com o coletor UDP ativo para evitar competição pela porta local. Nesse caso use `verify` ou consulte o [painel](http://127.0.0.1:18081/).

Use somente na rede de gestão de confiança desta bancada. O transporte antigo do Easy Smart não oferece as garantias de uma conexão TLS moderna. A verificação de endereço, modelo e build evita enviar credenciais ao equipamento errado por engano. Ela não autentica criptograficamente o equipamento. O firmware de 2023 alterou o protocolo. [Histórico do V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/).

Para conferir a identidade sem autenticação, use `rtk proxy node bridge/udp/coletar.mjs --identificar`. Para uma amostra, escolha **uma** origem de credencial. Evite repetir logins após recusas ou expiração do tempo.

- `rtk proxy node bridge/udp/coletar.mjs --janela` solicita usuário e senha em dois diálogos do macOS. Cancelar interrompe a execução.
- `rtk proxy node bridge/udp/coletar.mjs --terminal` usa um terminal interativo e Python 3 em `/usr/bin/python3`. As duas entradas ficam ocultas.
- `rtk proxy node bridge/udp/coletar.mjs --chaves` pede o usuário e procura a senha da conta no serviço local específico desta bancada. O nome da conta é um argumento do utilitário do macOS. A senha é capturada por um canal privado.

A opção de salvar a senha atual no Mac é independente dos testes. Se desejar usá-la, substitua somente o nome de usuário no comando abaixo. Mantenha `-w` no final, sem valor, para digitar a senha no prompt do sistema. O comando não atualiza uma entrada existente. A opção `-T ""` retira a autorização automática de leitura pelo aplicativo criador.

```sh
rtk proxy /usr/bin/security add-generic-password -a 'SEU_USUARIO' -s tl-sg108pe-bridge.192.168.1.3 -T "" -w
```

Nunca inclua a senha na linha de comando, no repositório ou na configuração do Docker. Nenhum modo grava informações no switch. A saída padrão contém somente a amostra de oito portas, ou fica vazia se a leitura solicitada falhar. Os diagnósticos vão para a saída de erros.

## Opções e validação

- Acrescente `--comparar` para conferir uma amostra entre duas leituras automáticas do Ardia. Verifique se o coletor está ativo. A referência anterior precisa ter no máximo 50 s para deixar tempo para a seguinte. O cliente espera até 70 s pela leitura seguinte, após fechar os sockets. Somente uma comparação consistente libera o JSON em stdout. Os dados ficam em uma pasta privada `.analise/udp-*`, sem substituir `.analise/bridge/in/ports.json`.
- Acrescente `--capacidades` para pedir IGMP, prevenção de loops, VLAN 802.1Q, recuperação e medições PoE após as estatísticas. Uma resposta ausente não equivale a um recurso desabilitado. Uma falha de transporte interrompe as consultas extras e sinaliza erro mesmo quando a amostra básica está disponível.
- Para repetir apenas a comparação, use `rtk proxy node bridge/udp/comparar.mjs antes.json udp.json depois.json`. O comparador exige mesma revisão e firmware, oito índices únicos, estados e links iguais, tempos em ordem e janela de até 120 s. Cada contador deve estar no intervalo das duas leituras web. Decréscimos tornam o resultado inconclusivo.

O [adaptador](leitura.mjs) usa [tplink-escp](https://github.com/1-TB/TPLinkSwitchLibrary) 0.3.0, uma biblioteca de terceiros. O código depende de campos internos dessa versão. Revise o transporte antes de atualizar. O adaptador desativa o envio em broadcast nos sockets da instância e fixa o destino em UDP 29808. O Mac usa 29809. A lista de operações permite apenas consultas sem valores e um login com dois campos. Comandos de gravação, troca de senha, limpeza de contadores, diagnóstico de cabo, reinício e atualização ficam fora da lista.
