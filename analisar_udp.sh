#!/bin/sh
# A partir da raiz. A imagem só recebe os arquivos montados em tempo de execução.
set -eu
if [ "${1:-}" = "--build" ]; then
    rtk proxy docker build -t tl-sg108pe-lab:protocol-jdk - <<'DOCKER'
FROM tl-sg108pe-lab:8051
RUN apt-get update && apt-get install -y --no-install-recommends unshield openjdk-17-jdk-headless && apt-get clean
USER 65534:65534
DOCKER
fi
for arquivo in utility-1.3.10 oficial-v5 v5-marco v5-20220930 v5-20230218; do
    if [ ! -f ".analise/$arquivo.zip" ]; then
        echo "Falta o arquivo .analise/$arquivo.zip" >&2
        exit 1
    fi
done
rtk proxy docker run --rm --network none --read-only --cap-drop=ALL --security-opt=no-new-privileges \
    --user 65534:65534 --pids-limit 64 --memory=640m --cpus=1 \
    --tmpfs /tmp:rw,noexec,nosuid,size=180m -e PYTHONDONTWRITEBYTECODE=1 \
    -v "$PWD/.analise/utility-1.3.10.zip:/src/utility.zip:ro" \
    -v "$PWD/.analise/oficial-v5.zip:/src/oficial-v5.zip:ro" \
    -v "$PWD/.analise/v5-marco.zip:/src/v5-marco.zip:ro" \
    -v "$PWD/.analise/v5-20220930.zip:/src/v5-20220930.zip:ro" \
    -v "$PWD/.analise/v5-20230218.zip:/src/v5-20230218.zip:ro" \
    -v "$PWD/firmware.py:/src/firmware.py:ro" \
    -v "$PWD/analise_udp.py:/src/analise_udp.py:ro" \
    -w /src tl-sg108pe-lab:protocol-jdk python3 analise_udp.py
