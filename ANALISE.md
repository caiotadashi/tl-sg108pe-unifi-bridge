# Análise do TL-SG108PE(UN) V5.0

## Gerenciamento Easy Smart por UDP

**Resultado em 21/12/2026.** Quatro atualizações públicas da V5 e o [Easy Smart Configuration Utility 1.3.10.0](https://static.tp-link.com/upload/software/2022/202204/20220412/Easy%20Smart%20Configuration%20Utility%20v1.3.10.0.zip) contêm um caminho de comunicação por UDP. O [guia do TL-SG108PE](https://www.tp-link.com/us/document/82733/) apresenta o utilitário como uma segunda forma de administrar o switch. A [documentação de portas](https://www.tp-link.com/us/document/13823/) descreve a habilitação, o modo de link e o controle de fluxo. Os números de porta abaixo vieram da análise estática.

### Evidências no código do switch

O [verificador](analise_udp.py) analisa apenas as imagens com tamanho e hash esperados. Nas quatro, o banco 22 contém a preparação de uma abertura com os argumentos 4 e 17, a escrita de 0x7470 e uma chamada para o caminho de associação do socket. Em três trechos do mesmo banco, 0x7471 precede a chamada de saída. O s51 desmontou as instruções sem executar o firmware. Para distinguir essas constantes de coincidências nos textos, o verificador resolve as entradas de chamada em cada imagem e confere referências a diagnósticos de `udp_bind`, `udp_output` e `udp_close` no banco 3.

| Build V5 | Constante da porta local 29808 | Constantes da porta de resposta 29809 |
|---|---|---|
| 20220930 | `0xf0ea6` | `0xf06c0`, `0xf0bc7`, `0xf0d18` |
| 20230218 | `0xf12ed` | `0xf090e`, `0xf0fd9`, `0xf115f` |
| 20260330 | `0xf157a` | `0xf0b85`, `0xf1266`, `0xf13ec` |
| 20260929 | `0xf157a` | `0xf0b85`, `0xf1266`, `0xf13ec` |

Os deslocamentos são relativos aos arquivos de atualização. O pseudocódigo a seguir resume trechos distintos. Os nomes e tipos são inferidos e a análise é parcial.

```text
inicialização
    abrir socket de IPv4 e UDP com rotina de recepção
    associar a porta local 29808
    se a associação falhar, fechar o socket

saída
    definir a porta de destino como 29809
    encaminhar o datagrama à rotina de saída
```

### Verificação independente no utilitário

O pacote oficial de abril de 2022 foi aberto no Linux sem executar o instalador. O `unshield` extraiu o aplicativo em memória temporária. O `javap` mostrou que `PortStatisticsController.onRefresh` prepara a consulta e chama `sendBean`. A página de configuração de portas e seu manipulador também usam `sendBean`, que inicia o componente de transporte. Há chamadas de envio e recepção em `DatagramSocket`. Os campos iniciais de `transfer.From` apontam para 29808 como destino e 29809 como porta local em um dos caminhos. Isso sustenta que o transporte serve à gestão além da descoberta. Não foi determinada a seleção de todos os modos de transporte, nem foi validada uma sessão de rede.

**Limite de compatibilidade.** O aparelho está no build 20220531 Rel.35386, anterior às quatro imagens examinadas. A [página oficial da V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/) inclui a V5 no utilitário de 2022 e registra mudança de protocolo no firmware 20230218 e no utilitário 1.3.13.0. A continuidade das portas UDP não garante mensagens ou sessões idênticas. Nenhuma das evidências confirma SNMP, SSH ou Telnet. A comparação com o painel web abaixo se aplica apenas à unidade e ao build testados.

### Ensaio de leitura na unidade de maio de 2022

Em 21/12/2026, o [cliente de bancada](bridge/udp/README.md) validou a identidade e leu as tabelas de estado e estatísticas por UDP unicast. O transporte no Mac usou 29809 e aceitou respostas de 192.168.1.3 na porta 29808. O campo de quantidade de portas foi omitido na identificação. Cada tabela trouxe oito índices distintos. A leitura não usou cookies do Ardia.

A primeira autenticação foi recusada e outra excedeu 3 s. Com a conta atual informada pelo proprietário e prazo de 6 s, uma sessão completou o login e as duas consultas. Os dados não isolam a causa da diferença. A primeira consulta adicional, de IGMP, expirou. Uma identificação avulsa posterior também expirou. A aba web estava na tela de login quando conferida e o coletor já havia perdido a última atualização antes da amostra UDP. Não foi determinado se as sessões interferem entre si.

A leitura das 16h34min18s teve oito portas habilitadas e apenas a porta 8 com link 1000Full. Os 32 contadores ficaram nos intervalos delimitados pelas leituras web das 16h32min52s e 16h36min27s. A janela de 215 s excedeu o critério de 120 s do comparador. A coleta HTTP e os anúncios ao UniFi foram restabelecidos. Nenhum comando de alteração foi solicitado ao switch.

Uma comparação posterior passou em 47 s para os oito estados, links e 32 contadores. Após a migração para o [coletor UDP contínuo](bridge/udp/README.md#serviço-contínuo), o painel e a bridge confirmaram nove amostras distintas durante 132 s com o coletor web parado. A perda de uma resposta de estatísticas foi recuperada na mesma sessão.

### Reprodução offline

Na raiz do projeto, `rtk proxy sh analisar_udp.sh` usa a imagem local `tl-sg108pe-lab:protocol-jdk` e os ZIPs em `.analise`. Em outro ambiente com a imagem base `tl-sg108pe-lab:8051`, use `rtk proxy sh analisar_udp.sh --build` para instalar as ferramentas na imagem. Só a preparação da imagem requer acesso aos pacotes Debian. O contêiner que examina os arquivos usa rede desligada, usuário sem privilégios, raiz e arquivos de entrada somente para leitura e temporários descartáveis. A análise não inicia o aplicativo Windows nem envia datagramas.

Os inventários REA identificam os pacotes. O provedor de regiões do REA exige Linux com Binwalk configurado. A desmontagem e as verificações de transporte foram realizadas no Docker com as ferramentas acima, separadamente do REA.

| Arquivo local | Evidência do inventário REA |
|---|---|
| `v5-20220930.zip` | `ev_def390a3b6904daed6e5e7fc663e32ecd2d08f2b2bc5123646d43d1749fc8345` |
| `v5-20230218.zip` | `ev_3b074fba8a250a07e937e757d3812e5a3f3f9175a5b005568a501e40f321ed87` |
| `utility-1.3.10.zip` | `ev_894ca2384cc350d0c342ed7947a8730699b7e1352af92939fa1cf02a0c684c15` |

Os arquivos `v5-marco.zip` e `oficial-v5.zip` aparecem como março e setembro no inventário seguinte.

## Imagens identificadas em 21/12/2026

O ZIP local com “5.40” no nome tem o mesmo SHA-256 do arquivo oferecido no [suporte da V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/). A [página V5.40](https://www.tp-link.com/us/support/download/tl-sg108pe/v5.40/) aponta ao mesmo download para setembro. A versão na etiqueta não determina o build instalado.

| Firmware 1.0.1 | SHA-256 do arquivo .bin de 1.110.868 bytes |
|---|---|
| [20260929 Rel.57069](https://static.tp-link.com/upload/firmware/2026/202611/20261110/TL-SG108PE%28UN%29_5.40_1.0.1%20Build%2020260929.zip) | `484f9bdcc159c61f594be7d01a25164e516200b14b2414e7da32f434ca9102e2` |
| [20260330 Rel.42395](https://static.tp-link.com/upload/firmware/2026/202605/20260528/SG108PE%28UN%29%205.0_1.0.1%20Build%2020260330%20Rel.42395_up.zip) | `8be5c999e4bbc213bf4c93d2986b6ca531ea50875f55a5b338c9420f26bc4634` |

O REA identificou e inventariou os dois arquivos ZIP. As identificações abaixo cobrem o inventário. A análise 8051 e os testes vieram das ferramentas locais deste repositório.

| Evidência REA | Setembro | Março |
|---|---|---|
| Arquivo ZIP | `7207579414784fa0ca58b652d032dad890cd78134567c9b34450c5b190c606c4` | `4dccb1f443ac93f71e53b65dd66282e3556927662bac94a676ecf5397f80ee96` |
| Inspeção | `ev_8bac7c79c0afa9bb64f20652b75ab1d924ebf69a4670e5671ed26b55ea5afcb0` | `ev_ddcbd052c53b1b792253c03626805a4f6f2059645919c4e7062ce02509b1d96b` |
| Inventário | `ev_6003cbd1338be802542fa58065fccf7b3de446d164b1c312ec4f2714bb67d7f2` | `ev_134a9aa4963047dd6962fbf668a5e50e3c2d461508a77ac3570ca432b8707a80` |
| Manifesto | `agm_23ab9605b5a302605b2347d884cb0a90bd52b4c00076bbe1936891632cad8a57` | `agm_4051beeb5fa9d0cf474631a495bff7d9f7e66c623b46b4b36116d42961de5f87` |

## O que foi recuperado

A [publicação de Artem Andreenko](https://x.com/miolini/status/2134412398098596351) descreve um Netgear GS308E com Broadcom BCM53128. Os dois binários da TP-Link contêm instruções compatíveis com 8051 e nomes de componentes Realtek. Em setembro, `RTL8367N` aparece em `0x55f7` e `RTL8367C` em `0x105d5`. Os nomes podem vir de um SDK compartilhado. A identificação física do chip fica em aberto.

O mapeamento abaixo foi inferido das instruções e referências cruzadas. Os offsets são posições no arquivo .bin. As entradas fixas usam MOV DPTR e LJMP para selecionar um banco. Os trechos testados indicam um intervalo fixo de 0x1000 a 0x3fff e uma janela de código de 48 KiB a partir de 0x4000. O script [firmware.py](firmware.py) reconstrói a tabela a partir dos nomes das rotas. Os resultados coincidiram nos dois builds.

| Página ou função | Entrada | Banco e PC | Offset |
|---|---|---|---|
| Configuração das portas | 21bf | 11:790b | 0xae91d |
| Aplicação da configuração das portas | 21e9 | 11:903c | 0xb004e |
| Estatísticas | 21d1 | 11:7f8d | 0xaef9f |
| VLAN 802.1Q | 213b | 11:4dcc | 0xabdde |
| PVID | 214d | 11:5a1c | 0xaca2e |
| PoE Auto Recovery | 207b | 0d:5b07 | 0x7cb19 |
| Escrita administrativa no nível do PHY | 1a3f | 09:8fc6 | 0x4ffd8 |
| Leitura administrativa no nível do PHY | 1a45 | 09:9068 | 0x5007a |

A interface numera as portas de 1 a 8. O código do formulário oferece 0 para desativar, 1 para ativar e 7 para deixar o estado em branco. O manipulador salta a escrita de estado ao encontrar 7. A rotina superior em `0x6a692` percorre um conjunto de portas. A bancada isola a chamada inferior para uma porta lógica por vez. LAG, mapeamento dos conectores, sincronização com a configuração persistente e efeitos no enlace ainda precisam de validação.

### Pseudocódigo reconstruído do caminho de sucesso

```text
validar subsistema inicializado, índice da porta e estado em {0, 1}
valor = ler_registro_0_da_porta()
se habilitar:
    valor = (valor & ~0x0800) | 0x0200
senão:
    valor = valor | 0x0800
gravar_registro_0_da_porta(valor)
habilitada = (ler_registro_0_da_porta() & 0x0800) == 0
```

A reconstrução descreve o efeito nos 16 bits baixos do registrador simulado. Nenhuma leitura elétrica foi realizada. Estado administrativo, link negociado e energia PoE são grandezas diferentes.

## Evidência de execução

1. [bancada.py](bancada.py) interpreta apenas as instruções necessárias para os dois acessores e seus auxiliares. Com oito PHYs em RAM, cada ciclo de oito portas executou 18.096 instruções e 16 escritas simuladas. O interpretador para em instruções desconhecidas.
2. O programa [tests/lab.c](tests/lab.c) usa o SDCC 4.2.0. O [executor](tests/integracao.py) carrega na memória do uCsim as rotinas originais e desvia apenas as duas operações de entrada e saída do PHY para o modelo em RAM. A simulação usa uma tabela de portas linear, sem inicializar o switch completo. Nenhum ZIP ou .bin de atualização é reescrito.
3. O [interpretador de configuração](embedded/ports.c) ocupa 420 bytes de código e 47 de constantes no objeto SDCC medido. Usa um buffer de 32 bytes em XDATA. Essa conta exclui pilha, transporte, sessão e inicialização. O módulo rejeita duplicatas e qualquer máscara que libere a porta lógica 8. As alterações só ficam disponíveis após validar a mensagem. A volta ao padrão por omissão só libera uma porta previamente desativada pelo adaptador e só pode ser usada com configurações completas.
4. Nos dois builds de 2026, os 60 testes em uCsim passaram. O teste com [unifi-emu v0.7.0](https://github.com/oddparts/unifi-emu/tree/v0.7.0) simulou adoção, entregou `system_cfg` por `setparam` e verificou que a confirmação da versão só ocorreu depois da releitura das oito portas. A mensagem de teste pede a desativação da porta lógica 3. Os campos seguem a [descrição do protocolo](https://github.com/oddparts/unifi-emu/blob/v0.7.0/docs/PROTOCOL.md), com hipóteses a verificar em bancada.

O executável de bancada com os seis módulos C ligados ocupa 9.518 bytes de ROM e 647 bytes alocados em XDATA segundo `lab.mem`. O relatório indica 182 bytes disponíveis para a pilha. Os buffers reservados em endereços absolutos no simulador ficam fora da conta de XDATA. Essas medidas não demonstram que os módulos caibam no switch nem que estejam integrados à rede. Os testes nativos de HTTP, diário e sessão usam dados sintéticos.

## Unidade real e divergência de versões

A página System Info confirmou `1.0.0 Build 20220531 Rel.35386`. Entre os [arquivos da TP-Link para V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/), os pacotes de 30/09/2022 e 18/02/2023 também contêm imagens de 1.110.868 bytes. Nos dois, as entradas 0x1a3f e 0x1a45 apontam a destinos diferentes dos usados em 2026. A inspeção foi offline e não determinou a função desses destinos. O tamanho e o número da versão principal são insuficientes para reutilizar endereços. O leitor recusou ambos os pacotes e o executável do simulador. Não localizei a imagem de maio entre os downloads examinados.

## Indícios do build em uma leitura de U3

Os quatro binários contêm o texto `TL-SG108PE 5.0` e um par de strings consecutivas de data e hora terminadas em NUL. As posições abaixo são relativas aos arquivos de atualização. Ainda não há leitura da flash física.

| Data encontrada | Início no arquivo | Hora | Segundos desde meia-noite | Rel. no nome do binário |
|---|---|---|---|---|
| Sep 30 2022 | `0x2b7b` | 10:02:41 | 36161 | 36161 |
| Feb 18 2023 | `0x2b87` | 14:15:58 | 51358 | Ausente |
| Mar 30 2026 | `0x2c4b` | 11:46:35 | 42395 | 42395 |
| Sep 29 2026 | `0x2c4b` | 15:51:09 | 57069 | 57069 |

Para a unidade em teste, 35.386 segundos equivalem a 09:49:46. O [comparador](conferir_leituras.py) procura `May 31 2022`, um byte zero, `09:49:46` e outro zero, sem pressupor posição. Esse padrão é uma previsão. Uma ocorrência também poderia estar numa cópia inativa. A ausência pode indicar outro formato. Nenhum dos resultados identifica por si só a imagem inicializável.

## Limites da experiência

O primeiro anúncio sintético recebeu HTTP 404 vazio. Depois da configuração do laboratório, o UniFi Network 10.6.109 registrou a identidade virtual da [bridge](bridge/README.md) como adotada. A interface mostrou um US 8 online, oito portas e uplink GbE na porta 8. Após a recriação do contêiner os anúncios voltaram a receber HTTP 200. O teste de desativação e reativação da porta 3 modificou somente o perfil virtual. A porta correspondente na interface TP-Link permaneceu habilitada e sem link.

Em seguida, o [teste supervisionado](bridge/README.md#teste-supervisionado-da-porta-3) encaminhou duas mudanças novas do perfil virtual ao formulário do TP-Link. Port Setting e Port Statistics confirmaram Disabled e depois Enabled na porta 3. O link da porta 8 continuou a 1 Gb/s nas leituras e os parâmetros finais coincidiram com os iniciais nas oito linhas. O estado de link da porta 3 permaneceu Link Down durante o ciclo, sem validação de tráfego. O firmware original permaneceu instalado.

A [documentação oficial da Ubiquiti](https://help.ui.com/hc/en-us/articles/360012622613-UniFi-Device-Adoption) descreve a adoção de equipamentos UniFi. O TL-SG108PE é um alvo experimental. A sessão usada no teste roda em Go, separada do 8051. Faltam comunicação e adoção residentes, confirmação da memória disponível, integração com as rotinas superiores e um caminho de atualização e recuperação verificado. O reconhecimento das rotas de VLAN e PoE ainda não implementa controle dessas funções.
