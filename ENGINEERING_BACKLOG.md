# Pendências

| ID | Prioridade | Estado | Impacto e critério de conclusão |
|---|---|---|---|
| SW-01 | Alta | Em andamento | V5.0 e build 20220531 confirmados. Porta 8 é o único link observado e está protegida no protótipo. Falta provar o mapeamento das oito portas físicas. |
| SW-02 | Alta | Concluída na bridge | O UniFi Network 10.6.109 adotou o US 8 virtual em 21/12/2026. A interface indicou online e a sessão retomou HTTP 200 após recriar o contêiner. [Guia](bridge/README.md). |
| SW-03 | Alta | Concluída na porta 3 | O UniFi desativou e reativou a porta 3 via Mac. Port Setting e Port Statistics confirmaram os dois estados em 21/12/2026. A porta 8 permaneceu em 1000Full nas leituras. Última configuração igual à inicial. [Teste supervisionado](bridge/README.md#teste-supervisionado-da-porta-3). |
| SW-04 | Média | Adiada | A prioridade passou à bridge. Os módulos C de sessão, HTTP, telemetria e diário são protótipos. Faltam transporte e persistência na placa, verificação de memória e tempo de execução, adoção integrada e testes de reinício. |
| SW-05 | Alta | Bloqueia gravação | UN V5.0 confirmada. U3 aparenta ser EN25QH16B de 2 MiB. Falta confirmar o componente em bancada, comparar duas leituras independentes, validar a imagem e demonstrar recuperação sem o painel, preservando a memória original. Ver [plano de recuperação](RECUPERACAO.md). |
| SW-06 | Média | Concluída para a porta virtual 3 | Confirmada a desativação por índice 3 e a reativação por omissão no perfil completo do UniFi 10.6.109. [Teste de regressão sem dados privados](bridge/virtual_test.go). As demais portas físicas dependem de SW-01. |
| SW-07 | Alta | Concluída na bancada | [Cliente UDP](bridge/udp/README.md) passou na comparação de 32 contadores em 47 s. Nove amostras confirmadas em 132 s no UniFi, sem Ardia. Uma perda de resposta foi recuperada na sessão ativa. Reconexão após falha longa validada em simulação. |
| SW-08 | Média | Pendente | Validar o efeito sobre tráfego com uma carga de teste isolada e sem PoE. Nesta sessão a porta 3 permaneceu sem link. Só considerar o encaminhamento verificado ao observar tráfego antes, interrupção e retorno na mesma porta. |
| SW-09 | Média | Pendente | [Capacidades](bridge/CAPACIDADES.md) verificadas nas telas do build de 2022. A consulta de IGMP por UDP expirou. Confirmar cada leitura opcional com uma resposta identificável e comparar com o painel. Representar campos ausentes como indisponíveis. |
| SW-10 | Média | Pendente | Avaliar estabilidade prolongada e retomada da sessão em uma interrupção real da rede de laboratório. Confirmar expiração de dados antigos, duas amostras após reconexão, anúncio HTTP 200 e ausência de repetição de login recusado. |
| SW-11 | Alta | Concluída no servidor | [Multigestão](bridge/MULTIGESTAO.md) com cadastro separado, exportação sem senhas, leitor serializado e anúncios individuais sob confirmação. Testes de concorrência, UI e instalação Docker Linux verificados. |
| SW-12 | Alta | Pendente | Conferir revisão, build, IP, MAC e uplink do switch de produção. Validar duas leituras e os 32 contadores antes de autorizar o anúncio e conferir a adoção virtual na controladora de casa. |
| SW-13 | Média | Pendente | Após reinício, a coleta requer a conta novamente. Avaliar retomada opcional com segredos montados por equipamento, isolamento de falhas e política de anúncio explícita. |
