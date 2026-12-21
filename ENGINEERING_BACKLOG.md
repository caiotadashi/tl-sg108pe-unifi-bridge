# Pendências

| ID | Prioridade | Estado | Impacto e critério de conclusão |
|---|---|---|---|
| SW-01 | Alta | Em andamento | V5.0 e build 20220531 confirmados. Porta 8 é o único link observado e está protegida no protótipo. Falta provar o mapeamento das oito portas físicas. |
| SW-02 | Alta | Concluída na bridge | O UniFi Network 10.6.109 adotou o US 8 virtual em 21/12/2026. A interface indicou online e a sessão retomou HTTP 200 após recriar o contêiner. [Guia](bridge/README.md). |
| SW-03 | Alta | Concluída na porta 3 | O UniFi desativou e reativou a porta 3 via Mac. Port Setting e Port Statistics confirmaram os dois estados em 21/12/2026. A porta 8 permaneceu em 1000Full nas leituras. Última configuração igual à inicial. [Teste supervisionado](bridge/README.md#teste-supervisionado-da-porta-3). |
| SW-04 | Média | Adiada | A prioridade passou à bridge. Os módulos C de sessão, HTTP, telemetria e diário são protótipos. Faltam transporte e persistência na placa, verificação de memória e tempo de execução, adoção integrada e testes de reinício. |
| SW-05 | Alta | Bloqueia gravação | UN V5.0 confirmada. U3 aparenta ser EN25QH16B de 2 MiB. Falta confirmar o componente em bancada, comparar duas leituras independentes, validar a imagem e demonstrar recuperação sem o painel, preservando a memória original. Ver [plano de recuperação](RECUPERACAO.md). |
| SW-06 | Média | Concluída para a porta virtual 3 | Confirmada a desativação por índice 3 e a reativação por omissão no perfil completo do UniFi 10.6.109. [Teste de regressão sem dados privados](bridge/virtual_test.go). As demais portas físicas dependem de SW-01. |
| SW-07 | Alta | Leitura confirmada, migração pendente | [Cliente UDP](bridge/udp/README.md) leu oito portas e 32 contadores no build 20220531. A janela web foi de 215 s. Exigir comparação consistente em até 120 s, repetibilidade, reconexão com credencial isolada e ausência de interferência na coleta antes de substituir o Ardia. |
| SW-08 | Média | Pendente | Validar o efeito sobre tráfego com uma carga de teste isolada e sem PoE. Nesta sessão a porta 3 permaneceu sem link. Só considerar o encaminhamento verificado ao observar tráfego antes, interrupção e retorno na mesma porta. |
| SW-09 | Média | Pendente | [Capacidades](bridge/CAPACIDADES.md) verificadas nas telas do build de 2022. A consulta de IGMP por UDP expirou. Confirmar cada leitura opcional com uma resposta identificável e comparar com o painel. Representar campos ausentes como indisponíveis. |
