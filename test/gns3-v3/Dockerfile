# GNS3 3.x controller for the provider's v3 tests, with the three emulators the
# tests need: VPCS (vpcs nodes), Dynamips (the built-in Ethernet switch and hub
# run on it, as on Windows 2.2) and uBridge (links). No QEMU, IOU or Docker.
# Debian trixie packages no Dynamips or uBridge, and its VPCS is 0.5, older
# than the 0.6.1 gns3-server requires, so all three are built from release tags. Built and run by `Invoke-Build Gns3V3Start`
# (container tf-gns3-v3, host port 3181).
FROM python:3.12-slim AS emulators
ARG DYNAMIPS_TAG=v0.2.26
ARG UBRIDGE_TAG=v1.3.3
ARG VPCS_TAG=v0.8.5
RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential cmake git ca-certificates libelf-dev libpcap0.8-dev \
 && git clone --depth 1 --branch ${VPCS_TAG} https://github.com/GNS3/vpcs /src/vpcs \
 && (cd /src/vpcs/src && ./mk.sh amd64) && install -m 0755 /src/vpcs/src/vpcs /usr/local/bin/vpcs \
 && git clone --depth 1 --branch ${UBRIDGE_TAG} https://github.com/GNS3/ubridge /src/ubridge \
 && make -C /src/ubridge && install -m 0755 /src/ubridge/ubridge /usr/local/bin/ubridge \
 && git clone --depth 1 --branch ${DYNAMIPS_TAG} https://github.com/GNS3/dynamips /src/dynamips \
 && cmake -S /src/dynamips -B /src/dynamips/build -DDYNAMIPS_ARCH=amd64 -DCMAKE_BUILD_TYPE=Release \
 && cmake --build /src/dynamips/build -j"$(nproc)" \
 && install -m 0755 /src/dynamips/build/stable/dynamips /usr/local/bin/dynamips

FROM python:3.12-slim
ARG GNS3_VERSION=3.0.6
RUN apt-get update \
 && apt-get install -y --no-install-recommends libelf1 libpcap0.8 \
 && rm -rf /var/lib/apt/lists/* \
 && pip install --no-cache-dir "gns3-server==${GNS3_VERSION}"
COPY --from=emulators /usr/local/bin/ubridge /usr/local/bin/dynamips /usr/local/bin/vpcs /usr/local/bin/
EXPOSE 3080
# --local: the controller also runs its own compute, as `gns3server --local` does on 2.2.
CMD ["gns3server", "--local", "--host", "0.0.0.0", "--port", "3080"]
