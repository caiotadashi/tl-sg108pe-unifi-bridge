#!/bin/sh
# Executar a partir da raiz do projeto com "rtk proxy sh testar.sh".
set -eu
if [ "${1:-}" = --native ]; then
    exec rtk proxy make test-native
fi
rtk proxy mkdir -p .analise/build .analise/build-context
imagem=${1:-.analise/sg108pe.bin}
if [ ! -f "$imagem" ]; then
    echo "Forneça um .bin ou .zip dos builds indicados no README" >&2
    exit 1
fi
rtk proxy make test-native
rtk proxy python3 -m unittest tests.test_leituras
rtk proxy python3 firmware.py "$imagem"
case "$imagem" in
    /*) ;;
    *) imagem="$PWD/$imagem" ;;
esac
case "$imagem" in
    *.zip|*.ZIP) destino=.analise/imagem.zip ;;
    *) destino=.analise/imagem.bin ;;
esac
go=go
if [ -x .analise/go/bin/go ]; then
    go="$PWD/.analise/go/bin/go"
fi
rtk proxy env GOPATH="$PWD/.analise/gopath" GOCACHE="$PWD/.analise/gocache" \
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 "$go" -C tests/protocol \
    test -c -o ../../.analise/build/test-protocol .
rtk proxy docker build --platform linux/arm64 -t tl-sg108pe-lab:8051 \
    -f - .analise/build-context < Dockerfile.8051
rtk proxy docker run --rm --network none --platform linux/arm64 --read-only --tmpfs /tmp \
    -v "$PWD/Makefile:/src/Makefile:ro" -v "$PWD/firmware.py:/src/firmware.py:ro" \
    -v "$PWD/bancada.py:/src/bancada.py:ro" -v "$PWD/embedded:/src/embedded:ro" \
    -v "$PWD/tests:/src/tests:ro" -v "$imagem:/src/$destino:ro" \
    -v "$PWD/.analise/build:/src/.analise/build" tl-sg108pe-lab:8051 make -B integracao IMAGE="$destino"
