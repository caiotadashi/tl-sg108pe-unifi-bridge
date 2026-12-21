# Segurança da bancada e recuperação do TL-SG108PE

**Decisão em 21/12/2026 — manter o firmware original.** Ainda não foi demonstrado como recuperar esta unidade se o processador não iniciar. Não existe imagem modificada liberada. A [bridge em Docker](bridge/README.md) lê o switch pelo Ardia. O [ciclo supervisionado](bridge/README.md#teste-supervisionado-da-porta-3) usa o formulário administrativo da porta 3. Em caso de interrupção, confira a reativação dessa porta antes de encerrar a bancada. Não é preciso restaurar configurações, abrir a placa ou instalar firmware para esta integração.

## Estado inicial

- A etiqueta da foto 1 identifica TL-SG108PE(UN) Ver. 5.0. A tela System Info mostrou firmware 1.0.0 Build 20220531 Rel.35386. O MAC na tela coincidiu com o informado pelo proprietário.
- Segundo o proprietário, o switch foi resetado. As oito portas estavam habilitadas. Port Statistics mostrava apenas a porta 8 em 1000Full. Neste arranjo, trate a porta 8 como o único caminho de gestão. Confira de novo após qualquer troca de cabo.
- O Mac usou Wi-Fi para leitura. A controladora Docker está restrita ao loopback do Mac. Não foi feito teste de comunicação do switch físico com o UniFi.
- Uma sessão existente do Ardia permitiu exportar a configuração por **System > System Tools > Backup and Restore > Backup Config**. Arquivo privado de 2.335 bytes. O SHA-256 foi conferido em nova leitura. Não houve teste de restauração.

Para verificar a integridade a partir da raiz do projeto, use o comando abaixo. O diretório é privado e ignorado pelo Git. Trate o arquivo como confidencial.

```sh
rtk proxy sh -c 'cd .analise/backup-v5-20220531 && shasum -a 256 -c config.cfg.sha256'
```

O hash compara o arquivo atual com a cópia exportada. Não prova que a restauração funcione. Guarde uma segunda cópia protegida em mídia independente antes de avançar para qualquer etapa destrutiva.

## O que mostram as quatro fotos

- **U3** fica à esquerda e um pouco acima do dissipador na foto 4, próximo a C143 e C74. A inscrição parece ser `QH16B-104HIP`, compatível com a Eon EN25QH16B. A [ficha da variante 2A, p. 1](https://www.esmt.com.tw/upload/pdf/ESMT/datasheets/EN25QH16B%282A%29.pdf#page=1) indica flash SPI NOR de 16 Mbit, com 2.097.152 bytes na área principal e alimentação de 2,3 a 3,6 V. O [sufixo H corresponde a SOP de oito pinos e 200 mil](https://www.esmt.com.tw/upload/pdf/ESMT/datasheets/EN25QH16B%282A%29.pdf#page=80). A foto não confirma a variante 2A nem a tensão da placa.
- **U2** está parcialmente coberto. Não retirar o dissipador. Os nomes encontrados no firmware não identificam o chip instalado.
- **J2** tem cinco furos junto a U5. A inscrição de U5 é compatível com o [microcontrolador CMS8S5880](https://www.mcu.com.cn/en/Products/83). A de U4 indica o [MP3924, controlador PoE de quatro portas](https://www.monolithicpower.com/en/mp3924.html). A proximidade não determina as ligações. Não há confirmação de console serial, acesso à flash ou pinagem em J2.

**Manter a placa aberta sem fonte nem cabos Ethernet.** Não conectar gravador, pinça ou adaptador serial. Não aplicar 5 V. Os nomes TP3V3 e TP1V1 não confirmam a alimentação de U3. Se a alimentação for compartilhada, uma pinça pode energizar outros componentes e interferir no barramento, inclusive com a fonte desconectada. O [guia do coreboot](https://doc.coreboot.org/tutorial/flashing_firmware/no_ext_power.html) descreve o risco geral. O circuito desta unidade ainda precisa ser verificado.

## Leitura pela rede

O [manual da interface web, seções 2.6 e 2.9](https://www.tp-link.com/us/document/111934/?app=t) e o [manual do Easy Smart Configuration Utility, seções 6 e 9](https://static.tp-link.com/upload/manual/2025/202510/20251023/1910013735_Easy%20Smart%20Configuration%20Utility_UG_1022.pdf#page=25) descrevem exportação da configuração para o computador e envio de uma atualização para o switch. Não encontrei uma opção de exportar a flash inteira em nenhum deles.

Nos quatro binários examinados, os textos de interface incluem `Backup Config`, `Restore Config` e `Firmware Upgrade`. A busca não encontrou uma opção explícita de copiar a flash. Essa inspeção não cobre o build 20220531 instalado nem descarta um procedimento de assistência. Uma cópia feita pela rede ainda exigiria um caminho de restauração caso o switch deixasse de inicializar.

## Pedido para uma bancada de eletrônica

O [pedido de orçamento para identificação e leitura](PEDIDO_LEITURA_U3.txt) pode ser apresentado à assistência. Ele exclui gravação e exige consulta ao proprietário antes de qualquer dessoldagem. Não é necessário compartilhar configuração, credenciais ou endereço de rede.

Para a variante 2A, o [identificador JEDEC de referência, p. 14](https://www.esmt.com.tw/upload/pdf/ESMT/datasheets/EN25QH16B%282A%29.pdf#page=14) é `1C 70 15`. Uma divergência exige reavaliar o componente. O ID sozinho não distingue todas as revisões. Como referência de compatibilidade em soquete, a [Elnec lista a EN25QH16B SOP8-200](https://www.elnec.com/en/device/Eon%20Silicon%20Sol./EN25QH16B%20%5BSOP8-200%5D%20%28QuadSPI%29/) para o BeeProg4C com adaptador 70-5486 ou 70-1270A. Isso não valida o uso de pinça nesta placa.

## Comparar duas leituras no Mac

Guarde os dois arquivos originais em diretório privado dentro de `.analise/`. Não envie as leituras por chat. O [comparador](conferir_leituras.py) só lê arquivos locais e não acessa USB ou rede. Exemplo para os arquivos futuros na raiz do projeto, com Python 3.10 ou superior.

```sh
rtk proxy python3 conferir_leituras.py .analise/u3/a.bin .analise/u3/b.bin
```

| Saída | Interpretação |
|---|---|
| 1 | Erro de leitura, arquivos inválidos, tamanho diferente do previsto, material constante, metades repetidas ou divergência de conteúdo. Investigar antes de usar os arquivos. |
| 2 | Arquivos iguais, faltam indícios do modelo ou do build esperado. Rever a origem e o formato. |
| 0 | Dois arquivos distintos com os mesmos bytes e os [indícios previstos](ANALISE.md#indícios-do-build-em-uma-leitura-de-u3). Conferir o mapa manualmente. |

A verificação não detecta uma cópia feita com outro nome ou um erro sistemático nas duas leituras. A área principal não inclui necessariamente todos os dados necessários à recuperação. A ficha também descreve regiões OTP separadas. Não há confirmação de onde ficam todos os dados exclusivos da unidade. Nenhuma saída autoriza gravação.

Os quatro arquivos de atualização web examinados têm 1.110.868 bytes cada. A configuração exportada tem 2.335 bytes. Nenhum deles é uma leitura da memória. Não preencher a diferença nem considerar esse espaço disponível para o UniFi.

## Distinguir falhas

| Sintoma | Ação inicial |
|---|---|
| Perda de acesso após troca de cabo ou alteração de rede | Conferir alimentação, LEDs, porta 8, endereço DHCP, sub-rede e VLAN de gerenciamento. Não concluir que o firmware foi perdido a partir de um ping. |
| Interface web operacional, configuração incorreta | Comparar com o registro inicial. O arquivo de configuração é uma opção de restauração mediante autorização. A restauração substitui o estado e reinicia o aparelho. |
| Interface indisponível, inicialização incerta | Suspender testes. Confirmar com a TP-Link como diagnosticar uma falha de inicialização nesta revisão. Não assumir que reset, TFTP ou uma segunda imagem estejam disponíveis para restaurar firmware. |
| Falha de inicialização confirmada | Usar apenas o procedimento de recuperação previamente validado para a placa, ou assistência técnica. Um arquivo de configuração e um pacote de atualização web não constituem uma cópia integral da memória. |

O [manual Easy Smart, seções 2.6 a 2.9](https://www.tp-link.com/us/document/111934/?app=t) separa backup, reset e atualização. A [página oficial V5](https://www.tp-link.com/us/support/download/tl-sg108pe/v5/) recomenda conexão cabeada, versão compatível e alimentação ininterrupta. Não encontrei, nas fontes consultadas, confirmação de imagem dupla, inicialização de emergência ou restauração independente da interface web para esta revisão.

## Critérios antes de discutir uma gravação experimental

1. Verificar com a TP-Link se há recuperação para a variante UN V5.0 quando o painel não inicia. A versão 20220531 não foi encontrada entre os quatro pacotes da página V5 consultada. Não presumir que seja permitido retornar a uma versão anterior.
2. Confirmar U3, comparar duas leituras independentes e identificar as regiões de inicialização, firmware e dados exclusivos da unidade. Guardar uma segunda cópia protegida em mídia independente. Preservar o componente original.
3. Demonstrar a restauração com mídia de reposição ou equipamento de bancada equivalente, preservando o original. Conferir inicialização, identidade, gerenciamento e operação das portas. Não provocar falha na unidade para testar o procedimento.
4. Testar a imagem exata no simulador, inclusive inicialização, mapa de memória, retomada após interrupção, persistência e comportamento sem controladora. Hoje só há testes de partes isoladas. Validar os conectores físicos antes de confiar no bloqueio de uma porta lógica.
5. Exigir autorização específica para a imagem e a unidade. Usar bancada isolada, conexão Ethernet direta, energia estável e nenhuma carga PoE. Não interromper uma operação de atualização. Se algum critério estiver pendente, continuar exclusivamente em simulação e leitura.

## Pergunta para o suporte da TP-Link

> Tenho um TL-SG108PE(UN) Ver. 5.0 com firmware 1.0.0 Build 20220531 Rel.35386. Existe uma ferramenta oficial para ler e salvar a memória flash completa por Ethernet, sem alterar o firmware ou a configuração? Poderiam fornecer o pacote original dessa versão? Se o switch deixar de inicializar a interface de gerenciamento, existe recuperação independente por Ethernet ou imagem reserva? Peço o procedimento aplicável a essa revisão e eventuais restrições de retorno à versão de fábrica.

Essa consulta está apenas preparada. Nenhum dado do equipamento foi enviado ao suporte.
