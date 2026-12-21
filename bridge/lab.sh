#!/bin/sh
# Na raiz do projeto, use "rtk proxy sh bridge/lab.sh status".
set -eu
umask 077
if [ ! -f bridge/go.mod ]; then
    echo 'Execute na raiz do projeto.' >&2
    exit 1
fi
export BRIDGE_UID=$(rtk proxy id -u) BRIDGE_GID=$(rtk proxy id -g)
export GOPATH="$PWD/.analise/gopath" GOCACHE="$PWD/.analise/gocache"
go_cmd=go
if [ -x .analise/go/bin/go ]; then go_cmd="$PWD/.analise/go/bin/go"; fi

lab_compose() {
    rtk proxy docker compose -f controller/compose.yaml -f controller/compose.bridge.yaml "$@"
}

lab_build() {
    rtk proxy mkdir -p .analise/bridge/in .analise/bridge/state .analise/bridge/public .analise/bridge/bin .analise/bridge/manager
    rtk proxy env GOOS=linux GOARCH=arm64 CGO_ENABLED=0 "$go_cmd" -C bridge \
        build -trimpath -o ../.analise/bridge/bin/bridge .
    lab_compose build bridge
}

lab_udp() {
    case "$1" in
        --terminal|--chaves) ;;
        *) echo 'Selecione --terminal ou --chaves.' >&2; exit 2 ;;
    esac
    rtk proxy node --input-type=module -e 'await import("./bridge/udp/sessao.mjs")'
    rtk proxy python3 -m bridge.udp_service "$1"
}

case "${1:-}" in
    test)
        rtk proxy "$go_cmd" -C bridge test -count=1 ./...
        rtk proxy "$go_cmd" -C bridge vet ./...
        rtk proxy python3 -m unittest bridge.test_coletar bridge.test_porta3 bridge.test_udp_service
        rtk proxy node --test --test-reporter=dot bridge/udp/*.test.mjs
        ;;
    build)
        lab_build
        ;;
    start)
        lab_build
        # Preserve an already running lab and its wizard/session.
        lab_compose up -d --no-recreate unifi
        controller=$(lab_compose ps -q unifi)
        network=tl-sg108pe-unifi-lab_bridge_lab
        if ! rtk proxy docker network inspect --format '{{range $id, $c := .Containers}}{{println $id}}{{end}}' "$network" | rtk proxy grep -Fxq "$controller"; then
            rtk proxy docker network connect --alias unifi "$network" "$controller"
        fi
        lab_compose up -d --no-deps bridge panel
        case "${2:-}" in
            '') rtk proxy python3 bridge/coletar.py --status ;;
            --terminal|--chaves) lab_udp "$2" ;;
            *) rtk proxy python3 bridge/coletar.py --tab "$2" --background ;;
        esac
        ;;
    udp)
        lab_udp "${2:---terminal}"
        ;;
    stop-collector)
        rtk proxy python3 bridge/coletar.py --stop
        ;;
    verify)
        rtk proxy python3 -m bridge.udp_service --verify
        ;;
    collect)
        rtk proxy python3 bridge/coletar.py --tab "${2:?informe a aba dedicada, por exemplo t361}" --background
        ;;
    stop)
        rtk proxy python3 bridge/coletar.py --stop
        lab_compose stop bridge panel
        ;;
    status)
        rtk proxy python3 bridge/coletar.py --status
        lab_compose ps --format '{{.Service}} {{.State}} {{.Ports}}'
        ;;
    *)
        echo 'Uso: rtk proxy sh bridge/lab.sh test | build | start [--terminal|--chaves|aba] | udp [--terminal|--chaves] | collect aba | status | verify | stop-collector | stop' >&2
        exit 2
        ;;
esac
