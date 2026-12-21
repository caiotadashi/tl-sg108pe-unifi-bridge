# Capacidades da bridge

A unidade é um TL-SG108PE UN V5.0 com firmware 20220531. O coletor lê as tabelas de portas e estatísticas por UDP. O painel local exibe uma amostra filtrada e o UniFi recebe o estado de um US 8 virtual. A única escrita física demonstrada foi o ciclo administrativo supervisionado da porta 3 em um ensaio web anterior. A porta estava sem link, então o efeito sobre o encaminhamento e a alimentação continua sem medição. [Implementação e ensaio da bridge](README.md#fluxo-e-limites).

## Evidência no equipamento de teste

Em 21/12/2026, uma [sessão UDP direta](udp/README.md) leu estado administrativo, link, TxGoodPkt, TxBadPkt, RxGoodPkt e RxBadPkt de todas as oito portas. A bridge pode calcular pacotes por segundo e erros por intervalo a partir de amostras sucessivas, com tratamento de reinício e retorno dos contadores a zero. Essas tabelas não trazem octetos, portanto não permitem calcular Mbps. A contagem de pacotes inclui tráfego de gestão.

Na sessão web do build 20220531 foram abertas as telas abaixo somente para leitura. A presença de um controle no painel não confirma o mesmo recurso no protocolo UDP ou no perfil US 8 do UniFi.

| Tela observada | Informação disponível e uso na bridge |
|---|---|
| Port Setting, IGMP Snooping e LAG | Estado, velocidade, duplex e controle de fluxo. IGMP inclui supressão de relatórios e tabela de grupos por VLAN e portas. LAG mostra dois grupos estáticos. A consulta UDP de IGMP expirou. |
| Port Mirror e Loop Prevention | Direção de espelhamento de entrada e saída. No momento da consulta, o espelhamento estava desativado e a prevenção de loops habilitada. Essa última seleção não indica que alguma porta tenha sido bloqueada. |
| MTU VLAN, Port Based VLAN, 802.1Q e PVID | Modo, membros, marcação e PVID por porta. A leitura de divergências em relação ao perfil desejado é candidata a uma primeira integração. |
| QoS Basic, Bandwidth Control e Storm Control | Modo de classificação, limites de entrada e saída em Kbps e categorias de tráfego limitadas. |
| PoE Auto Recovery e Extend Mode | Parâmetros de detecção e recuperação. A tela avisa que o modo estendido limita a velocidade a 10 Mb/s. Não apareceu tela de consumo elétrico por porta. Os métodos de leitura de potência da biblioteca aguardam validação. |

Cable Test consta no menu. Nenhum teste de cabo, alteração ou limpeza de contador foi acionado.

## Prioridades de integração

| Prioridade | Recurso documentado para o V5 | Bridge e painel hoje | Extensão possível e efeito no tráfego |
|---|---|---|---|
| 1 | PoE+ nas portas 1–4, orçamento total de 64 W e PoE Auto Recovery | Sem medição de watts, estado elétrico ou controle PoE. Campos PoE do US 8 são valores do emulador. | Exibir capacidade nominal e ler a configuração de Auto Recovery se confirmada no build. Exibir potência instantânea ou alimentação por porta somente com uma fonte confirmada. Alterar Auto Recovery pode causar ciclos de energia e indisponibilidade dos dispositivos alimentados. |
| 1 | Loop Prevention | Sem leitura ou configuração na bridge. | Mostrar configuração e indicar bloqueios somente se houver um estado consultável. Habilitar a função pode bloquear portas na detecção de loop. |
| 1 | VLAN MTU, por porta e 802.1Q, com até 32 VLANs simultâneas | Sem leitura nem aplicação de VLAN. | Mostrar modo, membros, marcação e PVID conforme disponível. Escritas 802.1Q podem isolar redes e cortar o acesso de gestão. |
| 2 | IGMP Snooping com até 128 grupos | Sem leitura nem configuração. | Exibir a configuração e uma tabela de grupos se o build a expuser. Uma mudança afeta a distribuição de multicast e pode interromper serviços que dependem dele. |
| 2 | QoS por porta, 802.1p e DSCP, com quatro filas. Rate Limit e Storm Control | Sem leitura nem configuração. A velocidade negociada é exibida separadamente. | Exibir modo, prioridades e limites de ingresso e egresso conforme disponíveis. Escritas podem mudar latência, limitar vazão ou descartar quadros. Um limite configurado é diferente de uma taxa medida. |
| 2 | Port Mirroring e Cable Test | Sem leitura da configuração de espelhamento ou execução de teste de cabo. | Exibir a configuração de espelhamento. Ativar espelhamento copia tráfego para outra porta e pode saturar o destino. Tratar o teste de cabo como ação explícita de manutenção e verificar o efeito no link. |
| 3 | LAG estático, até dois grupos com até quatro portas por grupo | Sem leitura ou configuração de LAG. | Exibir membros e sinalizar incompatibilidades detectáveis. Uma escrita exige coordenação com o equipamento par. A troca pode interromper tráfego ou criar um loop. |

As capacidades e os limites vêm da [ficha técnica do TL-SG108PE UN V5](https://static.tp-link.com/upload/product-overview/2026/202605/20260526/TL-SG108PE%28UN%295.0%20Datasheet.pdf) e da [página oficial do V5](https://www.tp-link.com/us/business-networking/easy-smart-switch/tl-sg108pe/v5/). O [manual do Easy Smart Configuration Utility](https://static.tp-link.com/2021/202104/20210402/1910012911_Easy%20Smart%20Configuration%20Utility_UG.pdf) cobre vários modelos. A seção geral de configuração PoE depende do modelo, segundo o [guia do switch](https://static.tp-link.com/upload/manual/2022/202210/20221013/1910013259_Easy%20Smart%20Switch_UG.pdf#page=8).

## Transporte e salvaguardas

- A análise estática identificou UDP em quatro imagens V5 e o caminho de envio do utilitário para estatísticas e configuração de portas. A sessão na unidade confirmou as tabelas de portas. As demais funções da matriz têm suporte UDP específico por confirmar. A TP-Link registra uma mudança de protocolo em 2023. [Evidência local](../ANALISE.md#gerenciamento-easy-smart-por-udp) e [histórico oficial do V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/).
- Priorizar leituras com origem e horário visíveis. Representar cada leitura indisponível como desconhecida, separando valores configurados, estados observados e o perfil virtual do UniFi. [Contrato atual do painel](README.md#fluxo-e-limites).
- Para uma futura escrita física, confirmar a identidade e o mapeamento dos conectores, proteger o caminho de gestão e apresentar a diferença antes da confirmação. Serializar as alterações, reler o estado aplicado, verificar tráfego com uma carga isolada e preparar reversão por um caminho administrativo independente. A proteção atual da porta 8 depende do cabeamento da bancada. [Pendências da bancada](../ENGINEERING_BACKLOG.md) e [ensaio supervisionado](README.md#teste-supervisionado-da-porta-3).
