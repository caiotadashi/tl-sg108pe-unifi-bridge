# Switchboard para vários TL-SG108PE

O painel separa o inventário, a coleta UDP e o anúncio ao UniFi. O modo de servidor inclui Go e Node na mesma imagem. O switch mantém seu firmware, endereços e configuração. A controladora recebe uma identidade virtual US 8 por cadastro. O suporte é experimental e se limita à **leitura** dos links, estados administrativos e contadores de pacotes das oito portas.

## Preparar um cadastro

Em **Adicionar switch**, informe o nome e, se desejar, o ambiente. No Mac é possível salvar um rascunho, editar e exportar um JSON. O cartão da bancada recebe dados do coletor local e fica protegido. No servidor, escolha **Importar**, revise os campos e salve. O servidor atribui uma nova identidade virtual ao importar. Importar duas vezes com o mesmo IP ou MAC gera conflito.

- Confira TL-SG108PE **5.0** em System Info. Copie o IPv4 privado, o MAC físico e a versão completa, incluindo Build e Rel. A leitura em hardware foi verificada nos builds `1.0.0 Build 20220531 Rel.35386` e `1.0.0 Build 20230218 Rel.51358`. Outros builds dependem de validação.
- Identifique a porta que leva à rede. A seleção de uplink afeta a representação no painel e no UniFi. Para corrigir uma seleção durante a coleta, use **Pausar**, **Editar**, **Uplink** e **Salvar alterações**. Depois, use **Iniciar coleta** e informe a conta outra vez. A pausa interrompe a telemetria e os anúncios, sem interromper o tráfego físico.
- Use o IP da controladora que atende a TCP 8080. A bridge compõe o caminho `/inform`. A porta HTTPS da interface administrativa é independente.
- O JSON inclui informações privadas da rede. Ele omite a conta, a senha, o ID local, o MAC virtual e a sessão UniFi. Guarde-o em local privado.

## Executar no Linux x86_64

Por padrão, o servidor Docker aceita switches da sub-rede IPv4 da interface selecionada. A configuração padrão usa `eth0`. Em máquinas com várias interfaces, confirme a escolha antes de iniciar. O cliente usa UDP 29809 local e 29808 no destino. Evite executar outro utilitário Easy Smart no mesmo servidor durante a coleta.

Para uma rede de gestão privada com roteamento já configurado, valide a identidade por unicast sem login antes de autorizar o destino. No `.env` privado do Compose, defina `FLEET_ROUTED_TARGETS` com pares exatos `IPv4@MAC` separados por vírgula, por exemplo `10.20.0.2@02:00:00:00:00:02`. Recrie a bridge para aplicar a mudança. Um rascunho importado não concede essa permissão. O cliente continua verificando o IP, o MAC, o modelo e o firmware antes do login. Endereços externos à sub-rede terminados em .0 ou .255 ficam bloqueados. O anúncio ao UniFi continua sendo uma etapa separada.

Na raiz do repositório, com o Docker Compose instalado, execute os comandos abaixo. Nos exemplos de servidor, use os comandos nativos caso o RTK esteja ausente.

```sh
rtk proxy env FLEET_IFACE=eth0 docker compose -p unifi-bridge -f bridge/compose.fleet.yaml up -d --build
rtk proxy docker compose -p unifi-bridge -f bridge/compose.fleet.yaml ps
```

A imagem usa rede do host para falar com o switch. O painel escuta em `127.0.0.1:18081`. Não tem login próprio. Restrinja o acesso ao servidor e use um túnel SSH em um computador de confiança. Troque o destino pelo seu usuário e servidor.

```sh
rtk proxy ssh -NT -o ExitOnForwardFailure=yes -L 127.0.0.1:18082:127.0.0.1:18081 usuario@servidor
```

Abra [o painel do servidor](http://127.0.0.1:18082/). O [painel da bancada no Mac](http://127.0.0.1:18081/) usa um inventário independente. O botão Atualizar lê a última amostra que a bridge recebeu.

## Ativar, verificar e pausar

1. **Iniciar coleta** pede a conta do switch. Use uma rede privada de gestão. O protocolo Easy Smart é legado. As credenciais passam ao processo leitor pelo stdin e ficam em memória durante a operação.
2. Confira duas leituras consecutivas, o uplink e as oito portas. O leitor verifica IP, MAC, modelo e firmware antes de autenticar. As leituras são serializadas entre equipamentos. O intervalo por equipamento é de 15 segundos mais o tempo de consulta e espera na fila. O primeiro erro de autenticação ou de identidade interrompe a coleta. Após uma leitura válida, um timeout permite duas novas tentativas. Os anúncios ficam suspensos até duas amostras válidas consecutivas.
3. Na aba **UniFi**, clique em **Anunciar ao UniFi** e confirme o destino. O botão só aparece com dados recentes e destino preenchido. Compare o MAC virtual com o dispositivo pendente antes de adotar na controladora. O nome inicial é gerado a partir do ID do cadastro. O tipo US 8 e a versão anunciada são virtuais. Não use o UniFi para atualizar esse dispositivo.
4. **Pausar** interrompe leitura e anúncios e descarta a conta em memória. Após reiniciar o serviço, é necessário voltar a iniciar a coleta e autorizar o anúncio. Uma amostra com mais de 120 segundos fica desatualizada. Um pareamento salvo impede apagar o cadastro ou mudar seu MAC físico e controladora pela interface.

O volume `switchboard-data` guarda o inventário e as sessões privadas por dispositivo. Preserve-o e proteja os backups como credenciais. A exportação de cadastro não substitui o backup do volume. Ao fazer manutenção, use `docker compose stop` no projeto correspondente e preserve os volumes.

## Versão do US 8 virtual

O campo `version` do anúncio usa `virtualUS8Version` em [main.go](main.go). O valor fixo `7.6.11.17272` corresponde à [versão 7.6.11 do US 8](https://community.ui.com/releases/8d0d0873-3fc3-4341-bda3-ee52167b5a83) oferecida pela controladora no canal Official em 21/12/2026. A bridge envia apenas esse identificador. O leitor UDP continua validando o firmware TP-Link informado no cadastro.

O aviso pode voltar quando a controladora oferecer outra versão. Confira o modelo e a versão de destino antes de revisar a constante e os [testes de anúncio](identity_test.go). Após o deploy, preserve o volume, retome a coleta e o anúncio e confira o mesmo MAC virtual, a versão e a ausência de atualização pendente no UniFi. A bridge ignora comandos de atualização e reinício.

## O que foi verificado

Os testes usam equipamentos simulados para isolamento, bloqueios, pausas, retomada e falhas. A imagem também foi executada sem rede com uma interface ausente. A adoção foi verificada na bancada e na controladora doméstica. No segundo TL-SG108PE, o servidor Linux confirmou a identidade por unicast roteado e recebeu amostras consecutivas das oito portas, com 32 contadores. Após a adoção, a controladora respondeu aos anúncios com HTTP 200.

A imagem da controladora usa MongoDB externo. Para recuperar uma instalação antiga, preserve os dados originais e restaure o arquivo de backup pelo assistente em volumes novos. Consulte a [documentação da imagem](https://docs.linuxserver.io/images/docker-unifi-network-application/) e o [guia de migração da Ubiquiti](https://help.ui.com/hc/en-us/articles/360008976393-Backups-and-Migration-in-UniFi).
